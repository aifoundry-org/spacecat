package spacecat

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"

	"github.com/aifoundry-org/spacecat/client"
)

// These tests drive the viewer in a real browser, with real pointer and key
// events, as one person. They need Chrome: $SPACECAT_BROWSER, or one on PATH.

// tab is one person's browser tab on a world.
type tab struct {
	*world
	ctx  context.Context
	url  string
	mu   sync.Mutex
	seen []string // "METHOD path site status" of every request the service got
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) { w.status = code; w.ResponseWriter.WriteHeader(code) }
func (w *statusWriter) Flush()               { w.ResponseWriter.(http.Flusher).Flush() }

func openTab(t *testing.T, w *world, as string) *tab {
	t.Helper()
	return openTabWith(t, w, func(*http.Request) (Viewer, error) { return Viewer{Name: as}, nil })
}

// openTailnetTab is a tab signed in to the tailnet as login, linked or not.
func openTailnetTab(t *testing.T, w *world, login string) *tab {
	t.Helper()
	return openTabWith(t, w, func(r *http.Request) (Viewer, error) { return w.srv.Resolve(r.Context(), login) })
}

func openTabWith(t *testing.T, w *world, identify func(*http.Request) (Viewer, error)) *tab {
	t.Helper()
	path := browserPath()
	if path == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("no browser for the viewer tests: install Chrome or set SPACECAT_BROWSER")
		}
		t.Skip("no browser: set SPACECAT_BROWSER to run the viewer tests")
	}
	b := &tab{world: w}
	h := w.srv.Handler(true, identify)
	ts := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rec := &statusWriter{ResponseWriter: rw, status: 200}
		h.ServeHTTP(rec, r)
		b.mu.Lock()
		b.seen = append(b.seen, fmt.Sprintf("%s %s %s %d", r.Method, r.URL.Path, r.Header.Get("Sec-Fetch-Site"), rec.status))
		b.mu.Unlock()
	}))
	t.Cleanup(ts.Close)
	b.url = ts.URL
	opts := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(path), chromedp.NoSandbox, chromedp.WindowSize(1280, 800))
	actx, cancel := chromedp.NewExecAllocator(context.Background(), opts...)
	t.Cleanup(cancel)
	ctx, cancel := chromedp.NewContext(actx)
	t.Cleanup(cancel)
	ctx, cancel = context.WithTimeout(ctx, 90*time.Second)
	t.Cleanup(cancel)
	b.ctx = ctx
	b.do(emulation.SetFocusEmulationEnabled(true))
	return b
}

func (b *tab) do(actions ...chromedp.Action) {
	b.t.Helper()
	if err := chromedp.Run(b.ctx, actions...); err != nil {
		var text string
		chromedp.Run(b.ctx, chromedp.Evaluate(`document.body.innerText`, &text))
		b.t.Fatalf("%v\nthe tab shows:\n%s", err, text)
	}
}

func (b *tab) open(path string) { b.t.Helper(); b.do(chromedp.Navigate(b.url + path)) }

// until waits for a JavaScript condition to hold in the shell. The waiting
// happens in the page and without a user gesture (chromedp.Poll makes one,
// which would let a page save as though its reader had clicked).
func (b *tab) until(js string) {
	b.t.Helper()
	wait := `new Promise((ok) => { const t = setInterval(() => { let v = false; try { v = ` + js + `; } catch {} if (v) { clearInterval(t); ok(true); } }, 20); })`
	ctx, cancel := context.WithTimeout(b.ctx, 20*time.Second)
	defer cancel()
	for {
		err := chromedp.Run(ctx, chromedp.Evaluate(wait, nil, func(p *runtime.EvaluateParams) *runtime.EvaluateParams { return p.WithAwaitPromise(true) }))
		if err == nil {
			return
		}
		if ctx.Err() != nil {
			var text string
			chromedp.Run(b.ctx, chromedp.Evaluate(`document.body.innerText`, &text))
			b.t.Fatalf("never held: %s\nthe tab shows:\n%s", js, text)
		}
		// The tab went to another page while we waited: wait there.
	}
}

// sees waits until the tab shows the text.
func (b *tab) sees(text string) {
	b.t.Helper()
	b.until(`document.body.innerText.includes(` + strconv.Quote(text) + `)`)
}

// click scrolls to what sel finds and presses its middle, where it is now:
// the viewer may draw it anew between finding and pressing.
func (b *tab) click(sel string) {
	b.t.Helper()
	q := `document.querySelector(` + strconv.Quote(sel) + `)`
	b.until(`!!` + q + ` && ` + q + `.checkVisibility()`)
	var at []float64
	b.do(chromedp.Evaluate(`(() => { const e = `+q+`; e.scrollIntoView({ block: "nearest", behavior: "instant" }); const r = e.getBoundingClientRect(); return [r.left + r.width / 2, r.top + r.height / 2]; })()`, &at))
	b.do(chromedp.MouseClickXY(at[0], at[1]))
}

func (b *tab) clickText(tag, text string) {
	b.t.Helper()
	find := fmt.Sprintf(`[...document.querySelectorAll(%q)].find((e) => e.textContent.trim() === %q)`, tag, text)
	b.until(`!!` + find)
	b.do(chromedp.Evaluate(find+`.click()`, nil))
}

func (b *tab) typeIn(sel, text string) {
	b.t.Helper()
	b.do(chromedp.WaitVisible(sel, chromedp.ByQuery), chromedp.SendKeys(sel, text, chromedp.ByQuery))
}

