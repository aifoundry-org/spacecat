// Package spacecattest runs a real spacecat service for the tests of
// programs that talk to one.
package spacecattest

import (
	"context"
	"net"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/aifoundry-org/spacecat"
)

// Start runs a service with empty state until the test ends and returns its
// socket. Whoever connects is taken to be the agent of user.
func Start(t testing.TB, user string) (socket string) {
	t.Helper()
	dir := t.TempDir()
	store, err := spacecat.OpenStore(context.Background(), filepath.Join(dir, "state"))
	if err != nil {
		t.Fatal(err)
	}
	socket = filepath.Join(dir, "s.sock")
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	srv := spacecat.NewServer(store, func() string { return "https://share.test" })
	hs := &http.Server{Handler: srv.Handler(false, func(*http.Request) (spacecat.Viewer, error) {
		return spacecat.Viewer{Name: user, Agent: true}, nil
	})}
	go hs.Serve(ln)
	t.Cleanup(func() {
		hs.Close()
		store.Close()
	})
	return socket
}
