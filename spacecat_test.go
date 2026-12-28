package spacecat

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/aifoundry-org/spacecat/client"
)

// world is a service with one door per named user.
type world struct {
	t   *testing.T
	srv *Server
}

func newWorld(t *testing.T) *world {
	store, err := OpenStore(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return &world{t, NewServer(store, func() string { return "https://share.test" })}
}

// call makes a request as an agent of the named user and decodes the answer.
func (w *world) call(user, method, path string, in, out any) *http.Response {
	w.t.Helper()
	return w.do(Viewer{Name: user, Agent: true}, false, nil, method, path, in, out)
}

func (w *world) do(v Viewer, browser bool, hdr map[string]string, method, path string, in, out any) *http.Response {
	w.t.Helper()
	var body strings.Builder
	if in != nil {
		json.NewEncoder(&body).Encode(in)
	}
	req := httptest.NewRequest(method, path, strings.NewReader(body.String()))
	for k, val := range hdr {
		req.Header.Set(k, val)
	}
	rec := httptest.NewRecorder()
	w.srv.Handler(browser, func(*http.Request) (Viewer, error) { return v, nil }).ServeHTTP(rec, req)
	res := rec.Result()
	if out != nil {
		if err := json.NewDecoder(res.Body).Decode(out); err != nil {
			w.t.Fatalf("%s %s: %v", method, path, err)
		}
	}
	return res
}

func (w *world) publish(user string, req publishRequest) (artifactJSON, *http.Response) {
	w.t.Helper()
	var raw json.RawMessage
	res := w.call(user, "POST", "/api/artifacts", req, &raw)
	var a artifactJSON
	json.Unmarshal(raw, &a)
	return a, res
}

func onePage(content string) map[string][]byte {
	return map[string][]byte{"index.html": []byte(content)}
}

func TestAccess(t *testing.T) {
	w := newWorld(t)
	a, res := w.publish("ann", publishRequest{Title: "Plan B", Files: onePage("<p>one</p>")})
	if res.StatusCode != 200 || a.Slug != "plan-b" || a.Version != 1 || a.URL != "https://share.test/@ann/plan-b" {
		t.Fatalf("publish: %d %+v", res.StatusCode, a)
	}
	// Private: to anyone else it does not exist.
	if res := w.call("bob", "GET", "/api/a/ann/plan-b", nil, nil); res.StatusCode != 404 {
		t.Fatalf("stranger got %d", res.StatusCode)
	}
	if res := w.call("bob", "GET", "/c/@ann/plan-b/1/", nil, nil); res.StatusCode != 404 {
		t.Fatalf("stranger got content: %d", res.StatusCode)
	}
	// A viewer reads and comments, and cannot publish, share or delete.
	w.call("ann", "PUT", "/api/a/ann/plan-b/grants", map[string]string{"principal": "@bob", "role": "view"}, nil)
	var got artifactJSON
	if w.call("bob", "GET", "/api/a/ann/plan-b", nil, &got); got.Role != "view" || got.Grants != nil {
		t.Fatalf("viewer sees %+v", got)
	}
	for _, c := range []struct{ method, path string }{
		{"PUT", "/api/a/ann/plan-b/grants"}, {"DELETE", "/api/a/ann/plan-b"}, {"PATCH", "/api/a/ann/plan-b"},
	} {
		if res := w.call("bob", c.method, c.path, map[string]string{"principal": "eve", "role": "edit", "title": "x"}, nil); res.StatusCode != 403 {
			t.Errorf("viewer %s %s: %d", c.method, c.path, res.StatusCode)
		}
	}
	if _, res := w.publish("bob", publishRequest{Owner: "ann", Slug: "plan-b", Files: onePage("<p>mine</p>")}); res.StatusCode != 403 {
		t.Fatalf("viewer published: %d", res.StatusCode)
	}
	if res := w.call("bob", "POST", "/api/a/ann/plan-b/comments", map[string]string{"body": "hm"}, nil); res.StatusCode != 200 {
		t.Fatalf("viewer comment: %d", res.StatusCode)
	}
	// "everyone" lets a stranger view.
	w.call("ann", "PATCH", "/api/a/ann/plan-b", map[string]string{"access": "everyone"}, nil)
	if w.call("eve", "GET", "/api/a/ann/plan-b", nil, &got); got.Role != "view" {
		t.Fatalf("everyone: %+v", got)
	}
	var list []artifactJSON
	if w.call("eve", "GET", "/api/artifacts", nil, &list); len(list) != 1 {
		t.Fatalf("eve lists %d", len(list))
	}
}

func TestVersionsAndConflict(t *testing.T) {
	w := newWorld(t)
	w.publish("ann", publishRequest{Slug: "doc", Files: onePage("<p>one</p>")})
	w.call("ann", "PUT", "/api/a/ann/doc/grants", map[string]string{"principal": "bob", "role": "edit"}, nil)

	// An editor who has not read the page cannot overwrite it.
	_, res := w.publish("bob", publishRequest{Owner: "ann", Slug: "doc", Files: onePage("<p>bob</p>")})
	if res.StatusCode != 409 {
		t.Fatalf("unread publish: %d", res.StatusCode)
	}
	w.call("bob", "GET", "/api/a/ann/doc/files/index.html", nil, nil)
	a, res := w.publish("bob", publishRequest{Owner: "ann", Slug: "doc", Files: onePage("<p>bob</p>")})
	if res.StatusCode != 200 || a.Version != 2 {
		t.Fatalf("read then publish: %d %+v", res.StatusCode, a)
	}
	// Now the owner is the one behind.
	if _, res := w.publish("ann", publishRequest{Slug: "doc", Files: onePage("<p>ann again</p>")}); res.StatusCode != 409 {
		t.Fatalf("owner over unread: %d", res.StatusCode)
	}
	if a, _ := w.publish("ann", publishRequest{Slug: "doc", Files: onePage("<p>ann again</p>"), Replace: true}); a.Version != 3 {
		t.Fatalf("replace: %+v", a)
	}
	if _, res := w.publish("ann", publishRequest{Slug: "doc", Files: onePage("<p>ann again</p>")}); res.StatusCode != 409 {
		t.Fatalf("unchanged publish: %d", res.StatusCode)
	}
	var out struct{ Version int64 }
	if w.call("ann", "POST", "/api/a/ann/doc/restore", map[string]int64{"version": 1}, &out); out.Version != 4 {
		t.Fatalf("restore: %+v", out)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/a/ann/doc/files/index.html", nil)
	w.srv.Handler(false, func(*http.Request) (Viewer, error) { return Viewer{Name: "ann"}, nil }).ServeHTTP(rec, req)
	if rec.Body.String() != "<p>one</p>" {
		t.Fatalf("restored content: %q", rec.Body)
	}
}

func TestContentIsSandboxed(t *testing.T) {
	w := newWorld(t)
	w.publish("ann", publishRequest{Slug: "doc", Files: map[string][]byte{
		"index.html": []byte("<body><p>hi</p></body>"), "notes.md": []byte("# Notes\n\n<details><summary>more</summary>\n\n*inside*\n\n</details>\n"), "evil.svg": []byte("<svg/>"),
	}})
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		w.srv.Handler(true, func(*http.Request) (Viewer, error) { return Viewer{Name: "ann"}, nil }).
			ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		return rec
	}
	for _, p := range []string{"", "notes.md", "evil.svg"} {
		rec := get("/c/@ann/doc/1/" + p)
		if csp := rec.Header().Get("Content-Security-Policy"); rec.Code != 200 || !strings.HasPrefix(csp, "sandbox ") || strings.Contains(csp, "allow-same-origin") {
			t.Errorf("%q: %d, CSP %q", p, rec.Code, csp)
		}
	}
	// The page asks for nothing it needs to work: a frame with no origin
	// sends no cookies in some browsers, and a sign-in proxy in front of the
	// service then refuses what the page loads.
	pageJS, _ := webFS.ReadFile("web/page.js")
	anchorJS, _ := webFS.ReadFile("web/anchor.js")
	if body := get("/c/@ann/doc/1/").Body.String(); body != "<script>"+string(pageJS)+"</script><body><p>hi</p><script>"+string(anchorJS)+"</script></body>" {
		t.Errorf("html: %s", body)
	}
	if body := get("/c/@ann/doc/1/notes.md").Body.String(); !strings.Contains(body, "<h1") || !strings.Contains(body, "<details><summary>more</summary>") || !strings.Contains(body, "<em>inside</em>") {
		t.Errorf("markdown: %s", body)
	}

	// A browser's API calls must come from the service's own pages; a shared
	// page's requests are cross-site.
	v := Viewer{Name: "ann"}
	for site, want := range map[string]int{"cross-site": 403, "": 403, "same-origin": 204} {
		res := w.do(v, true, map[string]string{"Sec-Fetch-Site": site}, "DELETE", "/api/a/ann/doc/grants/x", nil, nil)
		if site == "same-origin" {
			want = 200
		}
		if res.StatusCode != want {
			t.Errorf("Sec-Fetch-Site %q: %d", site, res.StatusCode)
		}
	}
}

func TestCommentsAndMentions(t *testing.T) {
	w := newWorld(t)
	w.publish("ann", publishRequest{Slug: "doc", ConversationID: "c1", Files: onePage("<p>one</p>")})
	w.call("ann", "PUT", "/api/a/ann/doc/grants", map[string]string{"principal": "bob", "role": "view"}, nil)
	w.call("ann", "PUT", "/api/a/ann/doc/grants", map[string]string{"principal": "cat", "role": "edit"}, nil)
	human := func(name string) Viewer { return Viewer{Name: name} }
	same := map[string]string{"Sec-Fetch-Site": "same-origin"}

	var c1, c2, c3, r1 commentJSON
	w.do(human("bob"), true, same, "POST", "/api/a/ann/doc/comments", map[string]any{"block": "p-1", "quote": "one", "body": "@shelley make it two"}, &c1)
	w.do(human("cat"), true, same, "POST", "/api/a/ann/doc/comments", map[string]any{"body": "@shelley add a title"}, &c2)
	w.call("ann", "POST", "/api/a/ann/doc/comments", map[string]any{"body": "note to self @shelley"}, &c3)
	w.do(human("ann"), true, same, "POST", "/api/a/ann/doc/comments", map[string]any{"parent_id": c1.ID, "body": "@shelley do it"}, &r1)

	// A viewer's request waits for the owner; an editor's and the owner's go
	// through; the owner's own agent is never told what it wrote itself.
	if c1.Asked || !c2.Asked || c3.Asked || !r1.Asked {
		t.Fatalf("asked: %v %v %v %v", c1.Asked, c2.Asked, c3.Asked, r1.Asked)
	}
	var inbox []client.Mention
	w.call("ann", "GET", "/api/inbox", nil, &inbox)
	if len(inbox) != 2 || inbox[0].ID != c2.ID || inbox[1].ThreadID != c1.ID || inbox[1].Quote != "one" || inbox[1].ConversationID != "c1" {
		t.Fatalf("inbox: %+v", inbox)
	}
	if res := w.call("bob", "POST", "/api/a/ann/doc/comments/1/ask", nil, nil); res.StatusCode != 403 {
		t.Fatalf("viewer asked: %d", res.StatusCode)
	}
	w.call("ann", "POST", "/api/a/ann/doc/comments/1/ask", nil, nil)
	for _, m := range inbox {
		w.call("ann", "POST", "/api/inbox/ack", map[string]int64{"id": m.ID}, nil)
	}
	if w.call("ann", "GET", "/api/inbox", nil, &inbox); len(inbox) != 1 || inbox[0].ID != c1.ID {
		t.Fatalf("after the owner passed it on: %+v", inbox)
	}
	// Nobody else can drain or read the owner's inbox.
	w.call("bob", "POST", "/api/inbox/ack", map[string]int64{"id": c1.ID}, nil)
	var bobs []client.Mention
	if w.call("bob", "GET", "/api/inbox", nil, &bobs); len(bobs) != 0 {
		t.Fatalf("bob's inbox: %+v", bobs)
	}
	if w.call("ann", "GET", "/api/inbox", nil, &inbox); len(inbox) != 1 {
		t.Fatalf("bob drained ann's inbox")
	}

	// Threads, reactions, resolving, deleting.
	w.call("bob", "POST", "/api/a/ann/doc/comments/2/reactions", map[string]string{"emoji": "👍"}, nil)
	w.call("cat", "PATCH", "/api/a/ann/doc/comments/4", map[string]bool{"resolved": true}, nil) // via the reply
	var threads []commentJSON
	w.call("bob", "GET", "/api/a/ann/doc/comments", nil, &threads)
	if len(threads) != 3 || !threads[0].Resolved || len(threads[0].Replies) != 1 || len(threads[1].Reactions) != 1 || threads[1].Reactions[0].By[0] != "bob" {
		t.Fatalf("threads: %+v", threads)
	}
	if res := w.call("bob", "DELETE", "/api/a/ann/doc/comments/2", nil, nil); res.StatusCode != 403 {
		t.Fatalf("bob deleted cat's comment: %d", res.StatusCode)
	}
	if res := w.call("ann", "DELETE", "/api/a/ann/doc/comments/2", nil, nil); res.StatusCode != 204 {
		t.Fatalf("owner delete: %d", res.StatusCode)
	}
}

func TestLinkTailnetLogin(t *testing.T) {
	w := newWorld(t)
	w.publish("ann", publishRequest{Slug: "doc", Files: onePage("<p>one</p>")})
	ctx := context.Background()
	v, err := w.srv.Resolve(ctx, "ann@example.com")
	if err != nil || v.Name != "ann@example.com" {
		t.Fatalf("unlinked: %+v %v", v, err)
	}
	same := map[string]string{"Sec-Fetch-Site": "none"}
	if res := w.do(v, true, same, "POST", "/api/link", nil, nil); res.StatusCode != 403 {
		t.Fatalf("browser minted a link: %d", res.StatusCode)
	}
	var out struct{ URL string }
	w.call("ann", "POST", "/api/link", nil, &out)
	path := strings.TrimPrefix(out.URL, "https://share.test")

	// Opening the link, from the address bar or a link on another site,
	// only asks: it names both sides and links nothing yet.
	clicked := map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "document"}
	for _, hdr := range []map[string]string{same, clicked} {
		res := w.do(v, true, hdr, "GET", path, nil, nil)
		body, _ := io.ReadAll(res.Body)
		if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Fatalf("link page: %d %q", res.StatusCode, res.Header.Get("Content-Security-Policy"))
		}
		has(t, string(body), "ann@example.com", "@ann", `method="post"`)
	}
	if v, _ := w.srv.Resolve(ctx, "ann@example.com"); v.Name != "ann@example.com" {
		t.Fatalf("opening the link linked: %+v", v)
	}
	// Anything else from another site is refused: a frame, a fetch, a post.
	for _, hdr := range []map[string]string{
		{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "iframe"},
		{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "cors", "Sec-Fetch-Dest": "empty"},
	} {
		if res := w.do(v, true, hdr, "GET", path, nil, nil); res.StatusCode != 403 {
			t.Fatalf("GET %v: %d", hdr, res.StatusCode)
		}
	}
	if res := w.do(v, true, clicked, "POST", path, nil, nil); res.StatusCode != 403 {
		t.Fatalf("a cross-site post linked: %d", res.StatusCode)
	}
	// The page's own button links, once.
	if res := w.do(v, true, map[string]string{"Sec-Fetch-Site": "same-origin"}, "POST", path, nil, nil); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("link: %d", res.StatusCode)
	}
	for _, m := range []string{"GET", "POST"} {
		if res := w.do(v, true, same, m, path, nil, nil); res.StatusCode != 404 {
			t.Fatalf("code reused by %s: %d", m, res.StatusCode)
		}
	}
	if v, _ = w.srv.Resolve(ctx, "ann@example.com"); v.Name != "ann" {
		t.Fatalf("linked: %+v", v)
	}
	var a artifactJSON
	if w.do(v, true, map[string]string{"Sec-Fetch-Site": "same-origin"}, "GET", "/api/a/ann/doc", nil, &a); a.Role != "owner" {
		t.Fatalf("linked browser is %q", a.Role)
	}
}

