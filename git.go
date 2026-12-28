package spacecat

import (
	"bufio"
	"cmp"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/aifoundry-org/spacecat/sharedb"
)

// Pages over git's smart HTTP protocol: `git clone` and `git fetch` of
// BASE/git/@owner/slug.git get the page's main branch, one commit per
// version, and an editor's `git push` of one commit on top of the newest
// version publishes it. It is git's own upload-pack and receive-pack, run
// on the page's repository; what a version may be is decided here.
// Callers say who they are with Basic auth (auth.go); who may read the
// page may clone and fetch it, and pushing needs edit access.

// gitPage is the page a git request names, and its repository.
func (s *Server) gitPage(r *http.Request) (sharedb.Artifact, repo, error) {
	v := viewerOf(r)
	slog.Info("git", "method", r.Method, "path", r.URL.Path, "viewer", v.Name, "host", v.Host)
	slug, ok := strings.CutSuffix(r.PathValue("repo"), ".git")
	a, err := s.store.q.GetArtifact(r.Context(), sharedb.GetArtifactParams{Owner: strings.TrimPrefix(r.PathValue("owner"), "@"), Slug: slug})
	if !ok || errors.Is(err, sql.ErrNoRows) {
		return a, "", errf(http.StatusNotFound, "not_found", "No such page. Clone BASE/git/@owner/slug.git; `spacecat clone PAGE` does it for you.")
	}
	if err != nil {
		return a, "", err
	}
	if role, err := role(r.Context(), s.store.q, v, a); err != nil || role == roleNone {
		return a, "", cmp.Or(err, error(errNotFound))
	}
	rp := s.store.repo(a)
	if !rp.exists() {
		return a, "", errf(http.StatusNotFound, "not_found", "@%s/%s has no version yet.", a.Owner, a.Slug)
	}
	return a, rp, nil
}

// mayPush refuses a pusher who could not publish the page.
func mayPush(ctx context.Context, q *sharedb.Queries, v Viewer, a sharedb.Artifact) error {
	role, err := role(ctx, q, v, a)
	switch {
	case err != nil:
		return err
	case role == roleNone:
		return errNotFound
	case role < roleEdit:
		return errf(http.StatusForbidden, "forbidden", "You can view @%s/%s, and pushing needs edit access. Ask @%s for it.", a.Owner, a.Slug, a.Owner)
	}
	return nil
}

func (s *Server) handleGitRefs(w http.ResponseWriter, r *http.Request) error {
	service := r.URL.Query().Get("service")
	if service != "git-upload-pack" && service != "git-receive-pack" {
		return errf(http.StatusForbidden, "bad_request", "Only git's smart HTTP protocol is served: clone, fetch and push with git 1.6.6 or newer.")
	}
	a, rp, err := s.gitPage(r)
	if err != nil {
		return err
	}
	if service == "git-receive-pack" {
		if err := mayPush(r.Context(), s.store.q, viewerOf(r), a); err != nil {
			return err
		}
	}
	var refs bytes.Buffer
	if err := rp.run(r.Context(), nil, &refs, nil, "-c", "transfer.hideRefs=refs/", "-c", "transfer.hideRefs=!refs/heads/main",
		strings.TrimPrefix(service, "git-"), "--stateless-rpc", "--advertise-refs", string(rp)); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/x-"+service+"-advertisement")
	w.Header().Set("Cache-Control", "no-cache")
	pkt(w, "# service="+service+"\n")
	io.WriteString(w, "0000")
	w.Write(refs.Bytes())
	return nil
}

// gitBody is a request's body, which git gzips when it is large.
func gitBody(w http.ResponseWriter, r *http.Request) (io.Reader, error) {
	body := io.Reader(http.MaxBytesReader(w, r.Body, maxPublish))
	if r.Header.Get("Content-Encoding") == "gzip" {
		zr, err := gzip.NewReader(body)
		if err != nil {
			return nil, errf(http.StatusBadRequest, "bad_request", "%v", err)
		}
		body = zr
	}
	return body, nil
}

func (s *Server) handleGitUploadPack(w http.ResponseWriter, r *http.Request) error {
	_, rp, err := s.gitPage(r)
	if err != nil {
		return err
	}
	body, err := gitBody(w, r)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/x-git-upload-pack-result")
	w.Header().Set("Cache-Control", "no-cache")
	if err := rp.uploadPack(r.Context(), body, w, false); err != nil {
		// The answer has begun; all that is left is to say so here.
		slog.Warn("git upload-pack", "path", r.URL.Path, "error", err)
	}
	return nil
}

// pushCommand is one ref a push would update.
type pushCommand struct{ old, new, ref string }

