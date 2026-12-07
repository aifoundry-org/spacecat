package spacecat

import (
	"net/http"
	"strconv"
)

// The service's HTTP API is its contract with every client: the Shelleys of
// the host (over the socket), the CLI, and the viewer it serves itself.
// API.md describes it and says when the number changes.
const (
	// APIVersion counts the incompatible changes to the API.
	APIVersion = 1
	// minAPIVersion is the oldest client the service still answers.
	minAPIVersion = 1
	// APIHeader carries the version: the one a client was built for on its
	// requests, the service's own on every answer.
	APIHeader = "Spacecat-Api"
)

// checkAPI refuses a client built for an API the service does not speak. A
// request that names no version is taken as current: the viewer comes from
// the service itself.
func checkAPI(r *http.Request) error {
	h := r.Header.Get(APIHeader)
	if h == "" {
		return nil
	}
	n, err := strconv.Atoi(h)
	switch {
	case err != nil:
		return errf(400, "bad_request", "%s must be a number, not %q.", APIHeader, h)
	case n > APIVersion:
		return errf(http.StatusUpgradeRequired, "api_version", "This share service speaks API %d and the caller needs %d. Upgrade the share service.", APIVersion, n)
	case n < minAPIVersion:
		return errf(http.StatusUpgradeRequired, "api_version", "This share service no longer speaks API %d (oldest: %d). Upgrade the caller.", n, minAPIVersion)
	}
	return nil
}