func TestSlugAndDescription(t *testing.T) {
	if got := client.SlugFor("Arguing the chip into existence · interdisciplinary co-design, 2017–2024"); got != "arguing-the-chip-into-existence" {
		t.Fatal(got)
	}
	if got := client.SlugFor(strings.Repeat("a", 60)); len(got) != 40 {
		t.Fatal(got)
	}
	page := `<html><head><style>p{}</style></head><body><h1>T</h1><p class="lead">Six <b>arguments</b> that &amp; shaped it.</p><p>More.</p>`
	if got := describePage([]byte(page)); got != "Six arguments that & shaped it." {
		t.Fatalf("%q", got)
	}
	if got := describePage([]byte(`<meta name="description" content="From meta">` + page)); got != "From meta" {
		t.Fatal(got)
	}
}

func TestLint(t *testing.T) {
	good := `<!doctype html><html><head><meta name="viewport" content="width=device-width, initial-scale=1">
<title>T</title><style>main{max-width:700px;width:100%}</style></head><body><svg></svg><img src="img/a.png"><a href="https://x.test/">x</a><a href="#top">t</a></body></html>`
	if got := lint(map[string][]byte{"index.html": []byte(good), "img/a.png": {1}}, "what it is"); len(got) != 0 {
		t.Errorf("clean page: %q", got)
	}
	bad := `<html><body><div style="width:900px;border-left:4px solid red">` + strings.Repeat("word ", 500) +
		`</div><script src="app.js"></script><img src="/abs.png"><img src="http://x.test/a.png"></body></html>`
	got := strings.Join(lint(map[string][]byte{"index.html": []byte(bad)}, ""), "\n")
	for _, want := range []string{"No description", "viewport", "<title>", "app.js is not among", "/abs.png starts with /", "plain http", "900px", "one side"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if got := lint(map[string][]byte{"index.html": []byte(good + `<form><input name="a"></form><form data-share-form="x"></form>`), "img/a.png": {1}}, "d"); len(got) != 1 || !strings.Contains(got[0], "data-share-form") {
		t.Errorf("form lint = %q", got)
	}
	// A long plain table is data nobody reads; one the kit explores is fine.
	rows := "<table><tbody>" + strings.Repeat("<tr><td>a</td></tr>", 16) + "</tbody></table>"
	if got := lint(map[string][]byte{"index.html": []byte(good + rows), "img/a.png": {1}}, "d"); len(got) != 1 || !strings.Contains(got[0], "16 rows") || !strings.Contains(got[0], "spacecat guide explore") {
		t.Errorf("long table lint = %q", got)
	}
	kit := `<div data-kit="gallery" id="g">` + rows + `</div><script src="kit.js"></script><span data-fact="x"></span>`
	if got := lint(map[string][]byte{"index.html": []byte(good + kit), "img/a.png": {1}}, "d"); len(got) != 2 || !strings.Contains(got[0], "kit.js is not among") || !strings.Contains(got[1], `data-kit="facts"`) {
		t.Errorf("kit lint = %q", got)
	}
	// A page that says it is research is held to the parts research needs.
	research := good + `<meta name="share-kind" content="research"><section data-part="question"></section><section data-part="unknowns"></section>`
	got = strings.Join(lint(map[string][]byte{"index.html": []byte(research), "img/a.png": {1}}, "d"), "\n")
	if !strings.Contains(got, "disagreements") || !strings.Contains(got, "history") || strings.Contains(got, "stress") || strings.Contains(got, "unknowns,") || !strings.Contains(got, "spacecat guide research") {
		t.Errorf("research lint = %q", got)
	}
	research += `<section data-part="disagreements"></section><section data-part="history"></section>`
	// It also says how the research went and shows its evidence.
	got = strings.Join(lint(map[string][]byte{"index.html": []byte(strings.Replace(research, "<svg></svg>", "", 1) + strings.Repeat("<h2>T</h2><details></details>", 6)), "img/a.png": {1}}, "d"), "\n")
	for _, want := range []string{"key-findings, method (data-part)", "6 sections and no list of contents", "6 fold-outs", "no chart or table"} {
		if !strings.Contains(got, want) {
			t.Errorf("research lint lacks %q: %q", want, got)
		}
	}
	research += `<section data-part="method"></section><nav class="toc"></nav><table></table>` + strings.Repeat("<h2>T</h2>", 6)
	// The findings come first, say what each rests on, and are drawn.
	got = strings.Join(lint(map[string][]byte{"index.html": []byte(strings.Replace(research, "<svg></svg>", "<figure><img src=\"img/a.png\"></figure>", 1) + strings.Repeat("<h2>Why is it so?</h2>", 7) + strings.Repeat("word ", 1600)), "img/a.png": {1}}, "d"), "\n")
	for _, want := range []string{"no part named key-findings", "says what it rests on", "1 figure with no caption", "7 of 13 section headings are questions", "no diagram"} {
		if !strings.Contains(got, want) {
			t.Errorf("research lint lacks %q: %q", want, got)
		}
	}
	research += `<section data-part="key-findings"><span class="ev ev-measured">measured</span></section>`
	if got := lint(map[string][]byte{"index.html": []byte(research), "img/a.png": {1}}, "d"); len(got) != 0 {
		t.Errorf("complete research page: %q", got)
	}
	// A table is for comparing at a glance, and the question is told, not pasted.
	long := "<td>" + strings.Repeat("word ", 30) + "</td>"
	wordy := research + strings.Repeat(long, 5) + `<section data-part="question"><blockquote>` + strings.Repeat("word ", 120) + `</blockquote></section>`
	got = strings.Join(lint(map[string][]byte{"index.html": []byte(wordy), "img/a.png": {1}}, "d"), "\n")
	for _, want := range []string{"5 table cells hold more than 25 words", "quotes 120 words in one block"} {
		if !strings.Contains(got, want) {
			t.Errorf("research lint lacks %q: %q", want, got)
		}
	}
	// What is argued from a report says which report.
	proposal := good + `<meta name="share-kind" content="proposal">`
	if got := lint(map[string][]byte{"index.html": []byte(proposal), "img/a.png": {1}}, "d"); len(got) != 1 || !strings.Contains(got[0], "source-report") {
		t.Errorf("proposal lint = %q", got)
	}
	prose := lint(map[string][]byte{"index.html": []byte("<p>" + strings.Repeat("word ", 500) + "</p>")}, "d")
	if !strings.Contains(strings.Join(prose, "\n"), "500 words") {
		t.Errorf("prose only: %q", prose)
	}
	if got := lint(map[string][]byte{"notes.md": []byte("# Hi")}, "d"); len(got) != 0 {
		t.Errorf("markdown: %q", got)
	}

	w := newWorld(t)
	a, _ := w.publish("ann", publishRequest{Slug: "p", Files: map[string][]byte{"index.html": []byte(bad)}})
	if len(a.Warnings) == 0 {
		t.Error("publish returned no warnings")
	}
}

func TestLooks(t *testing.T) {
	w := newWorld(t)
	if res := w.call("ann", "PUT", "/api/looks/acme", map[string]string{"body": "# Acme\ngreen"}, nil); res.StatusCode != 200 {
		t.Fatalf("save: %d", res.StatusCode)
	}
	var l struct{ Owner, Body string }
	if res := w.call("bob", "GET", "/api/looks/ann/acme", nil, &l); res.StatusCode != 200 || l.Body != "# Acme\ngreen" {
		t.Fatalf("bob reads ann's look: %d %+v", res.StatusCode, l)
	}
	if res := w.call("bob", "DELETE", "/api/looks/acme", nil, nil); res.StatusCode != 404 {
		t.Errorf("bob deletes ann's look: %d", res.StatusCode)
	}
	if res := w.call("ann", "DELETE", "/api/looks/acme", nil, nil); res.StatusCode != 200 {
		t.Errorf("ann deletes her look: %d", res.StatusCode)
	}
}

func TestGuideTopicsExist(t *testing.T) {
	index, err := guideFS.ReadFile("guide/index.md")
	if err != nil {
		t.Fatal(err)
	}
	entries, _ := guideFS.ReadDir("guide")
	for _, e := range entries {
		if n := strings.TrimSuffix(e.Name(), ".md"); n != "index" && !strings.Contains(string(index), "`"+n+"`") {
			t.Errorf("guide %q is not listed in the index", n)
		}
	}
}

func TestRecordsAndNotices(t *testing.T) {
	w := newWorld(t)
	w.publish("ann", publishRequest{Title: "Lunch", Files: map[string][]byte{"index.html": []byte("<h1>Lunch</h1>")}})
	rec := "/api/a/ann/lunch/records"
	if res := w.call("bob", "GET", rec, nil, nil); res.StatusCode != 404 {
		t.Fatalf("stranger read records: %d", res.StatusCode)
	}
	w.call("ann", "PUT", "/api/a/ann/lunch/grants", map[string]string{"principal": "bob", "role": "view"}, nil)

	var r Record
	if res := w.call("bob", "POST", rec, map[string]any{"collection": "rsvp", "data": map[string]any{"coming": "yes"}}, &r); res.StatusCode != 200 {
		t.Fatalf("add: %d", res.StatusCode)
	}
	if r.Author != "bob" || string(r.Data) != `{"coming":"yes"}` {
		t.Fatalf("record = %+v", r)
	}
	if res := w.call("bob", "POST", rec, map[string]any{"collection": "rsvp", "data": []int{1}}, nil); res.StatusCode != 400 {
		t.Fatalf("non-object data: %d", res.StatusCode)
	}
	w.call("ann", "PUT", "/api/a/ann/lunch/grants", map[string]string{"principal": "cy", "role": "view"}, nil)
	one := rec + "/" + strconv.FormatInt(r.ID, 10)
	if res := w.call("cy", "PATCH", one, map[string]any{"data": map[string]any{"coming": "no"}}, nil); res.StatusCode != 403 {
		t.Fatalf("another viewer changed the record: %d", res.StatusCode)
	}
	if res := w.call("bob", "PATCH", one, map[string]any{"data": map[string]any{"coming": "no"}}, &r); res.StatusCode != 200 || string(r.Data) != `{"coming":"no"}` {
		t.Fatalf("update: %d %s", res.StatusCode, r.Data)
	}
	var list []Record
	w.call("cy", "GET", rec+"?collection=rsvp", nil, &list)
	if len(list) != 1 {
		t.Fatalf("list = %+v", list)
	}

	// Bob was told of the share; Ann of the answer, and of Bob's comment.
	var c commentJSON
	w.call("bob", "POST", "/api/a/ann/lunch/comments", map[string]any{"body": "Where?"}, &c)
	w.do(Viewer{Name: "ann"}, false, nil, "POST", "/api/a/ann/lunch/comments", map[string]any{"body": "Room 2", "parent_id": c.ID}, nil)
	kinds := func(user string) string {
		var ns []client.Notice
		w.call(user, "GET", "/api/notices", nil, &ns)
		var out []string
		for _, n := range ns {
			out = append(out, n.Kind)
		}
		return strings.Join(out, ",")
	}
	if got := kinds("bob"); got != "reply,shared" {
		t.Errorf("bob's notices = %q", got)
	}
	if got := kinds("ann"); got != "comment,record" {
		t.Errorf("ann's notices = %q", got)
	}
	var push []client.Notice
	w.call("ann", "GET", "/api/notices/push", nil, &push)
	if len(push) != 2 {
		t.Fatalf("push = %+v", push)
	}
	w.call("ann", "POST", "/api/notices/pushed", map[string]int64{"id": push[0].ID}, nil)
	w.call("ann", "GET", "/api/notices/push", nil, &push)
	if len(push) != 1 {
		t.Fatalf("after ack push = %+v", push)
	}
	w.call("ann", "POST", "/api/a/ann/lunch/seen", nil, nil)
	if got := kinds("ann"); got != "" {
		t.Errorf("ann's notices after seeing the page = %q", got)
	}
	if res := w.call("ann", "DELETE", one, nil, nil); res.StatusCode != 204 {
		t.Fatalf("owner delete: %d", res.StatusCode)
	}
}

// A browser linked to a machine account acts as two principals; marking its
// notices read works for it as for anyone.
func TestLinkedBrowserMarksNoticesRead(t *testing.T) {
	w := newWorld(t)
	linked := Viewer{Name: "ann", Login: "ann@example.com"}
	unseen := func() int {
		var ns []client.Notice
		w.do(linked, false, nil, "GET", "/api/notices", nil, &ns)
		return len(ns)
	}
	for _, slug := range []string{"a", "b"} {
		w.publish("ann", publishRequest{Slug: slug, Files: onePage("<p>x</p>")})
		w.call("ann", "PUT", "/api/a/ann/"+slug+"/grants", map[string]string{"principal": "bob", "role": "view"}, nil)
		w.call("bob", "POST", "/api/a/ann/"+slug+"/comments", map[string]any{"body": "hi"}, nil)
	}
	if n := unseen(); n != 2 {
		t.Fatalf("unseen = %d, want 2", n)
	}
	w.do(linked, false, nil, "POST", "/api/a/ann/a/seen", nil, nil)
	if n := unseen(); n != 1 {
		t.Fatalf("after opening one page, unseen = %d, want 1", n)
	}
	w.do(linked, false, nil, "POST", "/api/notices/seen", nil, nil)
	if n := unseen(); n != 0 {
		t.Fatalf("after mark all read, unseen = %d, want 0", n)
	}
}

func TestAnsweredAndNamedPeople(t *testing.T) {
	w := newWorld(t)
	w.publish("ann", publishRequest{Slug: "doc", ConversationID: "c1", Files: onePage("<p>one</p>")})
	w.call("ann", "PUT", "/api/a/ann/doc/grants", map[string]string{"principal": "bob", "role": "view"}, nil)
	w.call("ann", "PUT", "/api/a/ann/doc/grants", map[string]string{"principal": "cat", "role": "edit"}, nil)
	same := map[string]string{"Sec-Fetch-Site": "same-origin"}
	threads := func() (out []commentJSON) {
		w.call("ann", "GET", "/api/a/ann/doc/comments", nil, &out)
		return out
	}

	// Shelley's reply in the thread answers what the thread asked.
	var c1, c2 commentJSON
	w.do(Viewer{Name: "cat"}, true, same, "POST", "/api/a/ann/doc/comments", map[string]any{"body": "@shelley add a title, and tell @bob and @nobody"}, &c1)
	w.do(Viewer{Name: "cat"}, true, same, "POST", "/api/a/ann/doc/comments", map[string]any{"body": "@shelley and a footer"}, &c2)
	w.call("ann", "POST", "/api/inbox/ack", map[string]int64{"id": c1.ID}, nil)
	w.call("ann", "POST", "/api/inbox/ack", map[string]int64{"id": c2.ID}, nil)
	if got := threads(); got[0].Answered || got[1].Answered {
		t.Fatalf("answered before any answer: %+v", got)
	}
	w.call("ann", "POST", "/api/a/ann/doc/comments", map[string]any{"parent_id": c1.ID, "body": "done"}, nil)
	if got := threads(); !got[0].Answered || got[1].Answered {
		t.Fatalf("after the reply: %v %v", got[0].Answered, got[1].Answered)
	}
	// The end of the conversation's turn settles the rest; only the owner's Shelley may say so.
	w.call("bob", "POST", "/api/inbox/done", map[string]string{"conversation_id": "c1"}, nil)
	if threads()[1].Answered {
		t.Fatal("bob ended ann's turn")
	}
	w.call("ann", "POST", "/api/inbox/done", map[string]string{"conversation_id": "c1"}, nil)
	if !threads()[1].Answered {
		t.Fatal("turn ended, still unanswered")
	}

	// A turn that broke off leaves the comment open, says why, and tells the owner; she may have it tried again.
	var c3 commentJSON
	w.do(Viewer{Name: "cat"}, true, same, "POST", "/api/a/ann/doc/comments", map[string]any{"body": "@shelley and a date"}, &c3)
	w.call("ann", "POST", "/api/inbox/ack", map[string]int64{"id": c3.ID}, nil)
	w.call("ann", "POST", "/api/inbox/done", map[string]string{"conversation_id": "c1", "error": "out of LLM credits"}, nil)
	if got := threads()[2]; got.Answered || got.Failed != "out of LLM credits" {
		t.Fatalf("after a failed turn: %+v", got)
	}
	w.call("ann", "POST", "/api/inbox/done", map[string]string{"conversation_id": "c1"}, nil)
	if got := threads()[2]; got.Answered || got.Failed == "" {
		t.Fatalf("a later turn settled what an earlier one failed on: %+v", got)
	}
	var anns []client.Notice
	w.do(Viewer{Name: "ann"}, false, nil, "GET", "/api/notices", nil, &anns)
	if !slices.ContainsFunc(anns, func(n client.Notice) bool { return n.Kind == "failed" }) {
		t.Fatalf("ann was not told: %+v", anns)
	}
	retry := fmt.Sprintf("/api/a/ann/doc/comments/%d/retry", c3.ID)
	if res := w.do(Viewer{Name: "cat"}, true, same, "POST", retry, nil, nil); res.StatusCode != 403 {
		t.Fatalf("an editor retried: %d", res.StatusCode)
	}
	if res := w.call("ann", "POST", retry, nil, nil); res.StatusCode != 403 {
		t.Fatalf("the owner's Shelley retried: %d", res.StatusCode)
	}
	w.do(Viewer{Name: "ann"}, true, same, "POST", retry, nil, nil)
	var again []client.Mention
	if w.call("ann", "GET", "/api/inbox", nil, &again); len(again) != 1 || again[0].ID != c3.ID || threads()[2].Failed != "" {
		t.Fatalf("after retry: inbox %+v", again)
	}
	// A Shelley that starts says so for all its conversations.
	w.call("ann", "POST", "/api/inbox/ack", map[string]int64{"id": c3.ID}, nil)
	w.call("ann", "POST", "/api/inbox/done", map[string]string{"error": "Shelley restarted before it answered"}, nil)
	if got := threads()[2]; got.Failed == "" {
		t.Fatal("a restart left the comment as being worked on")
	}
	w.call("ann", "POST", "/api/a/ann/doc/comments", map[string]any{"parent_id": c3.ID, "body": "done after all"}, nil)
	if got := threads()[2]; !got.Answered || got.Failed != "" {
		t.Fatalf("a reply did not settle it: %+v", got)
	}

	// Someone named with @ hears of it; the page says who can be named.
	var notices []client.Notice
	w.call("bob", "GET", "/api/notices", nil, &notices)
	if len(notices) != 2 || notices[0].Kind != "mention" && notices[1].Kind != "mention" {
		t.Fatalf("bob's notices: %+v", notices)
	}
	var a artifactJSON
	w.call("bob", "GET", "/api/a/ann/doc", nil, &a)
	if !slices.Equal(a.People, []string{"ann", "bob", "cat"}) {
		t.Fatalf("people: %v", a.People)
	}
}

// A page's files and history are an ordinary git repository.
func TestPagesAreGitRepos(t *testing.T) {
	w := newWorld(t)
	files := map[string][]byte{"index.html": []byte("<p>one</p>"), "img/a b.png": {0, 1, 2}, metaFile: []byte("mine")}
	w.publish("ann", publishRequest{Slug: "doc", Title: "Doc", Files: files, Message: "first\n\nwith a body"})
	w.do(Viewer{Name: "ann"}, false, nil, "POST", "/api/artifacts", publishRequest{Slug: "doc", Files: onePage("<p>two</p>")}, nil)

	var vs []versionJSON
	w.call("ann", "GET", "/api/a/ann/doc/versions", nil, &vs)
	if len(vs) != 2 || vs[0].Number != 2 || vs[0].Agent || vs[0].Message != "Published" ||
		!vs[1].Agent || vs[1].Message != "first\n\nwith a body" || !slices.Equal(vs[1].Files, []string{"img/a b.png", "index.html"}) {
		t.Fatalf("versions: %+v", vs)
	}
	if res := w.call("ann", "GET", "/api/a/ann/doc/files/"+metaFile+"?version=1", nil, nil); res.StatusCode != 404 {
		t.Fatalf("the description file is served as a page file: %d", res.StatusCode)
	}

	dir := filepath.Join(w.srv.store.pages, "ann", "doc.git")
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"--git-dir", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	if got := git("log", "--format=%H %an", "main"); got != vs[0].Commit+" ann\n"+vs[1].Commit+" ann" {
		t.Fatalf("git log: %q", got)
	}
	if got := git("show", "main~1:"+metaFile); !strings.Contains(got, `"title": "Doc"`) {
		t.Fatalf("description file: %q", got)
	}
	if got := git("fsck", "--strict"); strings.Contains(got, "error") {
		t.Fatalf("fsck: %s", got)
	}

	// Restoring what is already newest changes nothing; deleting the page deletes the repository.
	if res := w.call("ann", "POST", "/api/a/ann/doc/restore", map[string]int64{"version": 2}, nil); res.StatusCode != 409 {
		t.Fatalf("restore of the newest: %d", res.StatusCode)
	}
	w.call("ann", "DELETE", "/api/a/ann/doc", nil, nil)
	if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("repository survived its page: %v", err)
	}
}

