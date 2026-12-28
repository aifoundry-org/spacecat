package spacecat

import (
	"context"
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"html/template"
	"io/fs"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aifoundry-org/spacecat/client"
	"github.com/aifoundry-org/spacecat/sharedb"
)

//go:embed web
var webFS embed.FS

// Viewer is who a request comes from.
type Viewer struct {
	// Name is how the viewer is known: a UNIX username of this host, or a
	// tailnet login that has not been linked to one.
	Name string
	// Login is the tailnet login behind a browser request, if any.
	Login string
	// Agent is true for requests over the Unix socket or with Basic auth
	// (a Shelley, a CLI, git), false for a person in a browser.
	Agent bool
	// Host is the machine an agent with Basic auth said it calls from, if any.
	Host string
}

func (v Viewer) principals() []string {
	if v.Login != "" && v.Login != v.Name {
		return []string{v.Name, v.Login}
	}
	return []string{v.Name}
}

// Server serves the API, the viewer shell and the shared content.
type Server struct {
	store *Store
	// IdP checks what callers say with Basic auth.
	IdP IdP
	// Identify names the caller of a request, or fails.
	identify func(*http.Request) (Viewer, error)
	// BaseURL is where browsers reach the service, e.g. https://share-host.tailnet.ts.net.
	BaseURL func() string
	// GitBase is where programs on this machine reach the git routes, when
	// BaseURL cannot (a sign-in proxy); nil: BaseURL.
	GitBase func() string

	mu   sync.Mutex
	subs map[string]map[chan struct{}]struct{}
	// took is when each user's agent last asked for its whole inbox: a
	// Shelley that delivers comments to conversations itself.
	took map[string]time.Time
}

// NewServer returns a Server. identify must resolve tailnet logins that
// were linked to UNIX users itself, with (*Server).Resolve.
func NewServer(store *Store, baseURL func() string) *Server {
	return &Server{store: store, IdP: DoorIdP{}, BaseURL: baseURL, subs: map[string]map[chan struct{}]struct{}{}, took: map[string]time.Time{}}
}

// Resolve turns a tailnet login into a Viewer, using the linked UNIX user if any.
func (s *Server) Resolve(ctx context.Context, login string) (Viewer, error) {
	name, err := s.store.q.GetLink(ctx, login)
	if errors.Is(err, sql.ErrNoRows) {
		return Viewer{Name: login, Login: login}, nil
	}
	return Viewer{Name: name, Login: login}, err
}

// --- change notification ---

func (s *Server) notify(keys ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range keys {
		for ch := range s.subs[k] {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}
}

func (s *Server) subscribe(key string) (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	s.mu.Lock()
	if s.subs[key] == nil {
		s.subs[key] = map[chan struct{}]struct{}{}
	}
	s.subs[key][ch] = struct{}{}
	s.mu.Unlock()
	return ch, func() {
		s.mu.Lock()
		delete(s.subs[key], ch)
		s.mu.Unlock()
	}
}

func artifactKey(id int64) string { return "a:" + strconv.FormatInt(id, 10) }
func ownerKey(name string) string { return "u:" + name }

// --- errors ---

type apiError struct {
	Status int    `json:"-"`
	Code   string `json:"code"`
	Msg    string `json:"error"`
}

func (e *apiError) Error() string { return e.Msg }

func errf(status int, code, format string, a ...any) *apiError {
	return &apiError{Status: status, Code: code, Msg: fmt.Sprintf(format, a...)}
}

var errNotFound = errf(http.StatusNotFound, "not_found", "No such page, or it is not shared with you. Ask its owner to share it.")

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	var ae *apiError
	if !errors.As(err, &ae) {
		ae = errf(http.StatusInternalServerError, "internal", "%v", err)
	}
	writeJSON(w, ae.Status, ae)
}

// --- routing ---

type ctxKey struct{}

func viewerName(r *http.Request) string {
	v, _ := r.Context().Value(ctxKey{}).(Viewer)
	return v.Name
}

func (s *Server) gitBase() string {
	if s.GitBase != nil {
		return s.GitBase()
	}
	return s.BaseURL()
}

func viewerOf(r *http.Request) Viewer { return r.Context().Value(ctxKey{}).(Viewer) }

