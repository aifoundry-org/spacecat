package spacecat

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/chromedp/cdproto/emulation"
	cdpage "github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

// Paper: US Letter with margins of 0.6 in, and a scale that lays the page
// out at 960 CSS px, a laptop's width, so it keeps the layout it was
// designed with. Its 17 px text prints at about 9 pt.
const (
	pdfWidth  = 960
	pdfMargin = 0.6
	pdfScale  = (8.5 - 2*pdfMargin) * 96 / pdfWidth
	// pdfHeight is the paper's less its margins, (11-2*pdfMargin-0.1)*96/pdfScale:
	// the reader's window is a page.
	pdfHeight = 1275
)

// pdfPrepare runs in the loaded page and makes a document of it: a site's
// sections one after another behind a contents page, its links between
// sections links within the document, explorers their tables, everything
// folded open and nothing wider than the paper.
const pdfPrepare = `(async () => {
  await document.fonts.ready;
  const $$ = (s, r = document) => [...r.querySelectorAll(s)];
  for (const i of $$("img[loading=lazy]")) i.loading = "eager";
  await Promise.all($$("img").map((i) => i.complete || new Promise((r) => { i.onload = i.onerror = r; })));
  const el = (tag, attrs, ...kids) => { const e = document.createElement(tag); for (const [k, v] of Object.entries(attrs)) e.setAttribute(k, v); e.append(...kids); return e; };
  const o = { sections: 0, explorers: 0, inside: 0, out: 0, shrunk: [], anchors: [], files: [], tailnet: [] };
  const nav = document.querySelector(".site-nav");
  if (nav) {
    const sid = (route) => "s-" + route.replace(/[^a-z0-9]+/gi, "-");
    const contents = el("section", { class: "pdf-contents" }, el("h1", {}, nav.querySelector("strong").textContent));
    for (const n of nav.children) {
      if (n.tagName === "B") contents.append(el("p", {}, n.textContent));
      if (n.tagName === "A") contents.append(el("a", { href: "#" + sid(n.getAttribute("href").slice(2)) }, n.textContent));
    }
    for (const s of $$(".site-page")) { s.hidden = false; s.id = sid(s.dataset.route); o.sections++; }
    $$(".site-nav, .site-menu, .site-step").forEach((e) => e.remove());
    for (const a of $$('a[href^="#/"]')) a.setAttribute("href", "#" + sid(a.getAttribute("href").slice(2)));
    document.querySelector(".site-main").prepend(contents);
  }
  document.head.append(el("style", {}, PDF_CSS));
  // Paper cannot be explored: an explorer prints as its table, and a link
  // to one of its items lands on the item's row.
  for (const h of window.Kit ? Kit.hosts : []) {
    const host = document.getElementById(h.id), wrap = host.querySelector(".kit-table");
    for (const e of host.querySelectorAll('[class*="kit-"]')) if (!wrap.contains(e) && !e.contains(wrap)) e.remove();
    wrap.hidden = false;
    for (const th of wrap.querySelectorAll("th[role=button]")) { th.removeAttribute("role"); th.removeAttribute("tabindex"); }
    const rows = wrap.querySelector("tbody").rows;
    if (h.items.length === rows.length) h.items.forEach((id, i) => { if (!document.getElementById(id)) rows[i].id = id; });
    o.explorers++;
  }
  $$("details").forEach((d) => (d.open = true));
  document.activeElement.blur();
  for (const e of $$("body *")) {
    const s = getComputedStyle(e);
    // What is fixed to the screen is the screen's: a menu, a counter.
    if (s.position === "fixed") e.style.display = "none";
    if (s.position === "sticky") e.style.position = "static";
    if (/auto|scroll/.test(s.overflowY) && e.scrollHeight > e.clientHeight + 1) Object.assign(e.style, { height: "auto", maxHeight: "none", overflowY: "visible" });
  }
  // Paper does not scroll sideways: what is wider than its box is shrunk
  // to fit, or Chrome would shrink every page.
  const W = document.documentElement.clientWidth;
  const name = (e) => {
    const s = e.closest(".site-page"), h = s && s.querySelector("h1");
    return "a " + e.tagName.toLowerCase() + (e.id ? "#" + e.id : "") + (h ? " in " + JSON.stringify(h.textContent.trim()) : "");
  };
  for (let round = 0; round < 4; round++) {
    const done = [];
    for (const e of $$("body *")) {
      if (!e.getClientRects().length || e.closest("svg") || done.some((d) => d.contains(e))) continue;
      const r = e.getBoundingClientRect(), p = e.parentElement.getBoundingClientRect();
      let fit = 1;
      if (/auto|scroll/.test(getComputedStyle(e).overflowX) && e.scrollWidth > e.clientWidth + 1) fit = e.clientWidth / e.scrollWidth;
      else if (r.right > W + 1 && p.right <= W + 1) fit = (W - r.left) / r.width;
      if (fit >= 1) continue;
      const z = (parseFloat(e.style.zoom) || 1) * fit * 0.99;
      e.style.zoom = z; done.push(e);
      const seen = o.shrunk.find((x) => x.e === e);
      if (seen) seen.z = z; else o.shrunk.push({ e, name: name(e), z });
    }
    if (!done.length) break;
  }
  o.shrunk = o.shrunk.map((x) => ({ name: x.name, z: x.z }));
  o.wide = document.documentElement.scrollWidth > W + 1;
  const ids = new Set($$("[id]").map((e) => e.id));
  for (const a of $$("a[href]")) {
    const h = a.getAttribute("href");
    if (h.startsWith("#")) {
      if (ids.has(decodeURIComponent(h.slice(1)))) o.inside++;
      else { if (h.length > 1) o.anchors.push(h); a.removeAttribute("href"); }
    } else if (/^(https?|mailto|tel):/i.test(h)) {
      o.out++;
      if (/\.ts\.net$/i.test(a.hostname)) o.tailnet.push(a.hostname);
    } else {
      // The page's own files are not in the PDF, so the link would lead
      // to this machine. Such links, and those to nowhere, stay as text.
      o.files.push(h); a.removeAttribute("href");
    }
  }
  return o;
})()`