func TestDraft(t *testing.T) {
	w := newWorld(t)
	var a artifactJSON
	w.call("alice", "POST", "/api/artifacts", publishRequest{Slug: "deck", Title: "Deck", Files: map[string][]byte{"index.md": []byte("one")}}, &a)
	w.call("alice", "PUT", "/api/a/alice/deck/grants", map[string]string{"principal": "bob", "role": "view"}, nil)

	w.call("alice", "POST", "/api/artifacts", publishRequest{Slug: "deck", Title: "Deck two", Draft: true, Message: "second pass",
		Files: map[string][]byte{"index.md": []byte("two"), "more.md": []byte("more")}}, &a)
	if a.Version != 1 || a.Draft == nil || a.Draft.Message != "second pass" || !strings.Contains(a.Draft.Changed, "2 files changed") {
		t.Fatalf("after draft: %+v %+v", a, a.Draft)
	}
	var seen artifactJSON
	w.call("bob", "GET", "/api/a/alice/deck", nil, &seen)
	if seen.Draft != nil || seen.Title != "Deck" {
		t.Fatalf("a viewer sees the draft: %+v", seen)
	}
	if code := w.call("bob", "GET", "/c/@alice/deck/draft/", nil, nil).StatusCode; code != 403 {
		t.Fatalf("viewer read the draft: %d", code)
	}
	if code := w.call("alice", "GET", "/c/@alice/deck/draft/more.md", nil, nil).StatusCode; code != 200 {
		t.Fatalf("owner cannot read the draft: %d", code)
	}
	if code := w.call("alice", "POST", "/api/artifacts", publishRequest{Slug: "deck", Title: "Deck two", Draft: true,
		Files: map[string][]byte{"index.md": []byte("two"), "more.md": []byte("more")}}, nil).StatusCode; code != 409 {
		t.Fatalf("same draft again: %d", code)
	}
	if code := w.call("alice", "POST", "/api/a/alice/deck/draft/publish", nil, nil).StatusCode; code != 403 {
		t.Fatalf("an agent published a draft: %d", code)
	}
	a = artifactJSON{}
	w.do(Viewer{Name: "alice"}, false, nil, "POST", "/api/a/alice/deck/draft/publish", nil, &a)
	if a.Version != 2 || a.Draft != nil || a.Title != "Deck two" {
		t.Fatalf("after publishing the draft: %+v", a)
	}
	w.call("alice", "POST", "/api/artifacts", publishRequest{Slug: "deck", Draft: true, Files: map[string][]byte{"index.md": []byte("three")}}, &a)
	a = artifactJSON{}
	w.call("alice", "DELETE", "/api/a/alice/deck/draft", nil, &a)
	if a.Draft != nil || a.Version != 2 {
		t.Fatalf("after discarding: %+v", a)
	}

	// A page may start as a draft, and the list can be narrowed to a conversation.
	w.call("alice", "POST", "/api/artifacts", publishRequest{Slug: "fresh", Title: "Fresh", Draft: true, ConversationID: "c1",
		Files: map[string][]byte{"index.md": []byte("x")}}, &a)
	if a.Version != 0 || a.Draft == nil {
		t.Fatalf("fresh draft: %+v", a)
	}
	var list []artifactJSON
	w.call("alice", "GET", "/api/artifacts?conversation=c0,c1", nil, &list)
	if len(list) != 1 || list[0].Slug != "fresh" || list[0].Conversation != "c1" {
		t.Fatalf("by conversation: %+v", list)
	}
}