// Handler returns the HTTP handler for one door. browser says whether the
// callers are browsers, which get the cross-site checks; identify names the
// caller.
func (s *Server) Handler(browser bool, identify func(*http.Request) (Viewer, error)) http.Handler {
	mux := http.NewServeMux()
	api := func(pattern string, fn func(http.ResponseWriter, *http.Request) error) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set(client.APIHeader, strconv.Itoa(client.APIVersion))
			err := checkAPI(r)
			if err == nil {
				err = fn(w, r)
			}
			if err != nil {
				slog.Warn("request refused", "method", r.Method, "path", r.URL.Path, "viewer", viewerName(r), "host", viewerOf(r).Host, "error", err)
				if strings.HasPrefix(r.URL.Path, "/git/") {
					writeGitErr(w, err)
					return
				}
				writeErr(w, err)
			}
		})
	}
	api("GET /api/me", s.handleMe)
	api("POST /api/link", s.handleMintLink)
	api("GET /api/artifacts", s.handleList)
	api("POST /api/artifacts", s.handlePublish)
	api("GET /api/looks", s.handleLooks)
	api("GET /api/looks/{owner}/{name}", s.handleLook)
	api("PUT /api/looks/{name}", s.handleSaveLook)
	api("DELETE /api/looks/{name}", s.handleDeleteLook)
	api("GET /api/inbox", s.handleInbox)
	api("GET /api/inbox/waiting", s.handleInboxWaiting)
	api("POST /api/inbox/ack", s.handleInboxAck)
	api("POST /api/inbox/done", s.handleInboxDone)
	api("GET /api/a/{owner}/{slug}", s.handleGet)
	api("PATCH /api/a/{owner}/{slug}", s.handlePatch)
	api("DELETE /api/a/{owner}/{slug}", s.handleDelete)
	api("GET /api/a/{owner}/{slug}/events", s.handleEvents)
	api("POST /api/a/{owner}/{slug}/status", s.handleStatus)
	api("GET /api/a/{owner}/{slug}/versions", s.handleVersions)
	api("POST /api/a/{owner}/{slug}/restore", s.handleRestore)
	api("POST /api/a/{owner}/{slug}/draft/publish", s.handlePublishDraft)
	api("DELETE /api/a/{owner}/{slug}/draft", s.handleDiscardDraft)
	api("GET /api/a/{owner}/{slug}/files/{path...}", s.handleFile)
	api("PUT /api/a/{owner}/{slug}/grants", s.handleSetGrant)
	api("DELETE /api/a/{owner}/{slug}/grants/{principal}", s.handleDeleteGrant)
	api("GET /api/a/{owner}/{slug}/comments", s.handleComments)
	api("POST /api/a/{owner}/{slug}/comments", s.handleCreateComment)
	api("PATCH /api/a/{owner}/{slug}/comments/{id}", s.handlePatchComment)
	api("DELETE /api/a/{owner}/{slug}/comments/{id}", s.handleDeleteComment)
	api("POST /api/a/{owner}/{slug}/comments/{id}/reactions", s.handleReact)
	api("POST /api/a/{owner}/{slug}/comments/{id}/ask", s.handleAsk)
	api("POST /api/a/{owner}/{slug}/comments/{id}/retry", s.handleRetry)
	api("POST /api/a/{owner}/{slug}/comments/{id}/handed", s.handleHanded)
	api("GET /api/a/{owner}/{slug}/records", s.handleRecords)
	api("POST /api/a/{owner}/{slug}/records", s.handleCreateRecord)
	api("PATCH /api/a/{owner}/{slug}/records/{id}", s.handleUpdateRecord)
	api("DELETE /api/a/{owner}/{slug}/records/{id}", s.handleDeleteRecord)
	api("POST /api/a/{owner}/{slug}/seen", s.handleSeen)
	api("GET /api/notices", s.handleNotices)
	api("POST /api/notices/seen", s.handleSeen)
	api("GET /api/notices/push", s.handleNoticePush)
	api("POST /api/notices/pushed", s.handleNoticePushed)
	api("GET /c/{owner}/{slug}/{version}/{path...}", s.handleContent)
	api("GET /git/{owner}/{repo}/info/refs", s.handleGitRefs)
	api("POST /git/{owner}/{repo}/git-upload-pack", s.handleGitUploadPack)
	api("POST /git/{owner}/{repo}/git-receive-pack", s.handleGitReceivePack)
	api("GET /link", s.handleLinkPage)
	api("POST /link", s.handleLink)

	static, _ := fs.Sub(webFS, "web")
	files := http.StripPrefix("/static/", http.FileServerFS(static))
	mux.HandleFunc("GET /static/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
	shell := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'")
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, static, "shell.html")
	}
	// The dashboard at /, and a page's viewer at /@owner/slug.
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(r.URL.Path, "/")
		if r.URL.Path != "/" && (len(parts) != 3 || !strings.HasPrefix(parts[1], "@") || parts[2] == "") {
			http.NotFound(w, r)
			return
		}
		shell(w, r)
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if browser && (strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/link") {
			// Shared pages run scripts in a sandboxed frame served from this
			// host. Nothing they send may act as the person looking at them:
			// their requests are cross-site, and are refused here.
			// Only following a link to /link, at the top of a tab, may come
			// from elsewhere: it shows a page that asks, and links nothing.
			site := r.Header.Get("Sec-Fetch-Site")
			followed := r.Method == "GET" && r.URL.Path == "/link" &&
				r.Header.Get("Sec-Fetch-Mode") == "navigate" && r.Header.Get("Sec-Fetch-Dest") == "document"
			// A program (Basic auth, and no Sec-Fetch-Site: browsers send it).
			_, _, basic := r.BasicAuth()
			program := site == "" && basic
			if site != "same-origin" && site != "none" && !followed && !program {
				slog.Warn("cross-site request refused", "method", r.Method, "path", r.URL.Path, "sec-fetch-site", site, "user-agent", r.UserAgent())
				writeErr(w, errf(http.StatusForbidden, "cross_site", "Cross-site requests are not accepted."))
				return
			}
		}
		// Browsers send Sec-Fetch-Site and git does not: a shared page
		// reaches nothing under /git/ from its reader's browser either.
		if site := r.Header.Get("Sec-Fetch-Site"); browser && strings.HasPrefix(r.URL.Path, "/git/") && site != "" && site != "same-origin" && site != "none" {
			writeErr(w, errf(http.StatusForbidden, "cross_site", "Cross-site requests are not accepted."))
			return
		}
		v, err := s.caller(r, identify)
		if err != nil {
			slog.Warn("caller refused", "method", r.Method, "path", r.URL.Path, "error", err)
			if err.Status == http.StatusUnauthorized {
				w.Header().Set("WWW-Authenticate", `Basic realm="spacecat"`)
			}
			if strings.HasPrefix(r.URL.Path, "/git/") {
				writeGitErr(w, err)
				return
			}
			writeErr(w, err)
			return
		}
		mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, v)))
	})
}

