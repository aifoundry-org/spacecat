package spacecat

import (
	"errors"
	"net/http"
	"strings"
)

// Callers may say who they are with HTTP Basic auth on any door: the
// username is a user (ann), or a user and the host calling as them
// (ann@shelley-1.example), and the password is a token.
//
// An IdP decides whether to believe them. Version 0 below does not look at
// the token at all: it believes a name only if it is the one the door
// itself tells, so Basic auth names nobody the transport would not.

// credentials are what a caller claims, next to what its door says.
type credentials struct {
	User, Token string
	// Door is who the transport says the caller is, or why it cannot tell.
	Door    Viewer
	DoorErr error
}

// IdP turns credentials into the caller, or refuses them.
type IdP interface {
	Check(credentials) (Viewer, error)
}

// DoorIdP is version 0 of the IdP: the name must be the door's.
type DoorIdP struct{}

func (DoorIdP) Check(c credentials) (Viewer, error) {
	if c.DoorErr != nil {
		return Viewer{}, c.DoorErr
	}
	name, host, _ := strings.Cut(c.User, "@")
	switch {
	case c.User == c.Door.Login:
		host = ""
	case name != c.Door.Name:
		return Viewer{}, errors.New("not who this connection comes from")
	}
	return Viewer{Name: c.Door.Name, Login: c.Door.Login, Host: host, Agent: true}, nil
}

// errUnauthorized asks the caller to say who it is. It goes out with a
// Basic challenge, which is what makes git send a username.
var errUnauthorized = errf(http.StatusUnauthorized, "unauthorized", "Say who you are with HTTP Basic auth: username USER or USER@HOST, as the connection comes from. For git, put USER@ in the URL, or run `spacecat clone PAGE`.")

// caller is who a request comes from: its Basic auth if it has any, as idp
// checks it against the door, or the door's word alone.
func (s *Server) caller(r *http.Request, identify func(*http.Request) (Viewer, error)) (Viewer, *apiError) {
	door, err := identify(r)
	user, token, ok := r.BasicAuth()
	if !ok {
		if strings.HasPrefix(r.URL.Path, "/git/") {
			return Viewer{}, errUnauthorized
		}
		if err != nil {
			return Viewer{}, errf(http.StatusForbidden, "forbidden", "%v", err)
		}
		return door, nil
	}
	v, err := s.IdP.Check(credentials{User: user, Token: token, Door: door, DoorErr: err})
	if err != nil {
		return Viewer{}, errf(http.StatusUnauthorized, "unauthorized", "Not accepted as %s: %v.", user, err)
	}
	return v, nil
}