// The page's Shelley asks its person on the page, and hears the answer.
func TestAgentQuestion(t *testing.T) {
	w := newWorld(t)
	w.publish("ann", publishRequest{Slug: "talk", Title: "Talk", ConversationID: "c1", Files: onePage("<p>x</p>")})
	w.call("ann", "PUT", "/api/a/ann/talk/grants", map[string]string{"principal": "bob", "role": "view"}, nil)
	var q commentJSON
	w.call("ann", "POST", "/api/a/ann/talk/comments", map[string]any{"body": "Who is this for?"}, &q)
	if q.Asked {
		t.Fatal("the agent's own question came back to it")
	}
	var notices []client.Notice
	w.call("ann", "GET", "/api/notices", nil, &notices)
	if len(notices) != 1 || notices[0].Kind != "comment" || !notices[0].Agent {
		t.Fatalf("ann was not told of her Shelley's question: %+v", notices)
	}
	var viewer, owner commentJSON
	w.do(Viewer{Name: "bob"}, false, nil, "POST", "/api/a/ann/talk/comments", map[string]any{"body": "me", "parent_id": q.ID}, &viewer)
	w.do(Viewer{Name: "ann"}, false, nil, "POST", "/api/a/ann/talk/comments", map[string]any{"body": "the team", "parent_id": q.ID}, &owner)
	if viewer.Asked || !owner.Asked {
		t.Fatalf("asked: viewer %v, owner %v", viewer.Asked, owner.Asked)
	}
}