// --- access ---

const (
	roleNone = iota
	roleView
	roleEdit
	roleOwner
)

var roleNames = []string{"", "view", "edit", "owner"}

// role is what v may do with a. q is the transaction to read in, if any:
// the store has one connection, so a read outside it would wait forever.
func role(ctx context.Context, q *sharedb.Queries, v Viewer, a sharedb.Artifact) (int, error) {
	if a.Owner == v.Name {
		return roleOwner, nil
	}
	grants, err := q.ListGrants(ctx, a.ID)
	if err != nil {
		return roleNone, err
	}
	role := roleNone
	if a.Access == "everyone" {
		role = roleView
	}
	for _, g := range grants {
		if slices.Contains(v.principals(), g.Principal) {
			role = max(role, slices.Index(roleNames, g.Role))
		}
	}
	return role, nil
}

// load finds the artifact a request names and checks the viewer has at least need.
func (s *Server) load(r *http.Request, need int) (sharedb.Artifact, int, error) {
	owner := strings.TrimPrefix(r.PathValue("owner"), "@")
	a, err := s.store.q.GetArtifact(r.Context(), sharedb.GetArtifactParams{Owner: owner, Slug: r.PathValue("slug")})
	if errors.Is(err, sql.ErrNoRows) {
		return a, roleNone, errNotFound
	}
	if err != nil {
		return a, roleNone, err
	}
	role, err := role(r.Context(), s.store.q, viewerOf(r), a)
	if err != nil {
		return a, role, err
	}
	if role == roleNone {
		return a, role, errNotFound
	}
	if role < need {
		return a, role, errf(http.StatusForbidden, "forbidden",
			"You can %s @%s/%s, and this needs %s access. Ask @%s to change your role.",
			roleNames[role], a.Owner, a.Slug, roleNames[need], a.Owner)
	}
	return a, role, nil
}

// loadVersion is load for reading a version: anyone who can view reads the
// published ones, and those who can edit read the draft.
func (s *Server) loadVersion(r *http.Request, spec string) (sharedb.Artifact, int, error) {
	if spec == "draft" {
		return s.load(r, roleEdit)
	}
	return s.load(r, roleView)
}

// --- artifacts ---

