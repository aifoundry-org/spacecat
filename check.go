package spacecat

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"maps"
	"mime"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	cdpage "github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

// browserPath finds a Chrome to drive: $SPACECAT_BROWSER, or one on PATH.
func browserPath() string {
	if p := os.Getenv("SPACECAT_BROWSER"); p != "" {
		return p
	}
	for _, name := range []string{"headless-shell", "chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "chrome"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

// writeKit puts the explorer kit beside a page, which then loads it as
// kit.js: the page keeps working when opened from disk.
func writeKit(out io.Writer, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: spacecat kit DIR")
	}
	data, err := webFS.ReadFile("web/kit.js")
	if err != nil {
		return err
	}
	name := filepath.Join(args[0], "kit.js")
	if err := os.WriteFile(name, data, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(out, "Wrote %s. Load it in the page with <script src=\"kit.js\"></script> and mark tables as `spacecat guide explore` says.\n", name)
	return nil
}

// checkEarly runs before the page's own scripts and keeps what goes wrong.
const checkEarly = `window.__errs = [];
addEventListener("error", (e) => {
  if (e instanceof ErrorEvent) { if (!/ResizeObserver loop/.test(e.message)) __errs.push(e.message + (e.lineno ? " (line " + e.lineno + ")" : "")); }
  else { const x = e.target || {}; if (x.tagName !== "IMG") __errs.push("did not load: " + ((x.getAttribute && (x.getAttribute("src") || x.getAttribute("href"))) || x.tagName)); }
}, true);
addEventListener("unhandledrejection", (e) => __errs.push("unhandled rejection: " + e.reason));
{ const ce = console.error; console.error = function (...a) { const m = a.map(String).join(" ").slice(0, 200); if (!m.startsWith("kit: ")) __errs.push(m); return ce.apply(this, a); }; }`

// checkProbe looks the loaded page over and tries every item of every
// explorer, as a reader would.
const checkProbe = `(async () => {
  await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
  const o = { errs: __errs, sw: document.documentElement.scrollWidth, iw: innerWidth, height: document.documentElement.scrollHeight };
  const name = (e) => e.tagName.toLowerCase() + (e.id ? "#" + e.id : "") + (typeof e.className === "string" && e.className ? "." + e.className.trim().split(/\s+/)[0] : "");
  const shown = (e) => e.getClientRects().length > 0 && getComputedStyle(e).visibility !== "hidden";
  o.wide = o.sw > o.iw ? [...document.querySelectorAll("body *")].filter((e) => shown(e) && e.getBoundingClientRect().right > o.iw + 1 && !e.closest("[style*=overflow],.kit-table,pre")).slice(0, 3).map(name) : [];
  const ids = new Set([...document.querySelectorAll("[id]")].map((e) => e.id));
  o.anchors = [...new Set([...document.querySelectorAll('a[href^="#"]')].map((a) => decodeURIComponent(a.getAttribute("href").slice(1))).filter((h) => h && !h.startsWith("/") && !ids.has(h)))].slice(0, 8);
  o.images = [...document.querySelectorAll("img")].filter((i) => !(i.complete && i.naturalWidth > 0)).map((i) => i.getAttribute("src")).slice(0, 8);
  const small = [...document.querySelectorAll("body *")].filter((e) => shown(e) && [...e.childNodes].some((n) => n.nodeType === 3 && n.textContent.trim().length > 2) && parseFloat(getComputedStyle(e).fontSize) < 11.95);
  o.small = small.length; o.smallEg = small.slice(0, 2).map((e) => e.textContent.trim().slice(0, 30));
  o.tables = [...document.querySelectorAll("table")].filter((t) => !t.closest("[data-kit]") && t.tBodies[0] && t.tBodies[0].rows.length > 15).map((t) => t.tBodies[0].rows.length);
  o.kit = { hosts: 0, items: 0, stuck: [], errors: [], facts: document.querySelectorAll(".kit-fact").length, marked: document.querySelectorAll("[data-kit]").length };
  if (window.Kit) {
    o.kit.errors = Kit.errors;
    const was = location.href;
    for (const h of Kit.hosts) {
      if (!h.items.length) continue;
      o.kit.hosts++;
      for (const id of h.items) {
        o.kit.items++;
        h.open(id);
        const host = document.getElementById(h.id);
        if (!host.querySelector(".kit-detail") || !host.querySelector(".kit-detail").innerText.trim()) o.kit.stuck.push(id);
      }
      h.open("");
    }
    history.replaceState(null, "", was);
  } else if (o.kit.marked) o.kit.errors = ["the page marks tables with data-kit but kit.js did not load: run spacecat kit DIR and add <script src=\"kit.js\"></script>"];
  return o;
})()`

type checkResult struct {
	Errs    []string `json:"errs"`
	SW      int      `json:"sw"`
	IW      int      `json:"iw"`
	Height  int      `json:"height"`
	Wide    []string `json:"wide"`
	Anchors []string `json:"anchors"`
	Images  []string `json:"images"`
	Small   int      `json:"small"`
	SmallEg []string `json:"smallEg"`
	Tables  []int    `json:"tables"`
	Kit     struct {
		Hosts  int      `json:"hosts"`
		Items  int      `json:"items"`
		Facts  int      `json:"facts"`
		Stuck  []string `json:"stuck"`
		Errors []string `json:"errors"`
	} `json:"kit"`
}

// problems are what must be fixed before publishing; notes are worth a look.
func (r checkResult) report() (problems, notes []string) {
	for _, e := range r.Errs {
		problems = append(problems, "script error: "+e)
	}
	if r.SW > r.IW {
		problems = append(problems, fmt.Sprintf("the page scrolls sideways (%d px of content in %d): %s", r.SW, r.IW, strings.Join(r.Wide, ", ")))
	}
	for _, a := range r.Anchors {
		problems = append(problems, "a link goes to #"+a+", which is not on the page")
	}
	for _, i := range r.Images {
		problems = append(problems, "a picture did not load: "+i)
	}
	for _, e := range r.Kit.Errors {
		problems = append(problems, "kit: "+e)
	}
	if len(r.Kit.Stuck) > 0 {
		problems = append(problems, fmt.Sprintf("%d explorer items open to nothing, e.g. #%s", len(r.Kit.Stuck), r.Kit.Stuck[0]))
	}
	if r.Small > 0 {
		notes = append(notes, fmt.Sprintf("%d pieces of text under 12 px, e.g. %q", r.Small, r.SmallEg))
	}
	for _, n := range r.Tables {
		notes = append(notes, fmt.Sprintf("a plain table of %d rows: past 15 a reader stops reading and starts searching; give it a form to explore (`spacecat guide explore`)", n))
	}
	return problems, notes
}

// runCheck opens a page as a publish would serve it, at a laptop's width
// and a phone's, and reports what a careful look would find.
func runCheck(ctx context.Context, out io.Writer, args []string) error {
	var src, shots string
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "-shots" && i+1 < len(args):
			i++
			shots = args[i]
		case src == "" && !strings.HasPrefix(args[i], "-"):
			src = args[i]
		default:
			return fmt.Errorf("usage: spacecat check FILE|DIR [-shots DIR]")
		}
	}
	if src == "" {
		return fmt.Errorf("usage: spacecat check FILE|DIR [-shots DIR]")
	}
	bctx, cancel, err := browse(ctx, "check")
	if err != nil {
		return err
	}
	defer cancel()
	addr, stop, err := servePage("check", src)
	if err != nil {
		return err
	}
	defer stop()
	if shots == "" {
		if shots, err = os.MkdirTemp("", "spacecat-check-"); err != nil {
			return err
		}
	} else if err := os.MkdirAll(shots, 0o755); err != nil {
		return err
	}

	if err := chromedp.Run(bctx, chromedp.ActionFunc(func(ctx context.Context) error {
		_, err := cdpage.AddScriptToEvaluateOnNewDocument(checkEarly).Do(ctx)
		return err
	})); err != nil {
		return err
	}
	start, bad := time.Now(), 0
	for _, width := range []int64{1280, 390} {
		var res checkResult
		var shot []byte
		emulate := chromedp.EmulateViewport(width, 800)
		if width < 600 {
			emulate = chromedp.EmulateViewport(width, 844, chromedp.EmulateMobile)
		}
		err := chromedp.Run(bctx,
			emulate,
			chromedp.Navigate(addr),
			chromedp.Evaluate(checkProbe, &res, func(p *runtime.EvaluateParams) *runtime.EvaluateParams { return p.WithAwaitPromise(true) }),
			chromedp.FullScreenshot(&shot, 100),
		)
		if err != nil {
			return fmt.Errorf("at %d px: %w", width, err)
		}
		names, err := cutShot(shot, shots, width)
		if err != nil {
			return err
		}
		problems, notes := res.report()
		verdict := "ok"
		if len(problems) > 0 {
			verdict = fmt.Sprintf("%d to fix", len(problems))
			bad += len(problems)
		}
		fmt.Fprintf(out, "%d px: %s (the page is %d px tall)\n", width, verdict, res.Height)
		for _, p := range problems {
			fmt.Fprintf(out, "  ✗ %s\n", p)
		}
		for _, n := range notes {
			fmt.Fprintf(out, "  ! %s\n", n)
		}
		if res.Kit.Hosts > 0 && len(res.Kit.Stuck) == 0 {
			fmt.Fprintf(out, "  %d explorers, %d items, each opens\n", res.Kit.Hosts, res.Kit.Items)
		}
		if res.Kit.Facts > 0 {
			fmt.Fprintf(out, "  %d %s printed from the facts table\n", res.Kit.Facts, plural(res.Kit.Facts, "number"))
		}
		fmt.Fprintf(out, "  look at: %s\n", strings.Join(names, " "))
	}
	fmt.Fprintf(out, "checked in %.1f s\n", time.Since(start).Seconds())
	if bad > 0 {
		return fmt.Errorf("%d to fix before publishing", bad)
	}
	return nil
}