func TestQuestionsWaiting(t *testing.T) {
	w := newWorld(t)
	w.publish("ann", publishRequest{Slug: "talk", Title: "Talk", ConversationID: "c1", Files: onePage("<p>x</p>")})
	var q, need commentJSON
	w.call("ann", "POST", "/api/a/ann/talk/comments", map[string]any{"body": "Who is this for?"}, &q)
	w.call("ann", "POST", "/api/a/ann/talk/comments", map[string]any{"body": "Size of the industrial market", "research": true}, &need)
	if !need.Research {
		t.Fatal("research flag lost")
	}
	questions := func() []questionJSON {
		var a artifactJSON
		w.do(Viewer{Name: "ann"}, false, nil, "GET", "/api/a/ann/talk", nil, &a)
		return a.Questions
	}
	if got := questions(); len(got) != 2 || got[1].ID != need.ID || !got[1].Research {
		t.Fatalf("questions: %+v", got)
	}
	// An answer from a person settles a question; research stays until resolved.
	w.do(Viewer{Name: "ann"}, false, nil, "POST", "/api/a/ann/talk/comments", map[string]any{"body": "the team", "parent_id": q.ID}, nil)
	w.do(Viewer{Name: "ann"}, false, nil, "POST", "/api/a/ann/talk/comments", map[string]any{"body": "on it", "parent_id": need.ID}, nil)
	if got := questions(); len(got) != 1 || got[0].ID != need.ID || got[0].Handed {
		t.Fatalf("after answers: %+v", got)
	}
	w.call("ann", "POST", "/api/a/ann/talk/comments/"+strconv.FormatInt(need.ID, 10)+"/handed", nil, nil)
	if got := questions(); !got[0].Handed {
		t.Fatal("not marked as handed on")
	}
	w.do(Viewer{Name: "ann"}, false, nil, "PATCH", "/api/a/ann/talk/comments/"+strconv.FormatInt(need.ID, 10), map[string]bool{"resolved": true}, nil)
	if got := questions(); len(got) != 0 {
		t.Fatalf("after resolve: %+v", got)
	}
	if res := w.do(Viewer{Name: "ann"}, false, nil, "POST", "/api/a/ann/talk/comments", map[string]any{"body": "x", "research": true}, nil); res.StatusCode != 400 {
		t.Fatal("a person marked a comment as research")
	}
}