type artifactJSON struct {
	Owner       string          `json:"owner"`
	Slug        string          `json:"slug"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Access      string          `json:"access"`
	Role        string          `json:"role"`
	Version     int64           `json:"version"`
	Records     int64           `json:"records"`
	Shared      bool            `json:"shared"` // with at least one named person
	People      []string        `json:"people"` // the owner and those it is shared with
	Status      json.RawMessage `json:"status,omitempty"`
	Listening   bool            `json:"listening"`
	// Conversation is the Shelley conversation that published the page; only its owner sees it.
	Conversation string     `json:"conversation_id,omitempty"`
	Draft        *draftJSON `json:"draft,omitempty"` // for those who may edit
	Comments     int        `json:"open_comments"`
	// Questions are the open threads the page's Shelley started that no
	// person has answered, and what it says needs research; for those who may edit.
	Questions []questionJSON  `json:"questions,omitempty"`
	URL       string          `json:"url"`
	UpdatedAt time.Time       `json:"updated_at"`
	Grants    []sharedb.Grant `json:"grants,omitempty"`
	// Warnings is advice on what was just published.
	Warnings []string `json:"warnings,omitempty"`
}

type questionJSON struct {
	ID       int64  `json:"id"`
	Body     string `json:"body"`
	Research bool   `json:"research,omitempty"`
	Handed   bool   `json:"handed,omitempty"`
}

func (s *Server) describe(ctx context.Context, a sharedb.Artifact, role int) (artifactJSON, error) {
	out := artifactJSON{
		Owner: a.Owner, Slug: a.Slug, Title: a.Title, Description: a.Description, Access: a.Access,
		Role: roleNames[role], Listening: a.ConversationID != "", UpdatedAt: a.UpdatedAt,
		URL: s.BaseURL() + "/@" + a.Owner + "/" + a.Slug,
	}
	if a.Status != "" {
		out.Status = json.RawMessage(a.Status)
	}
	repo := s.store.repo(a)
	vs, err := repo.versions(ctx)
	if err != nil {
		return out, err
	}
	out.Version = int64(len(vs))
	if role >= roleEdit {
		draft, err := repo.draft(ctx)
		if err != nil {
			return out, err
		}
		if draft != "" {
			against := ""
			if len(vs) > 0 {
				against = vs[len(vs)-1].Commit
			}
			if out.Draft, err = repo.describeDraft(ctx, draft, against); err != nil {
				return out, err
			}
		}
	}
	comments, err := s.store.q.ListComments(ctx, a.ID)
	if err != nil {
		return out, err
	}
	out.Comments, out.Questions = 0, nil
	answered := map[int64]bool{}
	for _, c := range comments {
		if c.ParentID != nil && !c.Agent {
			answered[*c.ParentID] = true
		}
	}
	for _, c := range comments {
		if c.ParentID != nil || c.Resolved {
			continue
		}
		out.Comments++
		if role >= roleEdit && c.Agent && c.Author == a.Owner && (c.Research || !answered[c.ID]) {
			out.Questions = append(out.Questions, questionJSON{ID: c.ID, Body: c.Body, Research: c.Research, Handed: c.Handed})
		}
	}
	if out.Records, err = s.store.q.CountRecords(ctx, a.ID); err != nil {
		return out, err
	}
	grants, err := s.store.q.ListGrants(ctx, a.ID)
	if err != nil {
		return out, err
	}
	out.Shared = len(grants) > 0
	out.People = []string{a.Owner}
	for _, g := range grants {
		out.People = append(out.People, g.Principal)
	}
	if role == roleOwner {
		out.Grants = grants
		out.Conversation = a.ConversationID
	}
	return out, nil
}

// people lists who a page is for: its owner and those it is shared with.
func (s *Server) people(ctx context.Context, a sharedb.Artifact) ([]string, error) {
	grants, err := s.store.q.ListGrants(ctx, a.ID)
	out := []string{a.Owner}
	for _, g := range grants {
		out = append(out, g.Principal)
	}
	return out, err
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) error {
	v := viewerOf(r)
	writeJSON(w, 200, map[string]any{"name": v.Name, "login": v.Login, "agent": v.Agent, "host": v.Host, "base_url": s.BaseURL(), "git_base": s.gitBase(), "api": client.APIVersion, "delivers": s.delivers(v.Name)})
	return nil
}

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) error {
	v := viewerOf(r)
	rows, err := s.store.q.ListArtifacts(r.Context(), v.principals())
	if err != nil {
		return err
	}
	// ?conversation=ID,ID keeps the pages those conversations published.
	var from []string
	if c := r.URL.Query().Get("conversation"); c != "" {
		from = strings.Split(c, ",")
	}
	out := []artifactJSON{}
	for _, a := range rows {
		if from != nil && (a.Owner != v.Name || !slices.Contains(from, a.ConversationID)) {
			continue
		}
		role, err := role(r.Context(), s.store.q, v, a)
		if err != nil {
			return err
		}
		d, err := s.describe(r.Context(), a, role)
		if err != nil {
			return err
		}
		d.Grants = nil
		out = append(out, d)
	}
	writeJSON(w, 200, out)
	return nil
}

func (s *Server) handleGet(w http.ResponseWriter, r *http.Request) error {
	a, role, err := s.load(r, roleView)
	if err != nil {
		return err
	}
	d, err := s.describe(r.Context(), a, role)
	if err != nil {
		return err
	}
	writeJSON(w, 200, d)
	return nil
}

type publishRequest struct {
	Owner          string            `json:"owner"` // default: the caller
	Slug           string            `json:"slug"`  // default: from the title
	Title          string            `json:"title"`
	Description    string            `json:"description"`
	Message        string            `json:"message"`
	ConversationID string            `json:"conversation_id"`
	Files          map[string][]byte `json:"files"` // path -> content; empty opens a "working on it" page
	// Replace publishes even over a version the caller has not read.
	Replace bool `json:"replace"`
	// Draft proposes the files as the page's draft, for a person to publish.
	Draft bool `json:"draft"`
	// Base is the site the files were cut from: links starting with / that
	// no published file answers are pointed there.
	Base string `json:"base"`
}

const maxPublish = 64 << 20

var (
	metaDescription = regexp.MustCompile(`(?i)<meta\s+name=["']description["']\s+content="([^"]*)"`)
	firstParagraph  = regexp.MustCompile(`(?is)<p[\s>][^<]*(?:<[^/p][^>]*>[^<]*|</[^p][^>]*>[^<]*)*`)
	tagRE           = regexp.MustCompile(`<[^>]*>`)
)

// describePage is the description of a page that came with none: its meta
// description, or the start of its first paragraph.
func describePage(page []byte) string {
	if m := metaDescription.FindSubmatch(page); m != nil {
		return html.UnescapeString(string(m[1]))
	}
	text := strings.Join(strings.Fields(html.UnescapeString(tagRE.ReplaceAllString(string(firstParagraph.Find(page)), " "))), " ")
	if r := []rune(text); len(r) > 200 {
		text = strings.TrimSpace(string(r[:200])) + "…"
	}
	return text
}

func (s *Server) handlePublish(w http.ResponseWriter, r *http.Request) error {
	v := viewerOf(r)
	var req publishRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPublish)).Decode(&req); err != nil {
		return errf(400, "bad_request", "%v", err)
	}
	if req.Owner == "" {
		req.Owner = v.Name
	}
	if req.Slug == "" {
		req.Slug = client.SlugFor(req.Title)
	}
	if req.Slug == "" || req.Slug != client.Slugify(req.Slug) {
		return errf(400, "bad_request", "Give a title, or a slug of lowercase letters, digits and dashes.")
	}
	delete(req.Files, metaFile)
	for p := range req.Files {
		if !fs.ValidPath(p) || p == "." {
			return errf(400, "bad_request", "Bad file path %q: use relative paths inside the page's folder.", p)
		}
	}
	if req.Base != "" {
		if err := rebase(req.Files, req.Base); err != nil {
			return errf(400, "bad_request", "%v", err)
		}
	}
	given := req.Description
	if given == "" && len(req.Files) > 0 {
		req.Description = describePage(req.Files[entry(slices.Collect(maps.Keys(req.Files)))])
	}
	ctx := r.Context()
	var a sharedb.Artifact
	var created bool
	err := s.store.tx(ctx, func(q *sharedb.Queries, _ *sql.Tx) error {
		var err error
		a, err = q.GetArtifact(ctx, sharedb.GetArtifactParams{Owner: req.Owner, Slug: req.Slug})
		switch {
		case errors.Is(err, sql.ErrNoRows):
			if req.Owner != v.Name {
				return errNotFound
			}
			if req.Title == "" {
				req.Title = req.Slug
			}
			created = true
			a, err = q.CreateArtifact(ctx, sharedb.CreateArtifactParams{
				Owner: req.Owner, Slug: req.Slug, Title: req.Title, Description: req.Description, ConversationID: req.ConversationID,
			})
			if err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			role, err := role(ctx, q, v, a)
			if err != nil {
				return err
			}
			if role == roleNone {
				return errNotFound
			}
			if role < roleEdit {
				return errf(403, "forbidden", "You can view @%s/%s but not change it. Ask @%s for edit access, or publish your own copy under another slug.", a.Owner, a.Slug, a.Owner)
			}
			if req.Title != "" {
				a.Title = req.Title
			}
			if req.Description != "" {
				a.Description = req.Description
			}
			// The conversation that listens for @shelley stays with the owner's side.
			if req.ConversationID != "" && a.Owner == v.Name {
				a.ConversationID = req.ConversationID
			}
		}
		if len(req.Files) == 0 {
			if !created {
				return errf(400, "bad_request", "No files to publish.")
			}
			return nil
		}
		if req.Draft {
			return s.proposeDraft(ctx, a, v, req)
		}
		repo := s.store.repo(a)
		latest, err := s.latest(ctx, a)
		if err != nil {
			return err
		}
		if !req.Replace {
			if err := hasRead(ctx, q, a, v, latest); err != nil {
				return err
			}
		}
		commit, err := repo.propose(ctx, latest.Commit, req.Files, meta{a.Title, a.Description}, v, req.Message, time.Now())
		if err != nil {
			return err
		}
		_, err = s.accept(ctx, q, &a, v, latest, commit)
		return err
	})
	if err != nil {
		return err
	}
	s.notify(artifactKey(a.ID))
	d, err := s.describe(ctx, a, roleOwner)
	if err != nil {
		return err
	}
	d.Grants = nil
	if len(req.Files) > 0 {
		d.Warnings = lint(req.Files, given)
	}
	writeJSON(w, 200, d)
	return nil
}

