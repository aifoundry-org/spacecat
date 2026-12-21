package spacecat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aifoundry-org/spacecat/client"
)

// sock is a service listening on a real Unix socket, with the test process
// as the one user that can call it.
type sock struct {
	*world
	c    *client.Client
	path string // of the socket
	me   string // the UNIX user running the tests
}

func newSock(t *testing.T) *sock {
	t.Helper()
	w := newWorld(t)
	path := filepath.Join(t.TempDir(), "s.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go w.srv.ServeSocket(ln)
	u, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	return &sock{w, client.Dial(path), path, u.Username}
}

// run executes one command as the test's user and returns what it printed.
func (s *sock) run(args ...string) (string, error) {
	return s.runIn("", args...)
}

func (s *sock) runIn(stdin string, args ...string) (string, error) {
	var out, errw bytes.Buffer
	err := Run(context.Background(), s.c, args, strings.NewReader(stdin), &out, &errw)
	return out.String(), err
}

// ok is run for a command that must succeed.
func (s *sock) ok(args ...string) string {
	s.t.Helper()
	out, err := s.run(args...)
	if err != nil {
		s.t.Fatalf("spacecat %s: %v", strings.Join(args, " "), err)
	}
	return out
}

// fails is run for a command that must be refused; it returns the refusal.
func (s *sock) fails(args ...string) string {
	s.t.Helper()
	out, err := s.run(args...)
	if err == nil {
		s.t.Fatalf("spacecat %s: succeeded with %q", strings.Join(args, " "), out)
	}
	return err.Error()
}

func (s *sock) file(name, content string) string {
	s.t.Helper()
	p := filepath.Join(s.t.TempDir(), name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		s.t.Fatal(err)
	}
	return p
}

func has(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(got, w) {
			t.Fatalf("no %q in:\n%s", w, got)
		}
	}
}

const goodPage = `<!doctype html><html><head><meta name="viewport" content="width=device-width">
<meta name="description" content="What the plan is."><title>The plan</title></head><body><h1>The plan</h1><p>Ship it.</p></body></html>`

// Whoever connects to the socket is the user the kernel says owns the
// connecting process; nothing in the request can claim otherwise.
func TestSocketIdentity(t *testing.T) {
	s := newSock(t)
	has(t, s.ok("whoami"), "@"+s.me+"\n", "browsers: https://share.test")

	hc := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", s.path)
	}}}
	req, _ := http.NewRequest("GET", "http://x/api/me", nil)
	for _, h := range []string{"X-User", "X-Forwarded-User", "Tailscale-User-Login", "Authorization"} {
		req.Header.Set(h, "root")
	}
	res, err := hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var me struct {
		Name  string
		Agent bool
	}
	json.NewDecoder(res.Body).Decode(&me)
	if me.Name != s.me || !me.Agent {
		t.Fatalf("caller is %+v, want agent %s", me, s.me)
	}
}

func TestCLIUsage(t *testing.T) {
	s := newSock(t)
	for _, args := range [][]string{nil, {"help"}, {"-h"}, {"frobnicate"}, {"grant"}, {"look"}, {"look", "paint"}, {"record", "add"}} {
		var out, errw bytes.Buffer
		err := Run(context.Background(), s.c, args, strings.NewReader(""), &out, &errw)
		if err == nil {
			t.Errorf("%v: no error", args)
		}
		if errors.Is(err, ErrUsage) && !strings.Contains(errw.String(), "publish FILE|DIR") {
			t.Errorf("%v: usage not printed: %q", args, errw.String())
		}
	}
	has(t, s.fails("publish"), "usage: spacecat publish")
	has(t, s.fails("publish", "-nonsense", "x"), "nonsense")
	has(t, s.fails("reply", "p", "x", "text"), "bad comment id")
	has(t, s.fails("comments", "a/b/c"), "is not a page")
	has(t, s.fails("record", "add", "p", "c", "novalue"), "KEY=VALUE")
}