func TestRebase(t *testing.T) {
	files := map[string][]byte{
		"index.html": []byte(`<a href="/kb/x.html#s">x</a><img src="/img/a.png"><a href="/data.csv">d</a><a href="rel.html">r</a><a href="//cdn.test/a">c</a>`),
		"data.csv":   {1},
	}
	if err := rebase(files, "https://site.test/"); err != nil {
		t.Fatal(err)
	}
	want := `<a href="https://site.test/kb/x.html#s">x</a><img src="https://site.test/img/a.png"><a href="data.csv">d</a><a href="rel.html">r</a><a href="//cdn.test/a">c</a>`
	if got := string(files["index.html"]); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if rebase(files, "site.test") == nil {
		t.Error("a base with no scheme was taken")
	}
}

// API.md is the contract clients are built against: every route is in it,
// and it names the version the service speaks.
func TestAPIContract(t *testing.T) {
	doc, err := os.ReadFile("API.md")
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile("server.go")
	if err != nil {
		t.Fatal(err)
	}
	routes := regexp.MustCompile(`api\("([A-Z]+ /[^"]*)"`).FindAllSubmatch(src, -1)
	if len(routes) < 40 {
		t.Fatalf("found only %d routes in server.go", len(routes))
	}
	for _, m := range routes {
		if !bytes.Contains(doc, []byte("`"+string(m[1])+"`")) {
			t.Errorf("API.md does not describe %s", m[1])
		}
	}
	if want := fmt.Sprintf("version %d\n", client.APIVersion); !bytes.Contains(doc, []byte(want)) {
		t.Errorf("API.md is not for API %d", client.APIVersion)
	}

	w := newWorld(t)
	var me struct{ API int }
	res := w.call("ann", "GET", "/api/me", nil, &me)
	if me.API != client.APIVersion || res.Header.Get(client.APIHeader) != strconv.Itoa(client.APIVersion) {
		t.Fatalf("api %d, header %q", me.API, res.Header.Get(client.APIHeader))
	}
	for header, want := range map[string]int{"": 200, strconv.Itoa(client.APIVersion): 200, strconv.Itoa(client.APIVersion + 1): 426, "0": 426, "x": 400} {
		res := w.do(Viewer{Name: "ann", Agent: true}, false, map[string]string{client.APIHeader: header}, "GET", "/api/me", nil, nil)
		if res.StatusCode != want {
			t.Errorf("%s: %q got %d, want %d", client.APIHeader, header, res.StatusCode, want)
		}
	}
}

// A viewer's tab hears of every change to the page it shows.
func TestEvents(t *testing.T) {
	w := newWorld(t)
	w.publish("ann", publishRequest{Slug: "doc", Files: onePage("<p>one</p>")})
	ts := httptest.NewServer(w.srv.Handler(false, func(*http.Request) (Viewer, error) { return Viewer{Name: "ann", Agent: true}, nil }))
	defer ts.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", ts.URL+"/api/a/ann/doc/events", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatal(ct)
	}
	lines := bufio.NewScanner(res.Body)
	next := func(want string) {
		t.Helper()
		for lines.Scan() {
			if lines.Text() == want {
				return
			}
		}
		t.Fatalf("stream ended before %q", want)
	}
	next(": ok")
	var st struct{ Viewers int }
	w.call("ann", "POST", "/api/a/ann/doc/status", map[string]string{"text": "Editing"}, &st)
	if st.Viewers != 1 {
		t.Fatalf("%d tabs counted", st.Viewers)
	}
	next("event: change")
	w.call("ann", "POST", "/api/a/ann/doc/comments", map[string]string{"body": "hi"}, nil)
	next("event: change")

	if res := w.call("bob", "GET", "/api/a/ann/doc/events", nil, nil); res.StatusCode != 404 {
		t.Fatalf("a stranger subscribed: %d", res.StatusCode)
	}
}

// Until the first release there is nothing to upgrade from, so the schema
// is one file (beside the table that records migrations). See AGENTS.md.
func TestOneSchemaFileBeforeTheFirstRelease(t *testing.T) {
	entries, err := schemaFS.ReadDir("schema")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if want := []string{"000-migrations.sql", "001-init.sql"}; !slices.Equal(names, want) {
		t.Fatalf("schema files %v, want %v: fold the change into 001-init.sql", names, want)
	}
}