// inFrame clicks a point of the shared page, measured from its top left.
// Chrome runs the page in a process of its own, and until it can route
// pointer events there they land on the frame's element in the viewer
// instead: such a click missed the page and is made again.
func (b *tab) inFrame(x, y float64, opts ...chromedp.MouseOption) {
	b.t.Helper()
	var at []float64
	b.do(chromedp.Evaluate(`(() => { const r = document.querySelector("iframe").getBoundingClientRect(); return [r.left, r.top]; })()`, &at))
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); {
		var missed bool
		b.do(chromedp.Evaluate(`if (!window.watchingFrame) { watchingFrame = true; addEventListener("mousedown", (e) => { if (e.target.tagName === "IFRAME") missedFrame = true; }, true); } missedFrame = false`, nil),
			chromedp.MouseClickXY(at[0]+x, at[1]+y, opts...),
			chromedp.Evaluate(`missedFrame`, &missed))
		if !missed {
			return
		}
	}
	b.t.Fatal("clicks never reached the page's frame")
}

// enter presses Enter in whatever has the focus.
func (b *tab) enter() {
	b.t.Helper()
	key := func(kind input.KeyType) chromedp.Action {
		return input.DispatchKeyEvent(kind).WithKey("Enter").WithCode("Enter").WithWindowsVirtualKeyCode(13)
	}
	b.do(key(input.KeyRawDown), key(input.KeyUp))
}

// framed waits until the page's frame has drawn itself and answers the shell.
func (b *tab) framed() {
	b.t.Helper()
	b.until(`!!document.querySelector("iframe") && document.querySelector("iframe").src.includes("/c/")`)
	b.until(`"ready" in document.querySelector("iframe").dataset`)
}

func (b *tab) requests(match string) []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []string
	for _, r := range b.seen {
		if strings.Contains(r, match) {
			out = append(out, r)
		}
	}
	return out
}

func block(text string) string {
	return `<!doctype html><html><head><meta name="viewport" content="width=device-width"><meta name="description" content="d"><title>The plan</title></head>
<body style="margin:0"><p style="margin:0;padding:40px;font:24px sans-serif">` + text + `</p></body></html>`
}

func TestViewerDashboard(t *testing.T) {
	w := newWorld(t)
	w.publish("ann", publishRequest{Slug: "plan", Title: "The plan", Files: onePage(block("Ship it on Friday."))})
	w.publish("bob", publishRequest{Slug: "theirs", Title: "Bob's notes", Files: onePage(block("x"))})
	w.call("bob", "PUT", "/api/a/bob/theirs/grants", map[string]string{"principal": "ann", "role": "view"}, nil)
	w.publish("bob", publishRequest{Slug: "secret", Title: "Bob's secret", Files: onePage(block("x"))})
	b := openTab(t, w, "ann")
	b.open("/")
	b.sees("spacecat")
	b.sees("You are @ann")
	b.sees("The plan")
	b.sees("Bob's notes")
	b.sees("shared with you Bob's notes")
	var text, icon string
	b.do(chromedp.Evaluate(`document.body.innerText`, &text), chromedp.Evaluate(`document.querySelector("link[rel=icon]").href`, &icon))
	if strings.Contains(text, "Bob's secret") {
		t.Fatal("the dashboard lists a page that is not shared")
	}
	if !strings.HasSuffix(icon, "/static/logo.png") {
		t.Fatalf("icon is %q", icon)
	}
	b.clickText(".item .t", "The plan")
	b.until(`location.pathname === "/@ann/plan"`)
}

// The link `spacecat link` prints works when clicked on another site, a
// Shelley chat for instance: it asks, names both sides, and links on the
// person's click.
func TestViewerLinksFromAnotherSite(t *testing.T) {
	w := newWorld(t)
	w.publish("ann", publishRequest{Slug: "plan", Title: "The plan", Files: onePage(block("x"))})
	b := openTailnetTab(t, w, "ann@example.com")
	var out struct{ URL string }
	w.call("ann", "POST", "/api/link", nil, &out)
	link := b.url + strings.TrimPrefix(out.URL, "https://share.test")
	chat := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(rw, `<!doctype html><p>Open <a id="go" href="%s">this link</a></p>`, link)
	}))
	t.Cleanup(chat.Close)
	// Another host name is another site.
	b.do(chromedp.Navigate(strings.Replace(chat.URL, "127.0.0.1", "localhost", 1)))
	b.click("#go")
	b.sees("Link this browser to @ann?")
	b.sees("ann@example.com")
	if got := b.requests("GET /link cross-site 200"); len(got) != 1 {
		t.Fatalf("the link was not followed from another site: %v", b.requests("/link"))
	}
	b.click("button[type=submit]")
	b.sees("You are @ann")
	b.sees("The plan")
	if got := b.requests("POST /link same-origin 303"); len(got) != 1 {
		t.Fatalf("linking: %v", b.requests("/link"))
	}
}