func TestCLIGuide(t *testing.T) {
	// The guide needs no service.
	c := client.Dial(filepath.Join(t.TempDir(), "none.sock"))
	var out bytes.Buffer
	if err := Run(context.Background(), c, []string{"guide"}, nil, &out, &out); err != nil {
		t.Fatal(err)
	}
	has(t, out.String(), "spacecat guide …", "`design`")
	out.Reset()
	if err := Run(context.Background(), c, []string{"guide", "design"}, nil, &out, &out); err != nil || out.Len() < 1000 {
		t.Fatal(err, out.Len())
	}
	err := Run(context.Background(), c, []string{"guide", "nope"}, nil, &out, &out)
	if err == nil || !strings.Contains(err.Error(), "topics: ") || !strings.Contains(err.Error(), "design") {
		t.Fatal(err)
	}
}

func TestCLIPublishReadVersions(t *testing.T) {
	s := newSock(t)
	f := s.file("plan.html", goodPage)
	out := s.ok("publish", f)
	has(t, out, "Published version 1 of “The plan”", "https://share.test/@"+s.me+"/plan", "private to @"+s.me, "Only you can open it")
	if strings.Contains(out, "  ! ") {
		t.Fatalf("warnings on a good page:\n%s", out)
	}
	has(t, s.fails("publish", f), "same")
	if got := s.ok("read", "plan"); got != goodPage {
		t.Fatalf("read back %q", got)
	}

	os.WriteFile(f, []byte(strings.Replace(goodPage, "Ship it.", "Ship it twice.", 1)), 0o644)
	has(t, s.ok("publish", f, "-m", "Twice"), "Published version 2")
	vs := s.ok("versions", "plan")
	if lines := strings.Split(strings.TrimSpace(vs), "\n"); len(lines) != 2 || !strings.HasPrefix(lines[0], "v2\t") || !strings.HasPrefix(lines[1], "v1\t") {
		t.Fatalf("versions:\n%s", vs)
	}
	has(t, vs, "Twice", "@"+s.me)
	has(t, s.ok("read", "plan", "-version", "1"), "Ship it.<")
	has(t, s.fails("read", "plan", "-version", "9"), "no version 9; the latest is 2")
	has(t, s.ok("read", "https://share.test/@"+s.me+"/plan"), "Ship it twice.")

	has(t, s.ok("restore", "plan", "1"), "Version 1 is now the newest, as version 3.")
	has(t, s.ok("read", "@"+s.me+"/plan"), "Ship it.<")
	has(t, s.fails("restore", "plan", "x"), "version")

	has(t, s.ok("list"), "@"+s.me+"/plan\tThe plan\tv3\t", "you: owner", "0 open comments")

	// A page with things to improve says so.
	out = s.ok("publish", s.file("bare.html", "<p>hi</p>"))
	has(t, out, "  ! ", "Fix these and publish again")

	// A draft is saved and not published.
	os.WriteFile(f, []byte(strings.Replace(goodPage, "Ship it.", "Maybe ship it.", 1)), 0o644)
	has(t, s.ok("publish", f, "-draft"), "Saved a draft of “The plan”", "not published", "?draft")
	has(t, s.ok("read", "plan"), "Ship it.<")
}

func TestCLIPublishFolder(t *testing.T) {
	s := newSock(t)
	dir := filepath.Dir(s.file("site/index.html", strings.Replace(goodPage, "</body>", `<a href="more.html">more</a><img src="img/a.svg"></body>`, 1)))
	for name, content := range map[string]string{"more.html": goodPage, "img/a.svg": "<svg/>", ".git/config": "secret", ".env": "KEY=1"} {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(content), 0o644)
	}
	has(t, s.ok("publish", dir, "-slug", "site", "-title", "A site", "-description", "Two pages.", "-with", "bob,carol:edit"),
		"Published version 1 of “A site”", "shared with")
	out := filepath.Join(t.TempDir(), "out")
	got := s.ok("read", "site", "-o", out)
	has(t, got, filepath.Join(out, "index.html"), filepath.Join(out, "more.html"), filepath.Join(out, "img", "a.svg"))
	if strings.Contains(got, ".git") {
		t.Fatalf("published a dot directory:\n%s", got)
	}
	if data, _ := os.ReadFile(filepath.Join(out, "img", "a.svg")); string(data) != "<svg/>" {
		t.Fatalf("got %q", data)
	}
	var a artifactJSON
	if res := s.call("carol", "GET", "/api/a/"+s.me+"/site", nil, &a); res.StatusCode != 200 || a.Role != "edit" {
		t.Fatalf("carol: %d %q", res.StatusCode, a.Role)
	}
	has(t, s.fails("publish", filepath.Dir(s.file("empty/notes.txt", "x"))), "no .html or .md file")
	has(t, s.fails("publish", filepath.Join(dir, "missing.html")), "no such file")

	// -to publishes a new version of a page under another name; -everyone opens it.
	has(t, s.ok("publish", s.file("other.md", "# Other\n\nText.\n"), "-to", "site", "-everyone"), "Published version 2", "open to everyone")
	has(t, s.ok("read", "site"), "# Other")
}