func TestPageCarriesItsOwnFiles(t *testing.T) {
	w := newWorld(t)
	w.publish("ann", publishRequest{Slug: "kit", Files: map[string][]byte{
		"index.html": []byte(`<head><link rel="stylesheet" href="css/look.css"><LINK href='print.css' rel=stylesheet media="print">` +
			`<link rel="icon" href="i.png"></head><body><script src="lib/app.js"></script><script defer src="./late.js" ></script>` +
			`<script src="https://cdn.example/x.js"></script><script src="missing.js"></script><script src="/static/kit.js"></script><script type="module" src="lib/app.js"></script>` +
			`<script>s = '<script src="late.js"></script><!-- <link rel="stylesheet" href="print.css"> --></body>`),
		"css/look.css": []byte("p{color:red}/* </style> */"), "print.css": []byte("p{color:#000}"),
		"lib/app.js": []byte(`let a = "</script>"`), "late.js": []byte("let b"), "i.png": {1},
		"notes.md": []byte("| a | b |\n|---|---|\n" + strings.Repeat("| 1 | 2 |\n", 20)),
	}})
	get := func(path string) string {
		rec := httptest.NewRecorder()
		w.srv.Handler(true, func(*http.Request) (Viewer, error) { return Viewer{Name: "ann"}, nil }).
			ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		return rec.Body.String()
	}
	body := get("/c/@ann/kit/1/")
	has(t, body, `<style>p{color:red}/* <\/style> */</style>`, `<style media="print">p{color:#000}</style>`, `<link rel="icon" href="i.png">`,
		`<script>let a = "<\/script>"</script>`, `<script src="https://cdn.example/x.js"></script>`, `<script src="missing.js"></script>`,
		// Left as they are: a module (its imports are relative to its own
		// address), and what only looks like a tag.
		`<script type="module" src="lib/app.js"></script>`, `<script>s = '<script src="late.js"></script>`, `<!-- <link rel="stylesheet" href="print.css"> -->`)
	// A deferred script still runs after everything else in the page.
	if !strings.HasSuffix(body, "</script><script>let b</script></body>") || strings.Count(body, "let b") != 1 {
		t.Errorf("deferred script is not last:\n%.300s", body[len(body)-300:])
	}
	kit, _ := webFS.ReadFile("web/kit.js")
	if strings.Contains(body, "/static/") || !strings.Contains(body, string(kit)[:200]) {
		t.Errorf("the service's own scripts are not in the page:\n%.600s", body)
	}
	if md := get("/c/@ann/kit/1/notes.md"); strings.Contains(md, `src="/static/`) || !strings.Contains(md, "data-kit=") {
		t.Errorf("markdown still loads scripts:\n%.300s", md)
	}
}