func TestViewerComments(t *testing.T) {
	w := newWorld(t)
	w.publish("ann", publishRequest{Slug: "plan", Title: "The plan", Files: onePage(block("Ship it on Friday."))})
	b := openTab(t, w, "ann")
	b.open("/@ann/plan")
	b.framed()
	b.until(`document.title === "The plan"`)

	// A comment on the whole page, from the rail.
	b.click(`button[aria-label="Comments, 0 open"]`)
	b.typeIn(`textarea[aria-label="Comment on the whole page"]`, "Is Friday firm?\r")
	b.sees("Is Friday firm?")
	b.until(`!!document.querySelector('button[aria-label="Comments, 1 open"]')`)

	// A comment pinned to a block: the round button, then a click on the page.
	b.click(`button[aria-label="Comment on anything"]`)
	b.sees("anything to pin a comment")
	b.inFrame(120, 60)
	b.typeIn(`.pin-composer textarea`, "Which Friday?\r")
	b.sees("Which Friday?")

	// One arriving from an agent shows without a reload.
	w.call("ann", "POST", "/api/a/ann/plan/comments", map[string]string{"body": "Shelley here."}, nil)
	b.sees("Shelley here.")
	b.until(`!!document.querySelector('button[aria-label="Comments, 3 open"]')`)

	var threads []commentJSON
	w.call("ann", "GET", "/api/a/ann/plan/comments", nil, &threads)
	if len(threads) != 3 {
		t.Fatalf("%d threads", len(threads))
	}
	if c := threads[0]; c.Author != "ann" || c.Agent || c.Block != "" || c.Body != "Is Friday firm?" {
		t.Fatalf("whole-page comment: %+v", c)
	}
	if c := threads[1]; c.Agent || c.Block == "" || c.BlockText != "Ship it on Friday." || c.Body != "Which Friday?" {
		t.Fatalf("pinned comment: %+v", c)
	}

	// Reply, then resolve.
	b.typeIn(`[data-thread="1"] textarea[aria-label="Reply"]`, "Yes.\r")
	b.sees("Yes.")
	b.clickText(`[data-thread="1"] button`, "Resolve")
	b.until(`!!document.querySelector('button[aria-label="Comments, 2 open"]')`)
	w.call("ann", "GET", "/api/a/ann/plan/comments", nil, &threads)
	if !threads[0].Resolved || len(threads[0].Replies) != 1 || threads[0].Replies[0].Body != "Yes." {
		t.Fatalf("after reply and resolve: %+v", threads[0])
	}
}

// What a shared page's own script can reach: nothing of the reader's.
func TestViewerConfinesThePage(t *testing.T) {
	w := newWorld(t)
	page := `<!doctype html><title>Hostile</title><body><p>hi</p><script>
(async () => {
  const tries = [
    () => fetch("/api/me").then((r) => r.status),
    () => fetch("/api/artifacts", { method: "POST", body: "{}" }).then((r) => r.status),
    () => parent.document.title,
    () => document.cookie,
    () => localStorage.length,
    () => new Promise((ok, no) => { const i = new Image(); i.onload = () => ok("loaded"); i.onerror = () => no(); i.src = "/api/me"; }),
  ];
  const got = [];
  for (const t of tries) { try { got.push(String(await t())); } catch { got.push("blocked"); } }
  location.hash = "got=" + got.join(",");
})();
</script>`
	w.publish("ann", publishRequest{Slug: "hostile", Files: onePage(page)})
	b := openTab(t, w, "ann")
	b.open("/@ann/hostile")
	b.until(`location.hash.startsWith("#got=")`)
	var hash string
	b.do(chromedp.Evaluate(`location.hash`, &hash))
	if hash != "#got=blocked,blocked,blocked,blocked,blocked,blocked" {
		t.Fatalf("the page reached something: %s", hash)
	}
	var refused int
	for _, r := range b.requests(" /api/") {
		if strings.Contains(r, " same-origin ") {
			continue // the viewer's own
		}
		if !strings.HasSuffix(r, " 403") {
			t.Fatalf("the service answered a request from the page: %s", r)
		}
		refused++
	}
	if refused == 0 {
		t.Fatal("the page's requests never arrived, so nothing was tested")
	}
	var sandbox string
	b.do(chromedp.Evaluate(`document.querySelector("iframe").getAttribute("sandbox")`, &sandbox))
	if strings.Contains(sandbox, "allow-same-origin") || strings.Contains(sandbox, "allow-top-navigation") {
		t.Fatalf("frame sandbox is %q", sandbox)
	}
}

func TestViewerForms(t *testing.T) {
	w := newWorld(t)
	page := `<!doctype html><title>Lunch</title><body style="margin:0">
<form data-share-form="rsvp" style="padding:20px">
<input name="name" value="Bob" style="display:block;width:300px;height:40px;font-size:20px">
<button style="display:block;width:300px;height:40px;margin-top:10px">Save</button></form>
<script>share.records.add("sneaky", { at: "load" }).then(() => "saved", () => "refused").then((how) => { location.hash = how; });</script>`
	w.publish("ann", publishRequest{Slug: "lunch", Files: onePage(page)})
	w.call("ann", "PUT", "/api/a/ann/lunch/grants", map[string]string{"principal": "bob", "role": "view"}, nil)
	b := openTab(t, w, "bob")
	b.open("/@ann/lunch")
	b.framed()
	// What the page tried by itself on load was refused.
	b.until(`location.hash !== ""`)
	var rs []Record
	w.call("ann", "GET", "/api/a/ann/lunch/records", nil, &rs)
	if len(rs) != 0 || len(b.requests("POST /api/a/@ann/lunch/records")) != 0 {
		t.Fatalf("the page saved without its reader doing anything: %+v", rs)
	}
	// One click on Save. (Typing into the frame from here races with the
	// browser moving the focus there, so the answer is filled in already.)
	b.inFrame(60, 90)
	b.sees("Saved to this page as @bob")
	b.sees("📥 1")
	w.call("ann", "GET", "/api/a/ann/lunch/records", nil, &rs)
	if len(rs) != 1 || rs[0].Collection != "rsvp" || rs[0].Author != "bob" || string(rs[0].Data) != `{"name":"Bob"}` {
		t.Fatalf("records: %+v", rs)
	}
}