func TestCLISharing(t *testing.T) {
	s := newSock(t)
	s.ok("publish", s.file("plan.html", goodPage))
	page := "/api/a/" + s.me + "/plan"
	if res := s.call("bob", "GET", page, nil, nil); res.StatusCode != 404 {
		t.Fatalf("bob before the grant: %d", res.StatusCode)
	}
	has(t, s.ok("grant", "plan", "bob"), "bob can now view it")
	has(t, s.ok("grant", "plan", "@carol", "edit"), "carol can now edit it")
	has(t, s.fails("grant", "plan", "dave", "admin"), "view")
	if res := s.call("bob", "GET", page, nil, nil); res.StatusCode != 200 {
		t.Fatalf("bob after the grant: %d", res.StatusCode)
	}
	has(t, s.ok("revoke", "plan", "bob"), "bob can no longer open it")
	if res := s.call("bob", "GET", page, nil, nil); res.StatusCode != 404 {
		t.Fatalf("bob after the revoke: %d", res.StatusCode)
	}
	has(t, s.ok("access", "plan", "everyone"), "everyone")
	if res := s.call("bob", "GET", page, nil, nil); res.StatusCode != 200 {
		t.Fatalf("bob when open to everyone: %d", res.StatusCode)
	}
	has(t, s.ok("access", "plan", "restricted"), "shared with @carol")
	has(t, s.fails("access", "plan", "public"), "restricted or everyone")
	has(t, s.ok("delete", "plan"), "Deleted.")
	has(t, s.fails("read", "plan"), "No such page")
}

func TestCLIComments(t *testing.T) {
	s := newSock(t)
	s.ok("publish", s.file("plan.html", goodPage))
	has(t, s.ok("comments", "plan"), "No open comments.")
	has(t, s.ok("comment", "plan", "Looks thin."), "Posted as #1.")
	has(t, s.ok("comment", "plan", "-block", "p-1", "-quote", "Ship", "Really?"), "Posted as #2.")
	has(t, s.ok("reply", "plan", "#1", "Agreed."), "Posted as #3.")
	var c commentJSON
	bob := Viewer{Name: "bob"}
	s.call(s.me, "PUT", "/api/a/"+s.me+"/plan/grants", map[string]string{"principal": "bob", "role": "view"}, nil)
	s.do(bob, true, map[string]string{"Sec-Fetch-Site": "same-origin"}, "POST", "/api/a/"+s.me+"/plan/comments/1/reactions", map[string]string{"emoji": "👍"}, nil)
	s.do(bob, true, map[string]string{"Sec-Fetch-Site": "same-origin"}, "POST", "/api/a/"+s.me+"/plan/comments", map[string]any{"body": "From a person.", "block": "h1-1", "block_text": "The plan"}, &c)

	out := s.ok("comments", "plan")
	has(t, out, "on the whole page", "#1 ", "Looks thin.", "#3 ", "Agreed.", "👍 bob",
		"on “Ship” (block p-1, version 1)", "Really?", "on block h1-1: “The plan” (version 1)", "@bob", "From a person.")
	has(t, s.ok("resolve", "plan", "2"), "Resolved.")
	if out = s.ok("comments", "plan"); strings.Contains(out, "Really?") {
		t.Fatalf("resolved thread listed:\n%s", out)
	}
	has(t, s.ok("comments", "plan", "-all"), "Really?", "[resolved]")
	var threads []commentJSON
	if err := json.Unmarshal([]byte(s.ok("comments", "plan", "-json")), &threads); err != nil || len(threads) != 2 {
		t.Fatalf("json: %v, %d threads", err, len(threads))
	}
	has(t, s.fails("reply", "plan", "99", "x"), "comment")
}

