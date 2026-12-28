package spacecat

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/aifoundry-org/spacecat/sharedb"
)

// Pages over git's smart HTTP protocol, read only: `git clone` and
// `git fetch` of BASE/git/@owner/slug.git get the page's main branch, one
// commit per version. It is git's own upload-pack, run on the page's
// repository; nothing here speaks the protocol but the two framing lines
// smart HTTP adds. The door identifies the caller as for /api/; who may
// read the page may clone and fetch it.

// gitRepo is the repository of the page a git request names.
func (s *Server) gitRepo(r *http.Request) (repo, error) {
	v := viewerOf(r)
	slog.Info("git", "method", r.Method, "path", r.URL.Path, "viewer", v.Name, "host", v.Host)
	slug, ok := strings.CutSuffix(r.PathValue("repo"), ".git")
	a, err := s.store.q.GetArtifact(r.Context(), sharedb.GetArtifactParams{Owner: strings.TrimPrefix(r.PathValue("owner"), "@"), Slug: slug})
	if !ok || errors.Is(err, sql.ErrNoRows) {
		return "", errf(http.StatusNotFound, "not_found", "No such page. Clone BASE/git/@owner/slug.git; `spacecat clone PAGE` does it for you.")
	}
	if err != nil {
		return "", err
	}
	if role, err := role(r.Context(), s.store.q, viewerOf(r), a); err != nil || role == roleNone {
		return "", cmp.Or(err, error(errNotFound))
	}
	rp := s.store.repo(a)
	if !rp.exists() {
		return "", errf(http.StatusNotFound, "not_found", "@%s/%s has no version yet.", a.Owner, a.Slug)
	}
	return rp, nil
}

func (s *Server) handleGitRefs(w http.ResponseWriter, r *http.Request) error {
	if r.URL.Query().Get("service") != "git-upload-pack" {
		return errf(http.StatusForbidden, "read_only", "Pages are read only over git: clone and fetch, no push. Publish with `spacecat publish`.")
	}
	rp, err := s.gitRepo(r)
	if err != nil {
		return err
	}
	var refs bytes.Buffer
	if err := rp.uploadPack(r.Context(), nil, &refs, true); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/x-git-upload-pack-advertisement")
	w.Header().Set("Cache-Control", "no-cache")
	io.WriteString(w, "001e# service=git-upload-pack\n0000")
	w.Write(refs.Bytes())
	return nil
}

func (s *Server) handleGitUploadPack(w http.ResponseWriter, r *http.Request) error {
	rp, err := s.gitRepo(r)
	if err != nil {
		return err
	}
	body := r.Body
	if r.Header.Get("Content-Encoding") == "gzip" {
		if body, err = gzip.NewReader(r.Body); err != nil {
			return errf(http.StatusBadRequest, "bad_request", "%v", err)
		}
	}
	w.Header().Set("Content-Type", "application/x-git-upload-pack-result")
	w.Header().Set("Cache-Control", "no-cache")
	if err := rp.uploadPack(r.Context(), body, w, false); err != nil {
		// The answer has begun; all that is left is to say so here.
		slog.Warn("git upload-pack", "path", r.URL.Path, "error", err)
	}
	return nil
}