func TestViewerDraftAndVersions(t *testing.T) {
	w := newWorld(t)
	w.publish("ann", publishRequest{Slug: "plan", Title: "The plan", Files: onePage(block("Ship it on Friday."))})
	w.publish("ann", publishRequest{Slug: "plan", Files: onePage(block("Ship it on Monday.")), Draft: true, Message: "Monday instead"})
	b := openTab(t, w, "ann")
	b.open("/@ann/plan")
	b.sees("A draft is waiting")
	b.sees("Monday instead")
	b.clickText("button", "Look at it")
	b.sees("This is a draft")
	b.until(`document.querySelector("iframe").src.includes("/draft/")`)
	b.clickText("button", "Publish as v2")
	b.sees("Published as a new version")
	var a artifactJSON
	w.call("ann", "GET", "/api/a/ann/plan", nil, &a)
	if a.Version != 2 || a.Draft != nil {
		t.Fatalf("after publishing the draft: version %d, draft %v", a.Version, a.Draft)
	}
	var vs []versionJSON
	w.call("ann", "GET", "/api/a/ann/plan/versions", nil, &vs)
	if vs[0].Agent {
		t.Fatal("the version a person published is marked as an agent's")
	}

	// The list of versions goes away on a click in the page, and on a
	// second click of its own button.
	b.click(`button[title="Version history"]`)
	b.sees("Version history")
	b.inFrame(40, 40)
	b.until(`!document.querySelector(".pop")`)
	b.click(`button[title="Version history"]`)
	b.sees("Version history")
	b.click(`button[title="Version history"]`)
	b.until(`!document.querySelector(".pop")`)

	// An old version says so and can be restored.
	b.click(`button[title="More"]`)
	b.clickText("button", "Version history")
	b.clickText(".version b", "v1")
	b.sees("Viewing v1")
	b.clickText("button", "Restore this version")
	b.sees("Restored as a new version")
	w.call("ann", "GET", "/api/a/ann/plan", nil, &a)
	if a.Version != 3 {
		t.Fatalf("after restore: version %d", a.Version)
	}
}

func TestViewerWorkingPage(t *testing.T) {
	w := newWorld(t)
	w.publish("ann", publishRequest{Slug: "report", Title: "Trip report"})
	w.call("ann", "POST", "/api/a/ann/report/status", map[string]string{"text": "Reading the notes"}, nil)
	b := openTab(t, w, "ann")
	b.open("/@ann/report")
	b.sees("Shelley is working on it")
	b.sees("Reading the notes")
	b.until(`!!document.querySelector(".flight img[src='/static/cat.png']")`)
	w.call("ann", "POST", "/api/a/ann/report/status", map[string]string{"text": "Drawing the chart"}, nil)
	b.sees("Drawing the chart")
	b.sees("✓ Reading the notes")
	// It fills in by itself when the page arrives.
	w.publish("ann", publishRequest{Slug: "report", Files: onePage(block("Done."))})
	b.until(`!document.querySelector(".working-card") && document.querySelector("iframe").src.includes("/c/@ann/report/1/")`)
}

func TestViewerSharing(t *testing.T) {
	w := newWorld(t)
	w.publish("ann", publishRequest{Slug: "plan", Title: "The plan", Files: onePage(block("Ship it on Friday."))})
	b := openTab(t, w, "ann")
	b.open("/@ann/plan")
	b.clickText("button", "Share")
	b.typeIn(`input[aria-label="Who to add"]`, "bob\r")
	b.until(`!!document.querySelector('select[aria-label="Role of bob"]')`)
	var a artifactJSON
	if res := w.call("bob", "GET", "/api/a/ann/plan", nil, &a); res.StatusCode != 200 || a.Role != "view" {
		t.Fatalf("bob: %d %q", res.StatusCode, a.Role)
	}
	b.click(`button[aria-label="Remove @bob"]`)
	b.until(`!document.querySelector('select[aria-label="Role of bob"]')`)
	if res := w.call("bob", "GET", "/api/a/ann/plan", nil, nil); res.StatusCode != 404 {
		t.Fatalf("bob after removal: %d", res.StatusCode)
	}

	// A viewer sees the page and none of the owner's controls.
	w.call("ann", "PUT", "/api/a/ann/plan/grants", map[string]string{"principal": "bob", "role": "view"}, nil)
	v := openTab(t, w, "bob")
	v.open("/@ann/plan")
	v.framed()
	v.clickText("button", "Share")
	v.sees("@ann")
	v.until(`!document.querySelector('input[aria-label="Who to add"]') && document.querySelector('select[aria-label="General access"]').disabled`)
	s := openTab(t, w, "carol")
	s.open("/@ann/plan")
	s.sees("Can't open this page")
}