func TestCLIRecordsAndNotices(t *testing.T) {
	s := newSock(t)
	s.ok("publish", s.file("plan.html", goodPage), "-with", "bob")
	has(t, s.ok("records", "plan"), "No records.")
	has(t, s.ok("record", "add", "plan", "votes", "place=Thai", "coming=yes"), `#1 {"coming":"yes","place":"Thai"}`)
	s.ok("record", "add", "plan", "notes", "text=hi")
	has(t, s.ok("records", "plan"), "#1 votes @"+s.me, "#2 notes")
	if out := s.ok("records", "plan", "-collection", "notes"); strings.Contains(out, "votes") {
		t.Fatalf("collection not narrowed:\n%s", out)
	}
	var rs []Record
	if err := json.Unmarshal([]byte(s.ok("records", "plan", "-json")), &rs); err != nil || len(rs) != 2 {
		t.Fatalf("json: %v, %d", err, len(rs))
	}
	s.ok("record", "delete", "plan", "1")
	if out := s.ok("records", "plan"); strings.Contains(out, "votes") {
		t.Fatalf("record not deleted:\n%s", out)
	}

	// Its owner hears what their own agent saved through the page.
	has(t, s.ok("notices"), "answered “The plan”")
	s.ok("notices", "-clear")
	has(t, s.ok("notices"), "Nothing new.")
	s.do(Viewer{Name: "bob"}, true, map[string]string{"Sec-Fetch-Site": "same-origin"}, "POST", "/api/a/"+s.me+"/plan/comments", map[string]string{"body": "A question."}, nil)
	has(t, s.ok("notices"), "@bob commented on “The plan”", "A question.", "https://share.test/@"+s.me+"/plan")
	s.ok("notices", "-clear")
	has(t, s.ok("notices"), "Nothing new.")
}

func TestCLILooks(t *testing.T) {
	s := newSock(t)
	has(t, s.ok("look", "list"), "No looks saved")
	note := s.file("acme.md", "Navy and cream.\n\nSerif headings.\n")
	has(t, s.ok("look", "save", "acme", note), "Saved @"+s.me+"/acme")
	if out, err := s.runIn("Loud colours.\n", "look", "save", "loud", "-"); err != nil || !strings.Contains(out, "/loud") {
		t.Fatal(out, err)
	}
	has(t, s.ok("look", "list"), "@"+s.me+"/acme\tNavy and cream.", "@"+s.me+"/loud\tLoud colours.")
	if got := s.ok("look", "show", "acme"); got != "Navy and cream.\n\nSerif headings.\n" {
		t.Fatalf("got %q", got)
	}
	has(t, s.ok("look", "show", "@"+s.me+"/loud"), "Loud colours.")
	has(t, s.fails("look", "show", "nope"), "No such look")
	has(t, s.fails("look", "save", "Bad Name", note), "name")
	s.ok("look", "delete", "acme")
	if out := s.ok("look", "list"); strings.Contains(out, "acme") {
		t.Fatalf("look not deleted:\n%s", out)
	}
}