// pdfCSS starts each site section on a new page and keeps headings with
// what follows them.
const pdfCSS = `body{background:#fff}
.site-main{margin:0;padding:0}
.site-page{break-before:page}
.pdf-contents{columns:2;column-gap:48px}
.pdf-contents h1{column-span:all}
.pdf-contents a{display:block;padding:3px 0;break-inside:avoid}
.pdf-contents p{margin:1.2em 0 .3em;font-size:.8rem;letter-spacing:.06em;text-transform:uppercase;color:#6b6861;break-after:avoid}
h1,h2,h3,h4,h5,h6{break-after:avoid}
figure,img,svg,pre,blockquote,tr,li{break-inside:avoid}
pre{white-space:pre-wrap}
.kit-table{overflow:visible}`

// The footer: the page's title and the page number, in the margin.
const pdfFooter = `<div style="box-sizing:border-box;width:100%;padding:0 0.6in;display:flex;justify-content:space-between;font:8px system-ui,sans-serif;color:#6b6861"><span class="title"></span><span><span class="pageNumber"></span> / <span class="totalPages"></span></span></div>`

type pdfResult struct {
	Sections  int      `json:"sections"`
	Explorers int      `json:"explorers"`
	Inside    int      `json:"inside"`
	Out       int      `json:"out"`
	Anchors   []string `json:"anchors"`
	Files     []string `json:"files"`
	Tailnet   []string `json:"tailnet"`
	Wide      bool     `json:"wide"`
	Shrunk    []struct {
		Name string  `json:"name"`
		Z    float64 `json:"z"`
	} `json:"shrunk"`
}