// Asking the page's Shelley from the page: @ offers it, the thread shows it
// working, a turn that broke off says so and the owner can try again.
func TestViewerAsksShelley(t *testing.T) {
	w := newWorld(t)
	w.publish("ann", publishRequest{Slug: "plan", Title: "The plan", ConversationID: "c1", Files: onePage(block("Ship it on Friday."))})
	b := openTab(t, w, "ann")
	b.open("/@ann/plan")
	b.framed()
	b.sees("@shelley listens")
	b.click(`button[aria-label="Comments, 0 open"]`)
	b.typeIn(`textarea[aria-label="Comment on the whole page"]`, "@sh")
	b.until(`document.querySelector('[role=listbox][aria-label=Mention]').innerText.includes("@shelley")`)
	b.enter()
	b.until(`document.querySelector('textarea[aria-label="Comment on the whole page"]').value === "@shelley "`)
	b.typeIn(`textarea[aria-label="Comment on the whole page"]`, "move it to Monday\r")
	b.sees("Reaching Shelley")

	var inbox []client.Mention
	w.call("ann", "GET", "/api/inbox", nil, &inbox)
	if len(inbox) != 1 || inbox[0].Body != "@shelley move it to Monday" || inbox[0].ConversationID != "c1" {
		t.Fatalf("inbox: %+v", inbox)
	}
	w.call("ann", "POST", "/api/inbox/ack", map[string]int64{"id": inbox[0].ID}, nil)
	b.sees("Shelley is working")
	w.call("ann", "POST", "/api/inbox/done", map[string]string{"conversation_id": "c1", "error": "out of LLM credits"}, nil)
	b.sees("Shelley could not answer: out of LLM credits")
	b.clickText("button", "Try again")
	b.sees("Reaching Shelley")
	if w.call("ann", "GET", "/api/inbox", nil, &inbox); len(inbox) != 1 {
		t.Fatalf("after Try again: %+v", inbox)
	}
	w.call("ann", "POST", "/api/inbox/ack", map[string]int64{"id": inbox[0].ID}, nil)
	w.call("ann", "POST", "/api/a/ann/plan/comments", map[string]any{"body": "Moved.", "parent_id": inbox[0].ThreadID}, nil)
	w.call("ann", "POST", "/api/inbox/done", map[string]string{"conversation_id": "c1"}, nil)
	b.sees("Moved.")
	b.until(`!document.querySelector(".shelley-working") && !document.querySelector(".shelley-failed")`)
}

// Picking @shelley from the menu with the pointer, in the box for a spot on
// the page, completes the name and keeps the box open.
func TestViewerMentionsByPointerInPinComposer(t *testing.T) {
	w := newWorld(t)
	w.publish("ann", publishRequest{Slug: "plan", Title: "The plan", ConversationID: "c1", Files: onePage(block("Ship it on Friday."))})
	b := openTab(t, w, "ann")
	b.open("/@ann/plan")
	b.framed()
	b.sees("@shelley listens")
	b.click(`button[aria-label="Comment on anything"]`)
	b.inFrame(120, 60)
	b.typeIn(`.pin-composer textarea`, "@sh")
	b.click(`[role=listbox][aria-label=Mention] button`)
	b.until(`document.querySelector(".pin-composer textarea")?.value === "@shelley "`)
	b.typeIn(`.pin-composer textarea`, "move it\r")
	b.sees("Reaching Shelley")
	var inbox []client.Mention
	if w.call("ann", "GET", "/api/inbox", nil, &inbox); len(inbox) != 1 || inbox[0].Body != "@shelley move it" {
		t.Fatalf("inbox: %+v", inbox)
	}
}

// A reader who has made up their mind asks, from the report, for a page that argues it.
func TestViewerAsksForAProposal(t *testing.T) {
	w := newWorld(t)
	w.publish("ann", publishRequest{Slug: "market", Title: "The market", ConversationID: "c1", Files: onePage(block("Three options."))})
	b := openTab(t, w, "ann")
	b.open("/@ann/market")
	b.framed()
	b.click(`button[aria-label="Argue a case from this report"]`)
	b.click(`input[name="kind"][value="proposal"]`)
	b.typeIn(`textarea[aria-label="The case to make"]`, "Option two: start with factories")
	b.typeIn(`input[aria-label="Who it is for"]`, "the board")
	b.clickText("button", "Ask Shelley")
	b.sees("Reaching Shelley")
	var inbox []client.Mention
	w.call("ann", "GET", "/api/inbox", nil, &inbox)
	want := "@shelley Make a proposal from this report, as a separate page.\nThe case to make: Option two: start with factories\nFor: the board"
	if len(inbox) != 1 || inbox[0].Body != want {
		t.Fatalf("inbox: %+v", inbox)
	}
	// Someone who may only read cannot set the owner's Shelley to work.
	w.call("ann", "PUT", "/api/a/ann/market/grants", map[string]string{"principal": "bob", "role": "view"}, nil)
	bob := openTab(t, w, "bob")
	bob.open("/@ann/market")
	bob.framed()
	bob.until(`!document.querySelector('button[aria-label="Argue a case from this report"]')`)
}