// handleGitReceivePack takes a push. git's receive-pack stores the objects
// under a ref of its own; the commit then goes through what any new
// version does, and git is told the outcome in its own report.
func (s *Server) handleGitReceivePack(w http.ResponseWriter, r *http.Request) error {
	v := viewerOf(r)
	a, rp, err := s.gitPage(r)
	if err != nil {
		return err
	}
	if err := mayPush(r.Context(), s.store.q, v, a); err != nil {
		return err
	}
	body, err := gitBody(w, r)
	if err != nil {
		return err
	}
	in := bufio.NewReader(body)
	var cmds []pushCommand
	var caps string
	for {
		line, err := readPkt(in)
		if err != nil {
			return errf(http.StatusBadRequest, "bad_request", "Not a git push: %v.", err)
		}
		if line == "" {
			break
		}
		line, c, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "\x00")
		if caps == "" {
			caps = c
		}
		f := strings.Fields(line)
		if len(f) != 3 {
			return errf(http.StatusBadRequest, "bad_request", "Pushes from shallow clones and signed pushes are not taken: %q.", line)
		}
		cmds = append(cmds, pushCommand{f[0], f[1], f[2]})
	}
	w.Header().Set("Content-Type", "application/x-git-receive-pack-result")
	w.Header().Set("Cache-Control", "no-cache")
	if len(cmds) != 1 || cmds[0].ref != "refs/heads/main" || strings.Trim(cmds[0].new, "0") == "" {
		refused := errf(http.StatusBadRequest, "bad_request", "This page takes only main, and one commit: git push origin HEAD:main.")
		report(w, caps, cmds, refused)
		return nil
	}
	c := cmds[0]
	ctx := r.Context()
	incoming := "refs/incoming/" + rand.Text()
	defer rp.git(context.WithoutCancel(ctx), nil, nil, "update-ref", "-d", incoming)
	var fwd, out bytes.Buffer
	pkt(&fwd, strings.Repeat("0", len(c.old))+" "+c.new+" "+incoming+"\x00report-status\n")
	io.WriteString(&fwd, "0000")
	err = rp.run(ctx, io.MultiReader(&fwd, in), &out, nil, "-c", "receive.fsckObjects=true", "receive-pack", "--stateless-rpc", string(rp))
	if err != nil || !strings.Contains(out.String(), "unpack ok") || !strings.Contains(out.String(), "ok "+incoming) {
		slog.Warn("git receive-pack", "path", r.URL.Path, "error", err, "out", out.String())
		report(w, caps, cmds, errf(http.StatusBadRequest, "bad_request", "The pushed objects were not taken: %s", strings.Join(strings.Fields(out.String()+fmt.Sprint(err)), " ")))
		return nil
	}
	n, warnings, err := s.acceptPush(ctx, &a, v, c)
	if err != nil {
		report(w, caps, cmds, err)
		return nil
	}
	s.notify(artifactKey(a.ID))
	msgs := []string{fmt.Sprintf("Published version %d of “%s”: %s/@%s/%s", n, a.Title, s.BaseURL(), a.Owner, a.Slug)}
	for _, warning := range warnings {
		msgs = append(msgs, "  ! "+warning)
	}
	report(w, caps, cmds, nil, msgs...)
	return nil
}

// acceptPush makes the pushed commit the page's next version, as a publish
// would, and returns its number and what lint says of it. a gets the
// title and description the commit's .share.json gives.
func (s *Server) acceptPush(ctx context.Context, a *sharedb.Artifact, v Viewer, c pushCommand) (n int64, warnings []string, err error) {
	rp := s.store.repo(*a)
	var m meta
	err = s.store.tx(ctx, func(q *sharedb.Queries, _ *sql.Tx) error {
		if *a, err = q.GetArtifact(ctx, sharedb.GetArtifactParams{Owner: a.Owner, Slug: a.Slug}); err != nil {
			return err
		}
		if err := mayPush(ctx, q, v, *a); err != nil {
			return err
		}
		latest, err := s.latest(ctx, *a)
		if err != nil {
			return err
		}
		if strings.Trim(c.old, "0") != "" && c.old != latest.Commit || strings.Trim(c.old, "0") == "" && latest.Commit != "" {
			return errf(http.StatusConflict, "conflict", "fetch first: main is at version %d, by %s, since you fetched; git pull --rebase, then push again", latest.Number, latest.Author)
		}
		if m, err = rp.checkPush(ctx, c.new, latest.Commit, v); err != nil {
			return err
		}
		a.Title, a.Description = m.Title, m.Description
		n, err = s.accept(ctx, q, a, v, latest, c.new)
		return err
	})
	if err != nil {
		return 0, nil, err
	}
	files, err := rp.contents(ctx, c.new)
	return n, lint(files, m.Description), err
}

// readPkt reads one pkt-line; "" is a flush.
func readPkt(r io.Reader) (string, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return "", err
	}
	n, err := strconv.ParseUint(string(hdr[:]), 16, 16)
	if err != nil || n == 0 {
		return "", err
	}
	if n < 4 {
		return "", fmt.Errorf("bad pkt-line length %d", n)
	}
	buf := make([]byte, n-4)
	_, err = io.ReadFull(r, buf)
	return string(buf), err
}

func pkt(w io.Writer, s string) { fmt.Fprintf(w, "%04x%s", len(s)+4, s) }

// report answers a push as receive-pack would: every ref taken, or every
// one refused with why, and msgs shown as remote: lines if git listens.
func report(w io.Writer, caps string, cmds []pushCommand, refused error, msgs ...string) {
	var rep bytes.Buffer
	pkt(&rep, "unpack ok\n")
	for _, c := range cmds {
		if refused == nil {
			pkt(&rep, "ok "+c.ref+"\n")
			continue
		}
		var ae *apiError
		why := refused.Error()
		if errors.As(refused, &ae) {
			why = ae.Msg
		}
		pkt(&rep, "ng "+c.ref+" "+strings.Join(strings.Fields(why), " ")+"\n")
	}
	io.WriteString(&rep, "0000")
	f := strings.Fields(caps)
	if !slices.Contains(f, "side-band-64k") && !slices.Contains(f, "side-band") {
		w.Write(rep.Bytes())
		return
	}
	for _, m := range msgs {
		pkt(w, "\x02"+m+"\n")
	}
	for b := rep.Bytes(); len(b) > 0; {
		chunk := b[:min(len(b), 990)]
		pkt(w, "\x01"+string(chunk))
		b = b[len(chunk):]
	}
	io.WriteString(w, "0000")
}

// writeGitErr refuses a git request in plain text, which git shows as
// remote: lines.
func writeGitErr(w http.ResponseWriter, err error) {
	var ae *apiError
	if !errors.As(err, &ae) {
		ae = errf(http.StatusInternalServerError, "internal", "%v", err)
	}
	http.Error(w, ae.Msg, ae.Status)
}
