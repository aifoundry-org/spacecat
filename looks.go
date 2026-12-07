package spacecat

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/aifoundry-org/spacecat/client"
	"github.com/aifoundry-org/spacecat/sharedb"
)

// Looks are saved style notes. Anyone may read any of them, so a team can
// keep one; only its owner changes it.

func (s *Server) handleLooks(w http.ResponseWriter, r *http.Request) error {
	looks, err := s.store.q.ListLooks(r.Context())
	if err != nil {
		return err
	}
	if looks == nil {
		looks = []sharedb.Look{}
	}
	writeJSON(w, 200, looks)
	return nil
}

func (s *Server) handleLook(w http.ResponseWriter, r *http.Request) error {
	l, err := s.store.q.GetLook(r.Context(), sharedb.GetLookParams{Owner: r.PathValue("owner"), Name: r.PathValue("name")})
	if errors.Is(err, sql.ErrNoRows) {
		return errf(404, "not_found", "No such look. List them with `spacecat look list`.")
	}
	if err != nil {
		return err
	}
	writeJSON(w, 200, l)
	return nil
}

func (s *Server) handleSaveLook(w http.ResponseWriter, r *http.Request) error {
	var req struct{ Body string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		return errf(400, "bad_request", "%v", err)
	}
	name := r.PathValue("name")
	if name != client.Slugify(name) || req.Body == "" {
		return errf(400, "bad_request", "A look needs a name of lowercase letters, digits and dashes, and a note.")
	}
	return s.store.q.SaveLook(r.Context(), sharedb.SaveLookParams{Owner: viewerOf(r).Name, Name: name, Body: req.Body})
}

func (s *Server) handleDeleteLook(w http.ResponseWriter, r *http.Request) error {
	n, err := s.store.q.DeleteLook(r.Context(), sharedb.DeleteLookParams{Owner: viewerOf(r).Name, Name: r.PathValue("name")})
	if err == nil && n == 0 {
		return errf(404, "not_found", "You have no look of that name.")
	}
	return err
}
