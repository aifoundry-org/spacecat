package spacecat

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os/user"

	"github.com/tailscale/peercred"
)

type peerKey struct{}

// ServeSocket answers agents on a Unix socket. Who is calling is whoever
// owns the connecting process, which the kernel tells us; nothing the
// caller sends is trusted.
func (s *Server) ServeSocket(ln net.Listener) error {
	return (&http.Server{
		Handler: s.Handler(false, func(r *http.Request) (Viewer, error) {
			name, _ := r.Context().Value(peerKey{}).(string)
			if name == "" {
				return Viewer{}, errors.New("cannot tell which user is calling")
			}
			return Viewer{Name: name, Agent: true}, nil
		}),
		ConnContext: func(ctx context.Context, c net.Conn) context.Context {
			creds, err := peercred.Get(c)
			if err != nil {
				return ctx
			}
			uid, ok := creds.UserID()
			if !ok {
				return ctx
			}
			u, err := user.LookupId(uid)
			if err != nil {
				return ctx
			}
			return context.WithValue(ctx, peerKey{}, u.Username)
		},
	}).Serve(ln)
}