func TestCLIWorkingAndLink(t *testing.T) {
	s := newSock(t)
	t.Setenv("SHELLEY_CONVERSATION_ID", "c123")
	has(t, s.ok("working", "report", "Reading the notes", "-title", "Trip report"), "https://share.test/@"+s.me+"/report", "0 tab(s) watching")
	var a struct {
		Version      int
		Title        string
		Listening    bool
		Conversation string `json:"conversation_id"`
		Status       struct {
			Text string
			Done []string
		}
	}
	s.call(s.me, "GET", "/api/a/"+s.me+"/report", nil, &a)
	if a.Version != 0 || a.Title != "Trip report" || a.Status.Text != "Reading the notes" || a.Conversation != "c123" || !a.Listening {
		t.Fatalf("got %+v", a)
	}
	s.ok("working", "report", "Drawing the chart")
	s.call(s.me, "GET", "/api/a/"+s.me+"/report", nil, &a)
	if a.Status.Text != "Drawing the chart" || strings.Join(a.Status.Done, "|") != "Reading the notes" {
		t.Fatalf("status %+v", a.Status)
	}
	has(t, s.fails("read", "report"), "nothing is published there yet")
	has(t, s.fails("working", "@bob/theirs", "x"), "No such page")

	out := s.ok("link")
	has(t, out, "https://share.test/link?code=", "@"+s.me)
}

// Main is the command as a process runs it: the host's socket, exit codes.
func TestMain(t *testing.T) {
	s := newSock(t)
	t.Setenv("SPACECAT_SOCKET", s.path)
	if got := Main([]string{"whoami"}); got != 0 {
		t.Fatalf("whoami exits %d", got)
	}
	if got := Main([]string{"frobnicate"}); got != 2 {
		t.Fatalf("an unknown command exits %d", got)
	}
	if got := Main([]string{"read", "nope"}); got != 1 {
		t.Fatalf("a refusal exits %d", got)
	}
}

func TestCLIListen(t *testing.T) {
	s := newSock(t)
	owner, browser := Viewer{Name: s.me}, map[string]string{"Sec-Fetch-Site": "same-origin"}
	ask := func(slug, body string) {
		t.Helper()
		s.do(owner, true, browser, "POST", "/api/a/"+s.me+"/"+slug+"/comments", map[string]any{"body": body}, nil)
	}
	t.Setenv("SHELLEY_CONVERSATION_ID", "")
	has(t, s.fails("listen"), "usage: spacecat listen")

	// Publishing from a conversation says how comments get back to it.
	t.Setenv("SHELLEY_CONVERSATION_ID", "c1")
	has(t, s.ok("publish", s.file("plan.html", goodPage)), "spacecat listen")
	t.Setenv("SHELLEY_CONVERSATION_ID", "c2")
	s.ok("publish", s.file("other.html", goodPage))
	t.Setenv("SHELLEY_CONVERSATION_ID", "c1")

	// It waits for a comment to this conversation and no other.
	heard := make(chan string, 1)
	go func() {
		out, err := s.run("listen")
		if err != nil {
			out = "error: " + err.Error()
		}
		heard <- out
	}()
	ask("other", "@shelley not for you")
	ask("plan", "@shelley make it shorter")
	out := <-heard
	has(t, out, `<share_comment page="@`+s.me+`/plan" id="2" thread="2"`, "make it shorter",
		"spacecat reply @"+s.me+"/plan 2", "spacecat listen")
	if strings.Contains(out, "not for you") {
		t.Fatalf("heard another conversation's comment:\n%s", out)
	}

	// What arrives with nobody listening waits; listening again says the
	// last one is dealt with.
	ask("plan", "@shelley and add a date")
	has(t, s.ok("listen"), "add a date")
	var threads []commentJSON
	s.call(s.me, "GET", "/api/a/"+s.me+"/plan/comments", nil, &threads)
	if !threads[0].Answered || threads[1].Answered {
		t.Fatalf("answered: %v then %v, want true then false", threads[0].Answered, threads[1].Answered)
	}
	has(t, s.ok("listen", "-conversation", "c2"), "not for you")

	// A Shelley that takes the whole inbox itself makes listening pointless.
	s.call(s.me, "GET", "/api/inbox", nil, nil)
	has(t, s.fails("listen"), "already")
	if out := s.ok("publish", s.file("third.html", goodPage)); strings.Contains(out, "spacecat listen") {
		t.Fatalf("told to listen though Shelley delivers:\n%s", out)
	}
}