// servePage serves a page's files as a publish would, on a port of its own,
// and returns its address.
func servePage(cmd, src string) (string, func(), error) {
	files, err := readPage(src)
	if err != nil {
		return "", nil, err
	}
	first := entry(slices.Collect(maps.Keys(files)))
	if !strings.HasSuffix(first, ".html") {
		return "", nil, fmt.Errorf("%s looks at HTML pages; %s opens with %q", cmd, src, first)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" {
			name = first
		}
		data, ok := files[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", mime.TypeByExtension(path.Ext(name)))
		w.Write(data)
	})}
	go srv.Serve(ln)
	return "http://" + ln.Addr().String() + "/", func() { srv.Close() }, nil
}

// browse starts a Chrome to drive, given two minutes to do its work.
func browse(ctx context.Context, cmd string) (context.Context, context.CancelFunc, error) {
	browser := browserPath()
	if browser == "" {
		return nil, nil, fmt.Errorf("no browser to %s with: install Chrome or set SPACECAT_BROWSER", cmd)
	}
	opts := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(browser), chromedp.NoSandbox)
	actx, cancelAlloc := chromedp.NewExecAllocator(ctx, opts...)
	bctx, cancelBrowser := chromedp.NewContext(actx)
	bctx, cancelTime := context.WithTimeout(bctx, 2*time.Minute)
	return bctx, func() { cancelTime(); cancelBrowser(); cancelAlloc() }, nil
}

func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

// cutShot saves a full-page screenshot in pieces short enough to look at.
func cutShot(shot []byte, dir string, width int64) ([]string, error) {
	img, err := png.Decode(bytes.NewReader(shot))
	if err != nil {
		return nil, err
	}
	sub, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !ok {
		return nil, errors.New("screenshot cannot be cut")
	}
	const piece = 1400
	var names []string
	b := img.Bounds()
	for y, n := b.Min.Y, 1; y < b.Max.Y && n <= 40; y, n = y+piece, n+1 {
		name := filepath.Join(dir, fmt.Sprintf("%d-%d.png", width, n))
		f, err := os.Create(name)
		if err != nil {
			return nil, err
		}
		err = png.Encode(f, sub.SubImage(image.Rect(b.Min.X, y, b.Max.X, min(y+piece, b.Max.Y))))
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, nil
}