// gitIn runs git in dir with no configuration of the user's, and returns
// what it printed and whether it worked.
func gitIn(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// basic is the Authorization header of HTTP Basic auth.
func basic(user, token string) map[string]string {
	return map[string]string{"Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+token))}
}

// A caller may say who it is with HTTP Basic auth, user or user@host, on
// any door. For now the token is not checked: the name must be the one the
// door itself tells (the socket's UNIX user, the tailnet login or the user
// it is linked to), and the host is only passed along.
func TestBasicAuth(t *testing.T) {
	w := newWorld(t)
	ann := Viewer{Name: "ann", Login: "ann@corp.example"}
	type me struct {
		Name, Host string
		Agent      bool
	}
	for _, c := range []struct {
		user string
		want me
	}{
		{"ann", me{"ann", "", true}},
		{"ann@shelley-1.example", me{"ann", "shelley-1.example", true}},
		{"ann@corp.example", me{"ann", "", true}},
	} {
		var got me
		if res := w.do(ann, true, basic(c.user, "anything"), "GET", "/api/me", nil, &got); res.StatusCode != 200 || got != c.want {
			t.Errorf("%s: %d %+v, want %+v", c.user, res.StatusCode, got, c.want)
		}
	}
	// Without it a browser is the person the door says, and is not asked.
	var got me
	if res := w.do(ann, true, map[string]string{"Sec-Fetch-Site": "same-origin"}, "GET", "/api/me", nil, &got); res.StatusCode != 200 || got != (me{"ann", "", false}) || res.Header.Get("WWW-Authenticate") != "" {
		t.Errorf("no auth: %d %+v %q", res.StatusCode, got, res.Header.Get("WWW-Authenticate"))
	}
	// A name the door cannot vouch for is refused, and asked again.
	for _, user := range []string{"bob", "bob@shelley-1.example", "ann.x"} {
		res := w.do(ann, true, basic(user, "t"), "GET", "/api/me", nil, nil)
		if res.StatusCode != 401 || !strings.HasPrefix(res.Header.Get("WWW-Authenticate"), "Basic ") {
			t.Errorf("%s: %d %q", user, res.StatusCode, res.Header.Get("WWW-Authenticate"))
		}
	}
	// Only Basic auth makes a program of a caller with no Sec-Fetch-Site.
	if res := w.do(ann, true, map[string]string{"Authorization": "Bearer t"}, "GET", "/api/me", nil, nil); res.StatusCode != 403 {
		t.Errorf("bearer: %d", res.StatusCode)
	}
	// A cross-site request is still refused, Basic auth or not.
	if res := w.do(ann, true, map[string]string{"Sec-Fetch-Site": "cross-site", "Authorization": basic("ann", "t")["Authorization"]}, "GET", "/api/me", nil, nil); res.StatusCode != 403 {
		t.Errorf("cross-site: %d", res.StatusCode)
	}
}

// Any git client clones and fetches a page's whole history from the
// browsers' door: one commit per version, nothing else, and no push. The
// caller must say who it is with Basic auth, which git does when asked.
// Access is out of scope for now, so a restricted page is open to anyone.
func TestGitClone(t *testing.T) {
	w := newWorld(t)
	ts := httptest.NewServer(w.srv.Handler(true, func(*http.Request) (Viewer, error) {
		return Viewer{Name: "carol"}, nil
	}))
	defer ts.Close()
	git := func(dir string, args ...string) string {
		t.Helper()
		out, err := gitIn(dir, args...)
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return out
	}

	w.publish("ann", publishRequest{Slug: "doc", Title: "Doc", Message: "first", Files: onePage("<p>one</p>")})
	w.do(Viewer{Name: "ann"}, false, nil, "POST", "/api/artifacts", publishRequest{Slug: "doc", Message: "second", Files: onePage("<p>two</p>")}, nil)
	w.call("ann", "POST", "/api/artifacts", publishRequest{Slug: "doc", Draft: true, Files: onePage("<p>draft</p>")}, nil)

	tmp := t.TempDir()
	if out, err := gitIn(tmp, "clone", ts.URL+"/git/@ann/doc.git"); err == nil || !strings.Contains(out, "Username") {
		t.Fatalf("anonymous clone: %v\n%s", err, out)
	}
	host := strings.TrimPrefix(ts.URL, "http://")
	if out, err := gitIn(tmp, "clone", "http://bob:t@"+host+"/git/@ann/doc.git"); err == nil || !strings.Contains(out, "Authentication failed") {
		t.Fatalf("clone as someone else: %v\n%s", err, out)
	}
	// Who may read the page may clone it; to anyone else it does not exist.
	url := "http://carol@" + host + "/git/@ann/doc.git"
	if out, err := gitIn(tmp, "clone", url, "doc"); err == nil || !strings.Contains(out, "remote: No such page") {
		t.Fatalf("clone by a stranger: %v\n%s", err, out)
	}
	w.call("ann", "PUT", "/api/a/ann/doc/grants", map[string]string{"principal": "carol", "role": "view"}, nil)
	git(tmp, "clone", "--quiet", url, "doc")
	dir := filepath.Join(tmp, "doc")
	if got := git(dir, "log", "--reverse", "--format=%an|%s|%(trailers:key=Via,valueonly)"); got != "ann|first|Shelley\n\nann|second|\n" {
		t.Fatalf("history:\n%q", got)
	}
	if got := git(dir, "show", "HEAD~1:index.html") + git(dir, "show", "HEAD:index.html"); got != "<p>one</p><p>two</p>" {
		t.Fatalf("contents: %q", got)
	}
	if got := git(dir, "show", "HEAD:.share.json"); !strings.Contains(got, `"title": "Doc"`) {
		t.Fatalf(".share.json: %s", got)
	}
	// The draft is not a version, and is not served.
	if got := git(dir, "ls-remote", "origin"); strings.Count(got, "\n") != 2 || !strings.Contains(got, "\tHEAD\n") || !strings.Contains(got, "\trefs/heads/main\n") {
		t.Fatalf("refs:\n%s", got)
	}

	w.do(Viewer{Name: "ann"}, false, nil, "POST", "/api/a/ann/doc/draft/publish", nil, nil)
	git(dir, "fetch", "--quiet")
	if got := git(dir, "show", "origin/main:index.html"); got != "<p>draft</p>" {
		t.Fatalf("after fetch: %q", got)
	}

	// Large requests come gzipped, as git sends them.
	head := strings.Fields(git(dir, "rev-parse", "origin/main"))[0]
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	fmt.Fprintf(zw, "0032want %s\n00000009done\n", head)
	zw.Close()
	req, _ := http.NewRequest("POST", url+"/git-upload-pack", &gz)
	req.SetBasicAuth("carol", "")
	req.Header.Set("Content-Encoding", "gzip")
	req.Header.Set("Content-Type", "application/x-git-upload-pack-request")
	if res, err := http.DefaultClient.Do(req); err != nil || res.StatusCode != 200 {
		t.Fatalf("gzip: %v %v", err, res)
	} else if body, _ := io.ReadAll(res.Body); !bytes.HasPrefix(body, []byte("0008NAK\nPACK")) {
		t.Fatalf("gzip: %.40q", body)
	}

	// Viewing is not editing.
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("<p>mine</p>"), 0o644)
	git(dir, "-c", "user.name=carol", "-c", "user.email=c@c", "commit", "--quiet", "-am", "mine")
	if out, err := gitIn(dir, "push", "origin", "HEAD:main"); err == nil || !strings.Contains(out, "remote: You can view") {
		t.Fatalf("push by a viewer:\n%s", out)
	}
	var vs []versionJSON
	if w.call("ann", "GET", "/api/a/ann/doc/versions", nil, &vs); len(vs) != 3 {
		t.Fatalf("%d versions after a push", len(vs))
	}

	if out, err := gitIn(tmp, "clone", "http://carol@"+host+"/git/@ann/nope.git"); err == nil || !strings.Contains(out, "not found") {
		t.Fatalf("unknown page: %v\n%s", err, out)
	}
	w.call("ann", "DELETE", "/api/a/ann/doc/grants/carol", nil, nil)
	if out, err := gitIn(dir, "fetch"); err == nil || !strings.Contains(out, "remote: No such page") {
		t.Fatalf("fetch after the grant went: %v\n%s", err, out)
	}
	for _, path := range []string{"/git/@ann/nope.git/info/refs?service=git-upload-pack", "/git/@ann/doc/info/refs?service=git-upload-pack", "/git/@ann/doc.git/info/refs?service=git-upload-pack"} {
		if res := w.do(Viewer{Name: "bob"}, true, basic("bob", ""), "GET", path, nil, nil); res.StatusCode != 404 {
			t.Fatalf("%s: %v", path, res.StatusCode)
		}
	}
	// A shared page, running in the reader's browser, reaches none of it.
	if res := w.do(Viewer{Name: "bob"}, true, map[string]string{"Sec-Fetch-Site": "cross-site", "Authorization": basic("bob", "")["Authorization"]}, "GET", "/git/@ann/doc.git/info/refs?service=git-upload-pack", nil, nil); res.StatusCode != 403 {
		t.Fatalf("cross-site: %d", res.StatusCode)
	}
}

// An editor publishes by pushing one commit on top of the newest version to
// main: it is the next version, as if published. The service decides what
// a version may be, and says why it refuses one in git's own report.
func TestGitPush(t *testing.T) {
	w := newWorld(t)
	door := func(name string) string {
		ts := httptest.NewServer(w.srv.Handler(true, func(*http.Request) (Viewer, error) { return Viewer{Name: name}, nil }))
		t.Cleanup(ts.Close)
		return "http://" + name + "@" + strings.TrimPrefix(ts.URL, "http://") + "/git/@ann/doc.git"
	}
	run := func(dir string, args ...string) (string, error) {
		return gitIn(dir, append([]string{"-c", "user.name=" + filepath.Base(dir), "-c", "user.email=x@x"}, args...)...)
	}
	git := func(dir string, args ...string) string {
		t.Helper()
		out, err := run(dir, args...)
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return out
	}
	refused := func(dir string, why string) {
		t.Helper()
		out, err := run(dir, "push", "origin", "HEAD:main")
		if err == nil || !strings.Contains(out, why) {
			t.Fatalf("push: %v, want %q:\n%s", err, why, out)
		}
		git(dir, "reset", "--quiet", "--hard", "origin/main")
	}
	write := func(dir, name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(dir, msg string) {
		git(dir, "add", "-A")
		git(dir, "commit", "--quiet", "-m", msg+"\n\nVia: Shelley")
	}
	versions := func() []versionJSON {
		var vs []versionJSON
		w.call("ann", "GET", "/api/a/ann/doc/versions", nil, &vs)
		return vs
	}

	w.publish("ann", publishRequest{Slug: "doc", Title: "Doc", Files: onePage("<p>one</p>")})
	tmp := t.TempDir()
	ann, bob := filepath.Join(tmp, "ann"), filepath.Join(tmp, "bob")
	git(tmp, "clone", "--quiet", door("ann"), ann)
	w.call("ann", "PUT", "/api/a/ann/doc/grants", map[string]string{"principal": "bob", "role": "view"}, nil)
	git(tmp, "clone", "--quiet", door("bob"), bob)

	write(ann, "index.html", "<p>two</p>")
	write(ann, ".share.json", `{"title": "Doc two", "description": "The second."}`)
	commit(ann, "Second")
	out := git(ann, "push", "origin", "HEAD:main")
	has(t, out, "remote: Published version 2 of “Doc two”")
	vs := versions()
	if len(vs) != 2 || vs[0].Message != "Second" || vs[0].Author != "ann" || !vs[0].Agent {
		t.Fatalf("versions: %+v", vs)
	}
	var page artifactJSON
	var raw json.RawMessage
	w.call("ann", "GET", "/api/a/ann/doc", nil, &raw)
	json.Unmarshal(raw, &page)
	if page.Title != "Doc two" || page.Description != "The second." || page.Version != 2 {
		t.Fatalf("page: %+v", page)
	}

	// Pushing needs edit access, and then the newest version.
	write(bob, "index.html", "<p>bob</p>")
	commit(bob, "Bob's")
	refused(bob, "remote: You can view @ann/doc")
	w.call("ann", "PUT", "/api/a/ann/doc/grants", map[string]string{"principal": "bob", "role": "edit"}, nil)
	write(bob, "notes.md", "# Notes")
	commit(bob, "Notes")
	write(ann, "index.html", "<p>three</p>")
	commit(ann, "Third")
	git(ann, "push", "--quiet", "origin", "HEAD:main")
	refused(bob, "fetch first")
	write(bob, "notes.md", "# Notes")
	commit(bob, "Notes")
	git(bob, "pull", "--quiet", "--rebase")
	has(t, git(bob, "push", "origin", "HEAD:main"), "Published version 4")
	if vs := versions(); len(vs) != 4 || vs[0].Author != "bob" || len(vs[0].Files) != 2 {
		t.Fatalf("versions: %+v", vs)
	}

	// What a version may be.
	git(ann, "pull", "--quiet")
	write(ann, "a.md", "a")
	git(ann, "add", "a.md")
	commit(ann, "One")
	write(ann, "a.md", "b")
	commit(ann, "Two")
	refused(ann, "one commit")
	git(ann, "commit", "--quiet", "--allow-empty", "-m", "Empty\n\nVia: Shelley")
	refused(ann, "Nothing changed")
	write(ann, "a.md", "c")
	git(ann, "add", "a.md")
	git(ann, "commit", "--quiet", "-m", "No trailer")
	refused(ann, "Via: Shelley")
	write(ann, "a.md", "e")
	git(ann, "add", "a.md")
	git(ann, "-c", "user.name=eve", "commit", "--quiet", "-m", "Eve\n\nVia: Shelley")
	refused(ann, "author")
	git(ann, "rm", "--quiet", ".share.json")
	commit(ann, "No meta")
	refused(ann, ".share.json")
	write(ann, "a.md", "d")
	git(ann, "add", "a.md")
	commit(ann, "Elsewhere")
	if out, err := run(ann, "push", "origin", "HEAD:refs/heads/other"); err == nil || !strings.Contains(out, "only main") {
		t.Fatalf("push to another branch: %v\n%s", err, out)
	}
	if vs := versions(); len(vs) != 4 {
		t.Fatalf("%d versions after refusals", len(vs))
	}
}