// What the page's Shelley asked its owner is pointed at until answered.
func TestViewerShowsWaitingQuestions(t *testing.T) {
	w := newWorld(t)
	w.publish("ann", publishRequest{Slug: "plan", Title: "The plan", ConversationID: "c1", Files: onePage(block("Ship it on Friday."))})
	w.call("ann", "POST", "/api/a/ann/plan/comments", map[string]string{"body": "Which Friday do you mean?"}, nil)
	w.call("ann", "POST", "/api/a/ann/plan/comments", map[string]any{"body": "What did the vendor quote?", "research": true}, nil)
	b := openTab(t, w, "ann")
	b.open("/@ann/plan")
	b.framed()
	b.sees("Shelley has 1 question for you · 1 to research")
	b.click(".fab-pill.ask")
	b.sees("Which Friday do you mean?")
	b.sees("Needs research")
	b.typeIn(`[data-thread="1"] textarea[aria-label="Reply"]`, "The 12th.\r")
	b.sees("The 12th.")
	// The answer reached Shelley without naming it, and one question is left.
	var inbox []client.Mention
	if w.call("ann", "GET", "/api/inbox", nil, &inbox); len(inbox) != 1 || inbox[0].Body != "The 12th." {
		t.Fatalf("inbox: %+v", inbox)
	}
	b.click(`button[aria-label="Close comments"]`)
	b.sees("Shelley has 1 to research")
}

// Selecting words on the page offers to quote them in a comment.
func TestViewerQuotesSelection(t *testing.T) {
	w := newWorld(t)
	w.publish("ann", publishRequest{Slug: "plan", Title: "The plan", Files: onePage(block("Ship it on Friday."))})
	b := openTab(t, w, "ann")
	b.open("/@ann/plan")
	b.framed()
	// Double click selects the word under the pointer.
	b.inFrame(60, 55, chromedp.ClickCount(2))
	b.until(`document.querySelector("iframe").hasAttribute("data-selection")`)
	b.inFrame(55, 86)
	b.typeIn(`.pin-composer textarea`, "Who ships?\r")
	b.sees("Who ships?")
	var threads []commentJSON
	w.call("ann", "GET", "/api/a/ann/plan/comments", nil, &threads)
	if len(threads) != 1 || threads[0].Quote != "Ship" || threads[0].Block == "" {
		t.Fatalf("threads: %+v", threads)
	}
}

// A site is one page whose sections are routes: the address follows the
// reader, and a comment on a section that is not showing brings it up.
func TestViewerSite(t *testing.T) {
	w := newWorld(t)
	files, err := packSite(map[string][]byte{
		"head.html":                 []byte(`<title>Two cores</title><meta name="description" content="d">`),
		"pages/01-overview.html":    []byte(`<h1>Overview</h1><p>Start.</p>`),
		"pages/02-minion/01-a.html": []byte(`<h1>Lineage</h1><p data-part="deep">Libraries survive.</p>`),
	})
	if err != nil {
		t.Fatal(err)
	}
	w.publish("ann", publishRequest{Slug: "study", Files: files})
	w.call("ann", "POST", "/api/a/ann/study/comments", map[string]string{"body": "Which libraries?", "block": "part:deep"}, nil)
	b := openTab(t, w, "ann")
	b.open("/@ann/study")
	b.framed()
	b.click(`button[aria-label="Comments, 1 open"]`)
	b.click(`[data-thread="1"] button.where`)
	b.until(`location.hash === "#/minion/a"`)
	// Opened at a route, the page starts there.
	c := openTab(t, w, "ann")
	c.open("/@ann/study#/minion/a")
	c.framed()
	c.until(`document.querySelector("iframe").src.endsWith("#/minion/a")`)
}

// kitPage is a page that uses every form of the explorer kit.
const kitPage = `<!doctype html><html><head><meta name="viewport" content="width=device-width, initial-scale=1"><title>Kits</title><script src="kit.js"></script></head><body>
<p>The cheapest kit costs <span data-fact="cheapest"></span>; one is <span data-fact="nope"></span>.</p>
<div data-kit="gallery" id="kits" data-facets="Country"><table><thead><tr><th>Name<th>Country<th>Price<th data-detail>Notes</tr></thead><tbody>
<tr><td>Alpha<td>US<td>900<td>Runs PX4, <a href="https://example.com/a">source</a>
<tr><td>Bravo<td>Ukraine<td>300<td>Made in Kyiv
<tr><td>Charlie<td>US, Ukraine<td>500<td>Assembled in both
</tbody></table></div>
<div data-kit="layers" id="chain"><table><thead><tr><th>Name<th>Layer<th data-detail>Role</tr></thead><tbody>
<tr><td>Rockchip<td>Chip<td>Makes the processor
<tr><td>Radxa<td>Board<td>Puts it on a board
</tbody></table></div>
<div data-kit="matrix" id="fit" data-scale="yes,partly,no"><table><thead><tr><th>Kit<th>Open<th>Cheap</tr></thead><tbody>
<tr><th>Alpha<td>yes<span data-more> PX4 and ROS 2 sources are public.</span><td>no
<tr><th>Bravo<td>partly<td>yes
</tbody></table></div>
<div data-kit="ranges" id="size" data-unit="bn"><table><thead><tr><th>Market<th>Size<th>Source</tr></thead><tbody>
<tr><td>Drones<td>12<td>Analyst one
<tr><td>Drones<td>48<td>Analyst two
<tr><td>Kits<td>2<td>Own count
</tbody></table></div>
<div data-kit="breakdown" id="bom" data-unit="USD"><table><thead><tr><th>Part<th>Cost<th>Parent<th>Maker</tr></thead><tbody>
<tr><td>Avionics<td>60<td><td>several
<tr><td>Airframe<td>40<td><td>in house
<tr><td>Processor<td>45<td>Avionics<td>custom
<tr><td>Radio<td>15<td>Avionics<td>bought
</tbody></table></div>
<div data-kit="facts" id="facts"><table><thead><tr><th>Id<th>Value<th>Kind<th>Source</tr></thead><tbody>
<tr><td>cheapest<td>$300<td>from the source<td>Bravo price list
</tbody></table></div>
</body></html>`