func updateParams(a sharedb.Artifact) sharedb.UpdateArtifactParams {
	return sharedb.UpdateArtifactParams{
		Title: a.Title, Description: a.Description, Access: a.Access,
		ConversationID: a.ConversationID, Status: a.Status, ID: a.ID,
	}
}

func (s *Server) handlePatch(w http.ResponseWriter, r *http.Request) error {
	a, role, err := s.load(r, roleEdit)
	if err != nil {
		return err
	}
	var req struct{ Title, Description, Access *string }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return errf(400, "bad_request", "%v", err)
	}
	if req.Title != nil && *req.Title != "" {
		a.Title = *req.Title
	}
	if req.Description != nil {
		a.Description = *req.Description
	}
	if req.Access != nil {
		if role < roleOwner {
			return errf(403, "forbidden", "Only the owner, @%s, decides who can open this.", a.Owner)
		}
		if *req.Access != "restricted" && *req.Access != "everyone" {
			return errf(400, "bad_request", "access is restricted or everyone")
		}
		a.Access = *req.Access
	}
	if err := s.store.q.UpdateArtifact(r.Context(), updateParams(a)); err != nil {
		return err
	}
	s.notify(artifactKey(a.ID))
	return s.handleGet(w, r)
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) error {
	a, _, err := s.load(r, roleOwner)
	if err != nil {
		return err
	}
	if err := s.store.q.DeleteArtifact(r.Context(), a.ID); err != nil {
		return err
	}
	if err := os.RemoveAll(string(s.store.repo(a))); err != nil {
		return err
	}
	s.notify(artifactKey(a.ID))
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// handleStatus records what the agent says it is doing; the open tabs show it.
func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) error {
	a, _, err := s.load(r, roleEdit)
	if err != nil {
		return err
	}
	var req struct {
		Text string `json:"text"` // empty: done
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return errf(400, "bad_request", "%v", err)
	}
	type status struct {
		Text  string    `json:"text"`
		Done  []string  `json:"done"`
		Since time.Time `json:"since"`
		By    string    `json:"by"`
	}
	if req.Text == "" {
		a.Status = ""
	} else {
		st := status{Since: time.Now().UTC(), By: viewerOf(r).Name, Done: []string{}}
		if a.Status != "" {
			var old status
			if err := json.Unmarshal([]byte(a.Status), &old); err != nil {
				return err
			}
			st.Since, st.Done = old.Since, append(old.Done, old.Text)
		}
		st.Text = req.Text
		b, _ := json.Marshal(st)
		a.Status = string(b)
	}
	if err := s.store.q.UpdateArtifact(r.Context(), updateParams(a)); err != nil {
		return err
	}
	s.notify(artifactKey(a.ID))
	writeJSON(w, 200, map[string]any{"viewers": s.watchers(a.ID)})
	return nil
}

