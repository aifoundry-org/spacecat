// Package spacecattest runs a real spacecat service for the tests of
// programs that talk to one.
package spacecattest

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/aifoundry-org/spacecat"
)

// Service is a running service.
type Service struct {
	// Socket is where the agent of the user Start named connects.
	Socket string
	t      testing.TB
	dir    string
	srv    *spacecat.Server
	doors  int
}

// Start runs a service with empty state until the test ends. Whoever
// connects to its Socket is taken to be the agent of user.
func Start(t testing.TB, user string) *Service {
	t.Helper()
	dir := t.TempDir()
	store, err := spacecat.OpenStore(context.Background(), filepath.Join(dir, "state"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	s := &Service{t: t, dir: dir, srv: spacecat.NewServer(store, func() string { return "https://share.test" })}
	s.Socket = s.door(spacecat.Viewer{Name: user, Agent: true})
	return s
}

// Person is a socket through which whoever connects is the person name,
// acting as they would in the viewer.
func (s *Service) Person(name string) (socket string) {
	s.t.Helper()
	return s.door(spacecat.Viewer{Name: name})
}

func (s *Service) door(v spacecat.Viewer) string {
	s.t.Helper()
	s.doors++
	socket := filepath.Join(s.dir, fmt.Sprintf("%d.sock", s.doors))
	ln, err := net.Listen("unix", socket)
	if err != nil {
		s.t.Fatal(err)
	}
	hs := &http.Server{Handler: s.srv.Handler(false, func(*http.Request) (spacecat.Viewer, error) { return v, nil })}
	go hs.Serve(ln)
	s.t.Cleanup(func() { hs.Close() })
	return socket
}