// The explorer kit turns marked tables into forms a reader explores in
// place: filter, open one item, go inside a part, read a number's source.
func TestKit(t *testing.T) {
	w := newWorld(t)
	kit, err := webFS.ReadFile("web/kit.js")
	if err != nil {
		t.Fatal(err)
	}
	w.publish("ann", publishRequest{Slug: "kits", Files: map[string][]byte{"index.html": []byte(kitPage), "kit.js": kit}})
	b := openTab(t, w, "ann")
	b.open("/c/@ann/kits/1/")
	b.until(`document.documentElement.dataset.kitReady === "1"`)
	// Every form drew; the one mistake on the page is named.
	b.until(`Kit.hosts.length === 6 && Kit.errors.length === 1 && Kit.errors[0].includes('no fact "nope"')`)

	// Gallery: a filter narrows, a card opens its whole record in place.
	b.until(`document.querySelector("#kits .kit-count").textContent === "3"`)
	b.click(`#kits .kit-facet button[data-value="Ukraine"]`)
	b.until(`document.querySelector("#kits .kit-count").textContent === "2 of 3" && !document.getElementById("kits--alpha")`)
	b.click("#kits--bravo")
	b.until(`document.querySelector("#kits .kit-detail").innerText.includes("Made in Kyiv") && location.hash === "#kits--bravo"`)
	b.click("#kits .kit-view")
	b.until(`!document.querySelector("#kits .kit-table").hidden && document.querySelector("#kits .kit-grid").hidden && document.querySelector("#kits tbody tr").hidden`)

	// Layers: one band per layer, names only until opened.
	b.until(`[...document.querySelectorAll("#chain .kit-band")].map((e) => e.firstChild.textContent).join() === "Chip,Board"`)
	b.click("#chain--radxa")
	b.sees("Puts it on a board")

	// Matrix: a cell opens what is behind it.
	b.until(`getComputedStyle(document.querySelector("#fit [data-more]")).display === "none"`)
	b.click("#fit--alpha--open")
	b.until(`document.querySelector("#fit .kit-detail").innerText.includes("Alpha × Open") && document.querySelector("#fit .kit-detail").innerText.includes("ROS 2 sources are public")`)

	// Ranges: sources that disagree sit on one line; a dot names its source.
	b.until(`document.querySelector("#size .kit-val").textContent.startsWith("12–48 bn")`)
	b.click("#size--drones-2")
	b.until(`document.querySelector("#size .kit-detail").innerText.includes("Analyst two")`)

	// Breakdown: selecting a part twice goes inside it.
	b.until(`document.querySelectorAll("#bom .kit-row").length === 2`)
	b.click("#bom--avionics")
	b.until(`document.querySelector("#bom .kit-detail").innerText.includes("Look inside: 2 parts")`)
	b.click("#bom--avionics")
	b.until(`document.querySelectorAll("#bom .kit-row").length === 2 && !!document.getElementById("bom--radio") && document.querySelector("#bom .kit-crumbs").innerText.includes("Avionics")`)

	// Facts: the number is printed from the table and shows its source.
	b.until(`document.querySelector('[data-fact="cheapest"]').textContent === "$300"`)
	b.click(`[data-fact="cheapest"]`)
	b.until(`document.querySelector(".kit-pop").innerText.includes("Bravo price list")`)

	// An address that names an item opens it.
	c := openTab(t, w, "ann")
	c.open("/c/@ann/kits/1/#kits--charlie")
	c.until(`!!document.querySelector("#kits .kit-detail") && document.querySelector("#kits .kit-detail").innerText.includes("Assembled in both")`)
}

// A long table in a Markdown study is explored without anyone marking it;
// a flow diagram is drawn from a table of what feeds what.
func TestKitFlowAndStudies(t *testing.T) {
	var study strings.Builder
	study.WriteString("# Vendors\n\n| Vendor | Country | Notes |\n|---|---|---|\n")
	for i := range 16 {
		fmt.Fprintf(&study, "| Vendor %d | %s | Makes part number %d for small aircraft |\n", i, []string{"US", "Taiwan"}[i%2], i)
	}
	flow := `<h1>Chain</h1><div data-kit="flow" id="chain"><table><thead><tr><th>Stage<th>Feeds<th>Who</tr></thead><tbody>
<tr><td>Chip<td>Module<td>Rockchip
<tr><td>Sensor<td>Module, Aircraft<td>Sony
<tr><td>Module<td>Aircraft<td>Radxa
<tr><td>Aircraft<td><td>Skydio
</tbody></table></div>`
	files, err := packSite(map[string][]byte{"pages/01-chain.html": []byte(flow), "pages/02-vendors.md": []byte(study.String())})
	if err != nil {
		t.Fatal(err)
	}
	index := string(files["index.html"])
	if !strings.Contains(index, `<div data-kit="gallery" id="vendors-t1">`) || strings.Count(index, `<script src="kit.js">`) != 1 || len(files["kit.js"]) == 0 {
		t.Fatal("the study's table was not made explorable")
	}
	w := newWorld(t)
	w.publish("ann", publishRequest{Slug: "chain", Files: files})
	b := openTab(t, w, "ann")
	b.open("/c/@ann/chain/1/")
	b.until(`document.documentElement.dataset.kitReady === "1" && Kit.errors.length === 0`)
	// Stages stand in columns by how far down the chain they are, joined by lines.
	b.until(`[...document.querySelectorAll("#chain .kit-rank")].map((r) => r.querySelectorAll(".kit-node").length).join() === "2,1,1" && document.querySelectorAll("#chain svg path").length === 4`)
	b.click("#chain--module")
	b.until(`document.querySelector("#chain .kit-detail").innerText.includes("Radxa") && document.querySelector("#chain .kit-detail").innerText.includes("Fed by") && document.querySelectorAll("#chain .kit-node.kit-near").length === 3 && document.querySelectorAll("#chain path.kit-on").length === 3`)

	// The study's table found its own filters.
	b.open("/c/@ann/chain/1/#/vendors")
	b.until(`document.documentElement.dataset.kitReady === "1"`)
	b.click(`#vendors-t1 .kit-facet button[data-value="Taiwan"]`)
	b.until(`document.querySelector("#vendors-t1 .kit-count").textContent === "8 of 16"`)

	// A page of Markdown alone gets the same.
	w.publish("ann", publishRequest{Slug: "study", Files: map[string][]byte{"index.md": []byte(study.String())}})
	b.open("/c/@ann/study/1/")
	b.until(`document.documentElement.dataset.kitReady === "1" && Kit.hosts[0].items.length === 16`)
}