func (s *Server) watchers(id int64) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.subs[artifactKey(id)])
}

// handleEvents is a server-sent event stream: one "change" whenever anything
// about the artifact changes. Clients then fetch what they show.
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) error {
	a, _, err := s.load(r, roleView)
	if err != nil {
		return err
	}
	ch, cancel := s.subscribe(artifactKey(a.ID))
	defer cancel()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	rc := http.NewResponseController(w)
	fmt.Fprint(w, ": ok\n\n")
	rc.Flush()
	keepalive := time.NewTicker(25 * time.Second)
	defer keepalive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return nil
		case <-ch:
			fmt.Fprint(w, "event: change\ndata: {}\n\n")
		case <-keepalive.C:
			fmt.Fprint(w, ": keepalive\n\n")
		}
		if err := rc.Flush(); err != nil {
			return nil
		}
	}
}

// --- versions ---

type versionJSON struct {
	Number    int64     `json:"number"`
	Commit    string    `json:"commit"`
	Author    string    `json:"author"`
	Agent     bool      `json:"agent"`
	Message   string    `json:"message"`
	Files     []string  `json:"files"`
	CreatedAt time.Time `json:"created_at"`
}

// latest is the page's newest version; the zero version if it has none.
func (s *Server) latest(ctx context.Context, a sharedb.Artifact) (version, error) {
	vs, err := s.store.repo(a).versions(ctx)
	if err != nil || len(vs) == 0 {
		return version{}, err
	}
	return vs[len(vs)-1], nil
}

// hasRead refuses a change by someone who has not read what it replaces.
func hasRead(ctx context.Context, q *sharedb.Queries, a sharedb.Artifact, v Viewer, latest version) error {
	seen, err := q.GetSeen(ctx, sharedb.GetSeenParams{ArtifactID: a.ID, Principal: v.Name})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if seen < latest.Number {
		return errf(409, "conflict",
			"@%s/%s is at version %d, by %s, which you have not read. Read it with `spacecat read @%s/%s`, carry your change over, and publish again; or pass -replace to overwrite it.",
			a.Owner, a.Slug, latest.Number, latest.Author, a.Owner, a.Slug)
	}
	return nil
}

