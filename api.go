package spacecat

import (
	"net/http"
	"strconv"

	"github.com/aifoundry-org/spacecat/client"
)

// The service's HTTP API is its contract with every client: the Shelleys of
// the host (over the socket), the CLI, and the viewer it serves itself.
// API.md describes it and says when the number changes.
// minAPIVersion is the oldest client the service still answers.
const minAPIVersion = 1

// checkAPI refuses a client built for an API the service does not speak. A
// request that names no version is taken as current: the viewer comes from
// the service itself.
func checkAPI(r *http.Request) error {
	h := r.Header.Get(client.APIHeader)
	if h == "" {
		return nil
	}
	n, err := strconv.Atoi(h)
	switch {
	case err != nil:
		return errf(400, "bad_request", "%s must be a number, not %q.", client.APIHeader, h)
	case n > client.APIVersion:
		return errf(http.StatusUpgradeRequired, "api_version", "This share service speaks API %d and the caller needs %d. Upgrade the share service.", client.APIVersion, n)
	case n < minAPIVersion:
		return errf(http.StatusUpgradeRequired, "api_version", "This share service no longer speaks API %d (oldest: %d). Upgrade the caller.", n, minAPIVersion)
	}
	return nil
}