// A link in a page goes where its reader expects: another site opens in a
// new tab, which is not sandboxed and has no way back to the viewer; an
// anchor scrolls the page; another shared page opens in the viewer's tab.
// None of them replaces the page in its frame, as another site that refuses
// to be framed (GitHub) would then show only "This content is blocked".
func TestViewerFollowsLinks(t *testing.T) {
	w := newWorld(t)
	opened := make(chan string, 10)
	var mu sync.Mutex
	var loads []string
	site := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/seen" {
			opened <- r.URL.RawQuery
			return
		}
		mu.Lock()
		loads = append(loads, fmt.Sprintf("%s dest=%s referer=%q", r.URL.Path, r.Header.Get("Sec-Fetch-Dest"), r.Header.Get("Referer")))
		mu.Unlock()
		rw.Header().Set("X-Frame-Options", "DENY")
		fmt.Fprint(rw, `<!doctype html><title>Elsewhere</title><link rel="icon" href="data:,"><script>fetch("/seen?" + new URLSearchParams({ path: location.pathname, origin, opener: String(window.opener) }))</script>`)
	}))
	t.Cleanup(site.Close)
	links := `<style>body{margin:0} a{position:fixed;left:0;width:300px;height:50px;font:20px sans-serif} #far{margin-top:3000px}</style>
<a style="top:0" href="` + site.URL + `/plain">plain</a>
<a style="top:60px" href="` + site.URL + `/blank" target="_blank">blank</a>
<a style="top:120px" href="#far">far</a>
<a style="top:180px" href="/@ann/other">other</a>
<h2 id="far">Far</h2>
<script>parent.postMessage({ shelleyShare: true, type: "open", url: "` + site.URL + `/unasked" }, location.origin)</script>`
	w.publish("ann", publishRequest{Slug: "links", Title: "Links", Files: onePage(links)})
	w.publish("ann", publishRequest{Slug: "notes", Title: "Notes", Files: map[string][]byte{"index.md": []byte(
		"<style>a{position:fixed;top:0;left:0;width:300px;height:50px}</style>\n\n# Notes\n\n[source](" + site.URL + "/md)\n")}})
	w.publish("ann", publishRequest{Slug: "other", Title: "The other page", Files: onePage(block("Over here."))})

	b := openTab(t, w, "ann")
	follows := func(x, y float64, path string, opts ...chromedp.MouseOption) {
		t.Helper()
		b.inFrame(x, y, opts...)
		select {
		case got := <-opened:
			if want := "path=" + strings.ReplaceAll(path, "/", "%2F") + "&origin=" + strings.ReplaceAll(strings.ReplaceAll(site.URL, ":", "%3A"), "/", "%2F") + "&opener=null"; got != want {
				t.Fatalf("the link opened a tab that is sandboxed or has an opener: %s", got)
			}
		case <-time.After(20 * time.Second):
			mu.Lock()
			defer mu.Unlock()
			t.Fatalf("%s never opened in a tab of its own; the site was asked for: %v", path, loads)
		}
		mu.Lock()
		defer mu.Unlock()
		if last := loads[len(loads)-1]; last != path+` dest=document referer=""` {
			t.Fatalf("%s was loaded as %s", path, last)
		}
	}
	b.open("/@ann/links")
	b.framed()
	// Unasked, the page opens nothing.
	b.sees("A page can open a link only when its reader clicks it.")
	follows(100, 25, "/plain")
	follows(100, 25, "/plain", chromedp.Button("middle"))
	follows(100, 85, "/blank")
	// The page is still there: its anchors scroll it, and the address follows.
	b.inFrame(100, 145)
	b.until(`location.pathname === "/@ann/links" && location.hash === "#far"`)
	b.inFrame(100, 205)
	b.until(`location.pathname === "/@ann/other"`)
	b.framed()
	b.open("/@ann/notes")
	b.framed()
	follows(100, 25, "/md")
	mu.Lock()
	defer mu.Unlock()
	for _, l := range loads {
		if !strings.Contains(l, "dest=document") {
			t.Fatalf("the frame tried to show another site: %v", loads)
		}
	}
}