// accept makes commit, proposed on top of latest, the page's newest version
// and returns its number. Every new version goes through here, however it
// was made: it must change something, and main must not have moved.
func (s *Server) accept(ctx context.Context, q *sharedb.Queries, a *sharedb.Artifact, v Viewer, latest version, commit string) (int64, error) {
	repo := s.store.repo(*a)
	if latest.Commit != "" {
		same, err := repo.sameTree(ctx, latest.Commit, commit)
		if err != nil {
			return 0, err
		}
		if same {
			return 0, errf(409, "unchanged", "Nothing changed: this is the same as version %d.", latest.Number)
		}
	}
	if err := repo.advance(ctx, latest.Commit, commit); err != nil {
		return 0, err
	}
	n := latest.Number + 1
	if err := q.SetSeen(ctx, sharedb.SetSeenParams{ArtifactID: a.ID, Principal: v.Name, Version: n}); err != nil {
		return 0, err
	}
	a.Status = "" // a new version ends "working on it"
	return n, q.UpdateArtifact(ctx, updateParams(*a))
}

func (s *Server) handleVersions(w http.ResponseWriter, r *http.Request) error {
	a, _, err := s.load(r, roleView)
	if err != nil {
		return err
	}
	repo := s.store.repo(a)
	vs, err := repo.versions(r.Context())
	if err != nil {
		return err
	}
	out := []versionJSON{}
	for _, v := range vs {
		files, err := repo.files(r.Context(), v.Commit)
		if err != nil {
			return err
		}
		out = append(out, versionJSON{v.Number, v.Commit, v.Author, v.Agent, v.Message, files, v.CreatedAt})
	}
	slices.Reverse(out) // newest first
	writeJSON(w, 200, out)
	return nil
}

