package spacecat

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/aifoundry-org/spacecat/sharedb"
)

// A draft is the page's next version, proposed but not yet a version: the
// commit at refs/heads/draft. Its owner and editors see it; a person, never
// an agent, publishes it.
const draftRef = "refs/heads/draft"

type draftJSON struct {
	Author    string    `json:"author"`
	Agent     bool      `json:"agent"`
	Message   string    `json:"message"`
	Changed   string    `json:"changed"` // against the newest version, as git puts it
	CreatedAt time.Time `json:"created_at"`
}

// draft is the page's draft commit, or "".
func (r repo) draft(ctx context.Context) (string, error) {
	if !r.exists() {
		return "", nil
	}
	out, err := r.git(ctx, nil, nil, "for-each-ref", "--format=%(objectname)", draftRef)
	return strings.TrimSpace(string(out)), err
}

func (r repo) describeDraft(ctx context.Context, commit, against string) (*draftJSON, error) {
	out, err := r.git(ctx, nil, nil, "show", "-s", "--format=%an%x00%aI%x00%B", commit)
	if err != nil {
		return nil, err
	}
	f := strings.SplitN(string(out), "\x00", 3)
	d := &draftJSON{Author: f[0]}
	if d.CreatedAt, err = time.Parse(time.RFC3339, f[1]); err != nil {
		return nil, err
	}
	msg, agent := strings.CutSuffix(strings.TrimSpace(f[2]), strings.TrimSpace(viaShelley))
	d.Message, d.Agent = strings.TrimSpace(msg), agent
	if against == "" {
		d.Changed = "the first version"
		return d, nil
	}
	stat, err := r.git(ctx, nil, nil, "diff", "--shortstat", against, commit, "--", ".", ":(exclude)"+metaFile)
	d.Changed = strings.TrimSpace(string(stat))
	return d, err
}

// meta reads the title and description a commit carries.
func (r repo) meta(ctx context.Context, commit string) (m meta, err error) {
	out, err := r.git(ctx, nil, nil, "cat-file", "blob", commit+":"+metaFile)
	if err != nil {
		return m, err
	}
	return m, json.Unmarshal(out, &m)
}

// propose a draft: files on top of the page's draft, or of its newest version.
func (s *Server) proposeDraft(ctx context.Context, a sharedb.Artifact, v Viewer, req publishRequest) error {
	repo := s.store.repo(a)
	latest, err := s.latest(ctx, a)
	if err != nil {
		return err
	}
	old, err := repo.draft(ctx)
	if err != nil {
		return err
	}
	commit, err := repo.propose(ctx, latest.Commit, req.Files, meta{a.Title, a.Description}, v, req.Message, time.Now())
	if err != nil {
		return err
	}
	for _, prior := range []string{old, latest.Commit} {
		if prior == "" {
			continue
		}
		if same, err := repo.sameTree(ctx, prior, commit); err != nil {
			return err
		} else if same {
			return errf(409, "unchanged", "Nothing changed: this is the same as what is there.")
		}
		break
	}
	_, err = repo.git(ctx, nil, nil, "update-ref", draftRef, commit)
	return err
}

func (s *Server) handlePublishDraft(w http.ResponseWriter, r *http.Request) error {
	a, _, err := s.load(r, roleEdit)
	if err != nil {
		return err
	}
	v := viewerOf(r)
	if v.Agent {
		return errf(403, "forbidden", "A person publishes a draft, in the browser at %s/@%s/%s. Tell them it is ready.", s.BaseURL(), a.Owner, a.Slug)
	}
	ctx := r.Context()
	repo := s.store.repo(a)
	err = s.store.tx(ctx, func(q *sharedb.Queries, _ *sql.Tx) error {
		draft, err := repo.draft(ctx)
		if err != nil {
			return err
		}
		if draft == "" {
			return errf(404, "not_found", "@%s/%s has no draft.", a.Owner, a.Slug)
		}
		latest, err := s.latest(ctx, a)
		if err != nil {
			return err
		}
		m, err := repo.meta(ctx, draft)
		if err != nil {
			return err
		}
		a.Title, a.Description = m.Title, m.Description
		d, err := repo.describeDraft(ctx, draft, "")
		if err != nil {
			return err
		}
		commit, err := repo.repropose(ctx, latest.Commit, draft, v, d.Message)
		if err != nil {
			return err
		}
		if _, err := s.accept(ctx, q, &a, v, latest, commit); err != nil {
			return err
		}
		_, err = repo.git(ctx, nil, nil, "update-ref", "-d", draftRef)
		return err
	})
	if err != nil {
		return err
	}
	s.notify(artifactKey(a.ID))
	return s.handleGet(w, r)
}

func (s *Server) handleDiscardDraft(w http.ResponseWriter, r *http.Request) error {
	a, _, err := s.load(r, roleEdit)
	if err != nil {
		return err
	}
	if _, err := s.store.repo(a).git(r.Context(), nil, nil, "update-ref", "-d", draftRef); err != nil {
		return err
	}
	s.notify(artifactKey(a.ID))
	return s.handleGet(w, r)
}