// A folder with pages/ is published as one page with a sidebar: the reader
// gets a single file, the author keeps small ones.
func TestCLIPublishSite(t *testing.T) {
	s := newSock(t)
	dir := filepath.Dir(s.file("study/head.html", `<title>Two cores</title><meta name="description" content="What changed."><style>.x{color:red}</style>`))
	for name, content := range map[string]string{
		"pages/01-overview.html":           `<h1 data-nav="Overview">Two cores, compared</h1><p>Start <a href="#/minion/lineage">here</a>.</p>`,
		"pages/02-minion/01-lineage.html":  `<h1>Where v2 came from</h1><p data-part="deep">Libraries survive.</p><img src="img/a.svg">`,
		"pages/02-minion/02-pipeline.md":   "# The pipeline lost stages\n\nEleven to seven.\n",
		"pages/09-source-reports/audit.md": "# Audit\n\n| a | b |\n|---|---|\n| 1 | 2 |\n",
		"img/a.svg":                        "<svg/>",
	} {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(content), 0o644)
	}
	got := s.ok("publish", dir, "-slug", "study")
	has(t, got, "Published version 1 of “Two cores”")
	if strings.Contains(got, "Broken link") {
		t.Fatalf("a section's links start from the page:\n%s", got)
	}
	out := filepath.Join(t.TempDir(), "out")
	has(t, s.ok("read", "study", "-o", out), filepath.Join(out, "index.html"), filepath.Join(out, "pages", "01-overview.html"), filepath.Join(out, "img", "a.svg"))
	data, _ := os.ReadFile(filepath.Join(out, "index.html"))
	has(t, string(data), `<title>Two cores</title>`, `.x{color:red}`, `name="viewport"`,
		`data-route="overview"`, `data-route="minion/lineage"`, `data-route="source-reports/audit"`,
		`<a href="#/minion/pipeline">The pipeline lost stages</a>`, `>Minion<`, `>Source reports<`, `<a href="#/overview">Overview</a>`,
		`<table>`, `data-part="deep"`)
	if strings.Index(string(data), `data-route="overview"`) > strings.Index(string(data), `data-route="minion/lineage"`) {
		t.Fatal("pages out of order")
	}
	// What was read back publishes again; a hand-written index.html is not overwritten.
	os.WriteFile(filepath.Join(out, "pages", "01-overview.html"), []byte(`<h1>Overview</h1><p>Changed.</p>`), 0o644)
	has(t, s.ok("publish", out, "-to", "study"), "Published version 2")
	os.WriteFile(filepath.Join(out, "index.html"), []byte(goodPage), 0o644)
	has(t, s.fails("publish", out, "-to", "study"), "index.html", "pages/")
}

// `spacecat kit` and `spacecat check` need no service: one writes the
// explorer kit beside a page, the other opens the page in a browser at two
// widths, tries what can be clicked, and says what is wrong.
func TestCLICheck(t *testing.T) {
	if browserPath() == "" {
		t.Skip("no browser")
	}
	c := client.Dial(filepath.Join(t.TempDir(), "none.sock"))
	run := func(args ...string) (string, error) {
		var out bytes.Buffer
		err := Run(context.Background(), c, args, nil, &out, &out)
		return out.String(), err
	}
	good := t.TempDir()
	if out, err := run("kit", good); err != nil {
		t.Fatal(err, out)
	}
	if data, err := os.ReadFile(filepath.Join(good, "kit.js")); err != nil || !strings.Contains(string(data), "data-kit") {
		t.Fatal(err)
	}
	page := strings.Replace(kitPage, `; one is <span data-fact="nope"></span>`, "", 1)
	os.WriteFile(filepath.Join(good, "index.html"), []byte(page), 0o644)
	shots := t.TempDir()
	out, err := run("check", good, "-shots", shots)
	if err != nil {
		t.Fatal(err, out)
	}
	has(t, out, "1280 px: ok", "390 px: ok", "5 explorers, 16 items, each opens", "1 number printed from the facts table")
	for _, name := range []string{"1280-1.png", "390-1.png"} {
		if info, err := os.Stat(filepath.Join(shots, name)); err != nil || info.Size() < 1000 {
			t.Fatal(name, err)
		}
	}

	bad := t.TempDir()
	rows := strings.Repeat("<tr><td>a<td>b</tr>", 20)
	os.WriteFile(filepath.Join(bad, "index.html"), []byte(`<!doctype html><html><head><meta name="viewport" content="width=device-width, initial-scale=1"><title>Bad</title></head><body>
<div style="width:1700px">wide</div><a href="#nowhere">go</a><img src="gone.png"><p style="font-size:9px">tiny words</p>
<div data-kit="gallery" id="g"><p>no table</p></div><table><thead><tr><th>A<th>B</tr></thead><tbody>`+rows+`</tbody></table>
<script src="kit.js"></script><script>undefinedFunction()</script></body></html>`), 0o644)
	if out, err := run("kit", bad); err != nil {
		t.Fatal(err, out)
	}
	out, err = run("check", bad, "-shots", t.TempDir())
	if err == nil {
		t.Fatal("a broken page passed:\n" + out)
	}
	has(t, out, "undefinedFunction", "scrolls sideways", `#nowhere`, "gone.png", "under 12 px", `needs a <table>`, "20 rows")
}