func (s *Server) handleRestore(w http.ResponseWriter, r *http.Request) error {
	a, _, err := s.load(r, roleEdit)
	if err != nil {
		return err
	}
	var req struct {
		Version int64 `json:"version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return errf(400, "bad_request", "%v", err)
	}
	ctx := r.Context()
	old, err := s.version(ctx, a, strconv.FormatInt(req.Version, 10))
	if err != nil {
		return err
	}
	v := viewerOf(r)
	var n int64
	err = s.store.tx(ctx, func(q *sharedb.Queries, _ *sql.Tx) error {
		latest, err := s.latest(ctx, a)
		if err != nil {
			return err
		}
		commit, err := s.store.repo(a).repropose(ctx, latest.Commit, old.Commit, v, fmt.Sprintf("Restored version %d", old.Number))
		if err != nil {
			return err
		}
		n, err = s.accept(ctx, q, &a, v, latest, commit)
		return err
	})
	if err != nil {
		return err
	}
	s.notify(artifactKey(a.ID))
	writeJSON(w, 200, map[string]any{"version": n})
	return nil
}

// version returns the numbered version, or the newest for "" or "latest".
func (s *Server) version(ctx context.Context, a sharedb.Artifact, spec string) (version, error) {
	if spec == "draft" {
		draft, err := s.store.repo(a).draft(ctx)
		if err == nil && draft == "" {
			err = errf(404, "not_found", "@%s/%s has no draft.", a.Owner, a.Slug)
		}
		return version{Commit: draft}, err
	}
	vs, err := s.store.repo(a).versions(ctx)
	if err != nil {
		return version{}, err
	}
	n := int64(len(vs))
	if spec != "" && spec != "latest" {
		if n, err = strconv.ParseInt(spec, 10, 64); err != nil {
			return version{}, errf(400, "bad_request", "Bad version %q.", spec)
		}
	}
	if n < 1 || n > int64(len(vs)) {
		return version{}, errf(404, "not_found", "@%s/%s has no version %s.", a.Owner, a.Slug, spec)
	}
	return vs[n-1], nil
}

// handleFile returns one published file as it was uploaded.
func (s *Server) handleFile(w http.ResponseWriter, r *http.Request) error {
	a, _, err := s.loadVersion(r, r.URL.Query().Get("version"))
	if err != nil {
		return err
	}
	v, err := s.version(r.Context(), a, r.URL.Query().Get("version"))
	if err != nil {
		return err
	}
	data, ok, err := s.store.repo(a).file(r.Context(), v.Commit, r.PathValue("path"))
	if err != nil {
		return err
	}
	if !ok {
		return errf(404, "not_found", "Version %d has no file %q.", v.Number, r.PathValue("path"))
	}
	if err := s.store.q.SetSeen(r.Context(), sharedb.SetSeenParams{ArtifactID: a.ID, Principal: viewerOf(r).Name, Version: v.Number}); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Write(data)
	return nil
}

// --- grants ---

func (s *Server) handleSetGrant(w http.ResponseWriter, r *http.Request) error {
	a, _, err := s.load(r, roleOwner)
	if err != nil {
		return err
	}
	var g sharedb.SetGrantParams
	if err := json.NewDecoder(r.Body).Decode(&g); err != nil {
		return errf(400, "bad_request", "%v", err)
	}
	g.ArtifactID, g.Principal = a.ID, strings.TrimPrefix(strings.TrimSpace(g.Principal), "@")
	if g.Principal == "" || g.Principal == a.Owner || (g.Role != "view" && g.Role != "edit") {
		return errf(400, "bad_request", "Name a user of this host or a tailnet login other than the owner, with role view or edit.")
	}
	if err := s.store.q.SetGrant(r.Context(), g); err != nil {
		return err
	}
	if err := s.tell(r, a, "shared", nil, g.Role, g.Principal); err != nil {
		return err
	}
	s.notify(artifactKey(a.ID))
	return s.handleGet(w, r)
}

func (s *Server) handleDeleteGrant(w http.ResponseWriter, r *http.Request) error {
	a, _, err := s.load(r, roleOwner)
	if err != nil {
		return err
	}
	if err := s.store.q.DeleteGrant(r.Context(), sharedb.DeleteGrantParams{ArtifactID: a.ID, Principal: r.PathValue("principal")}); err != nil {
		return err
	}
	s.notify(artifactKey(a.ID))
	return s.handleGet(w, r)
}

// --- linking a tailnet login to a UNIX user ---

func (s *Server) handleMintLink(w http.ResponseWriter, r *http.Request) error {
	v := viewerOf(r)
	if !v.Agent {
		return errf(403, "forbidden", "Run `spacecat link` in a terminal on the host; it prints a link to open here.")
	}
	code := rand.Text()
	if err := s.store.q.CreateLinkCode(r.Context(), sharedb.CreateLinkCodeParams{
		Code: code, Username: v.Name, ExpiresAt: time.Now().UTC().Add(10 * time.Minute),
	}); err != nil {
		return err
	}
	writeJSON(w, 200, map[string]string{"url": s.BaseURL() + "/link?code=" + code})
	return nil
}

var linkPage = template.Must(template.New("link").Parse(`<!doctype html>
<html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width">
<title>Link your browser · spacecat</title><link rel="icon" href="/static/logo.png">
<link rel="stylesheet" href="/static/app.css"></head>
<body class="link-page"><main>
<h1>Link this browser to @{{.User}}?</h1>
<p>You are signed in to the tailnet as <b>{{.Login}}</b>. Linking makes this
browser <b>@{{.User}}</b> on this machine: it sees and comments on pages as @{{.User}}.</p>
<p>Link only if you ran <code>spacecat link</code> yourself, as @{{.User}}.</p>
<form method="post" action="/link"><input type="hidden" name="code" value="{{.Code}}">
<button type="submit" class="btn primary">Link to @{{.User}}</button></form>
</main></body></html>
`))

// handleLinkPage is where the link `spacecat link` prints lands: it asks
// before linking, because the link may have been followed from anywhere.
func (s *Server) handleLinkPage(w http.ResponseWriter, r *http.Request) error {
	v := viewerOf(r)
	if v.Login == "" {
		return errf(400, "bad_request", "Open this link in a browser on the tailnet.")
	}
	code := r.URL.Query().Get("code")
	name, err := s.store.q.PeekLinkCode(r.Context(), code)
	if errors.Is(err, sql.ErrNoRows) {
		return errLinkGone
	}
	if err != nil {
		return err
	}
	w.Header().Set("Content-Security-Policy", "default-src 'self'; form-action 'self'; frame-ancestors 'none'")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	return linkPage.Execute(w, map[string]string{"User": name, "Login": v.Login, "Code": code})
}

var errLinkGone = errf(404, "not_found", "This link was used already or has expired. Run `spacecat link` again.")

// handleLink is the link page's button: it ties the browser's tailnet
// login to the UNIX user that minted the code.
func (s *Server) handleLink(w http.ResponseWriter, r *http.Request) error {
	v := viewerOf(r)
	if v.Login == "" {
		return errf(400, "bad_request", "Open this link in a browser on the tailnet.")
	}
	name, err := s.store.q.TakeLinkCode(r.Context(), r.FormValue("code"))
	if errors.Is(err, sql.ErrNoRows) {
		return errLinkGone
	}
	if err != nil {
		return err
	}
	if err := s.store.q.SetLink(r.Context(), sharedb.SetLinkParams{Login: v.Login, Username: name}); err != nil {
		return err
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
	return nil
}