// notes say what the PDF lost or changed, for the author to look at.
func (r pdfResult) notes() []string {
	var n []string
	for _, s := range r.Shrunk {
		if s.Z < 0.8 {
			n = append(n, fmt.Sprintf("%s was wider than the paper and was shrunk to %.0f%%: fewer columns would read better", s.Name, s.Z*100))
		}
	}
	if r.Wide {
		n = append(n, "the page is still wider than the paper, so every page is printed smaller")
	}
	for _, a := range r.Anchors {
		n = append(n, "a link to "+a+", which is not in the document, is text now")
	}
	for _, f := range r.Files {
		n = append(n, "a link to "+f+", one of the page's files, is text now: the PDF does not carry the files")
	}
	if len(r.Tailnet) > 0 {
		n = append(n, fmt.Sprintf("%d %s to a tailnet address (%s): a reader off the tailnet cannot open %s", len(r.Tailnet), plural(len(r.Tailnet), "link goes"), r.Tailnet[0], map[bool]string{true: "it", false: "them"}[len(r.Tailnet) == 1]))
	}
	return n
}

var pdfPage = regexp.MustCompile(`/Type\s*/Page[^s]`)

// runPDF prints a page, or a site, to one PDF for a reader who wants a
// document: its text is text, its links work, its headings are bookmarks.
func runPDF(ctx context.Context, out io.Writer, args []string) error {
	var src, dst string
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "-o" && i+1 < len(args):
			i++
			dst = args[i]
		case src == "" && !strings.HasPrefix(args[i], "-"):
			src = args[i]
		default:
			return fmt.Errorf("usage: spacecat pdf FILE|DIR [-o FILE.pdf]")
		}
	}
	if src == "" {
		return fmt.Errorf("usage: spacecat pdf FILE|DIR [-o FILE.pdf]")
	}
	if dst == "" {
		abs, err := filepath.Abs(src)
		if err != nil {
			return err
		}
		dst = strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs)) + ".pdf"
	}
	bctx, cancel, err := browse(ctx, "print")
	if err != nil {
		return err
	}
	defer cancel()
	addr, stop, err := servePage("pdf", src)
	if err != nil {
		return err
	}
	defer stop()
	var res pdfResult
	var data []byte
	css, _ := json.Marshal(pdfCSS)
	prepare := strings.Replace(pdfPrepare, "PDF_CSS", string(css), 1)
	err = chromedp.Run(bctx,
		chromedp.EmulateViewport(pdfWidth, pdfHeight),
		emulation.SetEmulatedMedia().WithMedia("print"),
		chromedp.Navigate(addr),
		chromedp.Evaluate(prepare, &res, func(p *runtime.EvaluateParams) *runtime.EvaluateParams { return p.WithAwaitPromise(true) }),
		chromedp.ActionFunc(func(ctx context.Context) (err error) {
			data, _, err = cdpage.PrintToPDF().
				WithPaperWidth(8.5).WithPaperHeight(11).WithScale(pdfScale).
				WithMarginTop(pdfMargin).WithMarginBottom(pdfMargin + 0.1).WithMarginLeft(pdfMargin).WithMarginRight(pdfMargin).
				WithPrintBackground(true).WithDisplayHeaderFooter(true).
				WithHeaderTemplate("<span></span>").WithFooterTemplate(pdfFooter).
				WithGenerateTaggedPDF(true).WithGenerateDocumentOutline(true).
				Do(ctx)
			return err
		}),
	)
	if err != nil {
		return err
	}
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		return err
	}
	pages := len(pdfPage.FindAll(data, -1))
	fmt.Fprintf(out, "Wrote %s: %d %s, %.1f MB\n", dst, pages, plural(pages, "page"), float64(len(data))/1e6)
	if res.Sections > 0 {
		fmt.Fprintf(out, "  a contents page, then %d sections, each from a new page\n", res.Sections)
	}
	if res.Explorers > 0 {
		fmt.Fprintf(out, "  explorers printed as their tables: %d\n", res.Explorers)
	}
	fmt.Fprintf(out, "  %d %s within the document, %d out of it\n", res.Inside, plural(res.Inside, "link"), res.Out)
	for _, n := range res.notes() {
		fmt.Fprintf(out, "  ! %s\n", n)
	}
	return nil
}