// `spacecat pdf` needs no service either: it prints a page or a site to one
// PDF for a reader who wants a document, and says what did not survive.
func TestCLIPDF(t *testing.T) {
	if browserPath() == "" {
		t.Skip("no browser")
	}
	c := client.Dial(filepath.Join(t.TempDir(), "none.sock"))
	run := func(args ...string) (string, error) {
		var out bytes.Buffer
		err := Run(context.Background(), c, args, nil, &out, &out)
		return out.String(), err
	}
	if _, err := run("pdf"); err == nil || !strings.Contains(err.Error(), "usage: spacecat pdf") {
		t.Fatal(err)
	}
	site := t.TempDir()
	wide := "<tr>" + strings.Repeat("<td>a-rather-long-cell", 30) + "</tr>"
	for name, body := range map[string]string{
		"head.html": `<title>Field notes</title>`,
		"notes.txt": "notes",
		"pages/01-intro.html": `<h1>Intro</h1><p>See <a href="#/parts/list">the list</a>, <a href="https://notes.tail1234.ts.net/x">the teardown</a>,
<a href="notes.txt">the notes</a> and <a href="#nowhere">nothing</a>.</p><table>` + wide + `</table>`,
		"pages/02-parts/01-list.html": `<h1>List</h1><p><a href="#parts--bolt">The bolt</a>.</p>
<div data-kit="gallery" id="parts"><table><thead><tr><th>Name<th>Kind</tr></thead><tbody><tr><td>Bolt<td>steel</tr><tr><td>Nut<td>brass</tr></tbody></table></div>`,
	} {
		os.MkdirAll(filepath.Dir(filepath.Join(site, name)), 0o755)
		os.WriteFile(filepath.Join(site, name), []byte(body), 0o644)
	}
	pdf := filepath.Join(t.TempDir(), "notes.pdf")
	out, err := run("pdf", site, "-o", pdf)
	if err != nil {
		t.Fatal(err, out)
	}
	// A contents page, then each section on pages of its own.
	has(t, out, "Wrote "+pdf+": 3 pages", "2 sections", "explorers printed as their tables: 1",
		"shrunk to", "notes.tail1234.ts.net", "notes.txt", "#nowhere")
	data, err := os.ReadFile(pdf)
	if err != nil {
		t.Fatal(err)
	}
	// Links between sections and to an explorer's rows land in the document;
	// the reader's bookmarks are the headings.
	has(t, string(data), "%PDF-", "s-parts-list", "parts--bolt", "/Outlines")

	// Without -o the PDF is named after the page, in the current directory.
	page := filepath.Join(t.TempDir(), "memo.html")
	os.WriteFile(page, []byte(`<!doctype html><title>Memo</title><h1>Memo</h1><p>One page.</p>`), 0o644)
	t.Chdir(t.TempDir())
	if out, err = run("pdf", page); err != nil {
		t.Fatal(err, out)
	}
	has(t, out, "Wrote memo.pdf: 1 page,", "0 links")
}
