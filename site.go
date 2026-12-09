package spacecat

import (
	"bytes"
	"fmt"
	"html"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
)

// A site is a page too large to read top to bottom. Its author keeps a
// folder of small files, pages/NN-name.html (or .md), grouped by
// directory; packSite makes of them the one index.html the reader opens,
// with a sidebar and an address per section (#/group/name). The small files
// are published beside it, so reading the page back gives the folder.

const siteMark = `<meta name="generator" content="spacecat site">`

var (
	siteOrder = regexp.MustCompile(`^\d+-`)
	siteH1    = regexp.MustCompile(`(?is)<h1[^>]*>(.*?)</h1>`)
	siteNav   = regexp.MustCompile(`(?is)<h1[^>]*\sdata-nav="([^"]*)"`)
)

type sitePage struct{ route, group, title, body string }

func siteName(s string) string {
	s = strings.ReplaceAll(siteOrder.ReplaceAllString(s, ""), "-", " ")
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func packSite(files map[string][]byte) (map[string][]byte, error) {
	var pages []sitePage
	for _, p := range slices.Sorted(maps.Keys(files)) {
		ext := path.Ext(p)
		if !strings.HasPrefix(p, "pages/") || ext != ".html" && ext != ".md" {
			continue
		}
		body := files[p]
		if ext == ".md" {
			var out bytes.Buffer
			if err := markdown.Convert(body, &out); err != nil {
				return nil, err
			}
			body = out.Bytes()
		}
		isStudy := ext == ".md"
		parts := strings.Split(strings.TrimSuffix(strings.TrimPrefix(p, "pages/"), ext), "/")
		page := sitePage{body: string(body), title: siteName(parts[len(parts)-1])}
		if len(parts) > 1 {
			page.group = siteName(parts[0])
		}
		for i := range parts {
			parts[i] = siteOrder.ReplaceAllString(parts[i], "")
		}
		page.route = strings.Join(parts, "/")
		if isStudy {
			page.body = explorable(page.body, parts[len(parts)-1])
		}
		if m := siteH1.FindStringSubmatch(page.body); m != nil {
			page.title = strings.TrimSpace(html.UnescapeString(lintTag.ReplaceAllString(m[1], "")))
		}
		if m := siteNav.FindStringSubmatch(page.body); m != nil {
			page.title = html.UnescapeString(m[1])
		}
		pages = append(pages, page)
	}
	if len(pages) == 0 {
		return files, nil
	}
	if old, ok := files["index.html"]; ok && !bytes.Contains(old, []byte(siteMark)) {
		return nil, fmt.Errorf("the folder has both pages/ and an index.html of its own: with pages/ the index.html is made for you (put what belongs in <head> in head.html)")
	}
	var nav, main strings.Builder
	group := ""
	for i, p := range pages {
		if p.group != group {
			group = p.group
			fmt.Fprintf(&nav, "<b>%s</b>\n", html.EscapeString(group))
		}
		fmt.Fprintf(&nav, "<a href=\"#/%s\">%s</a>\n", p.route, html.EscapeString(p.title))
		fmt.Fprintf(&main, "<section class=\"site-page\" data-route=\"%s\">\n%s\n<nav class=\"site-step\">", p.route, p.body)
		if i > 0 {
			fmt.Fprintf(&main, "<a href=\"#/%s\">← %s</a>", pages[i-1].route, html.EscapeString(pages[i-1].title))
		}
		if i < len(pages)-1 {
			fmt.Fprintf(&main, "<a class=\"next\" href=\"#/%s\">%s →</a>", pages[i+1].route, html.EscapeString(pages[i+1].title))
		}
		main.WriteString("</nav>\n</section>\n")
	}
	title := "Contents"
	if m := htmlTitle.FindSubmatch(files["head.html"]); m != nil {
		title = string(m[1])
	}
	out := maps.Clone(files)
	head := string(files["head.html"])
	if strings.Contains(main.String(), "data-kit=") {
		if _, ok := out["kit.js"]; !ok {
			out["kit.js"], _ = webFS.ReadFile("web/kit.js")
		}
		if !strings.Contains(head, "kit.js") {
			head += `<script src="kit.js"></script>`
		}
	}
	out["index.html"] = fmt.Appendf(nil, siteShell, head, title, nav.String(), main.String())
	return out, nil
}

var studyTable = regexp.MustCompile(`(?s)<table>.*?</table>`)

// explorable gives the long tables of a rendered Markdown file to the
// explorer kit: nobody reads forty rows, and nobody should have to cut them.
func explorable(body, name string) string {
	n := 0
	return studyTable.ReplaceAllStringFunc(body, func(t string) string {
		if strings.Count(t, "<tr") <= 16 {
			return t
		}
		n++
		return fmt.Sprintf(`<div data-kit="gallery" id="%s-t%d">%s</div>`, name, n, t)
	})
}

// The pages stay showing until the comment script has named their blocks
// (a hidden block's text reads differently), then all but one are hidden.
const siteShell = `<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
` + siteMark + `
<style>
body{margin:0;font:17px/1.6 system-ui,sans-serif;color:#1d1d1f;background:#fff}
.site-nav{position:fixed;top:0;bottom:0;left:0;width:260px;box-sizing:border-box;overflow-y:auto;padding:20px 14px;border-right:1px solid #e3e1dc;background:#faf9f7;font-size:.9rem}
.site-nav strong{display:block;margin:0 8px 12px;font-size:1rem}
.site-nav b{display:block;margin:18px 8px 4px;font-size:.72rem;letter-spacing:.06em;text-transform:uppercase;color:#6b6861}
.site-nav a{display:block;padding:5px 8px;border-radius:6px;color:inherit;text-decoration:none}
.site-nav a:hover{background:#efede8}
.site-nav a[aria-current]{background:#1d1d1f;color:#fff}
.site-main{margin-left:260px;padding:28px 40px 80px;min-width:0}
.site-page{max-width:60rem;margin:0 auto}
.site-loading .site-main{opacity:0}
.site-step{display:flex;justify-content:space-between;gap:16px;margin-top:56px;padding-top:16px;border-top:1px solid #e3e1dc;font-size:.9rem}
.site-step .next{margin-left:auto;text-align:right}
.site-menu{display:none}
.site-page table{display:block;max-width:100%%;overflow-x:auto;border-collapse:collapse}
.site-page th,.site-page td{padding:6px 10px;border-bottom:1px solid #e3e1dc;text-align:left;vertical-align:top}
@media (max-width:820px){
  .site-menu{display:block;position:sticky;top:0;z-index:5;width:100%%;padding:10px 16px;border:0;border-bottom:1px solid #e3e1dc;background:#faf9f7;font:inherit;font-weight:600;text-align:left}
  .site-nav{display:none;position:static;width:auto;border-right:0;border-bottom:1px solid #e3e1dc}
  .site-open .site-nav{display:block}
  .site-main{margin-left:0;padding:20px 16px 64px}
}
</style>
%s
</head><body class="site-loading">
<button class="site-menu" type="button" aria-label="Sections">☰ <span></span></button>
<nav class="site-nav" aria-label="Sections"><strong>%s</strong>
%s</nav>
<main class="site-main">
%s</main>
<script>
(() => {
  const pages = [...document.querySelectorAll(".site-page")], links = [...document.querySelectorAll(".site-nav a")];
  const menu = document.querySelector(".site-menu");
  let current = null;
  function show(page, target) {
    if (page === current && !target) return;
    current = page;
    for (const p of pages) p.hidden = p !== page;
    for (const a of links) {
      const on = a.getAttribute("href") === "#/" + page.dataset.route;
      if (on) { a.setAttribute("aria-current", "page"); menu.lastElementChild.textContent = a.textContent; } else a.removeAttribute("aria-current");
    }
    document.body.classList.remove("site-open");
    if (target) target.scrollIntoView(); else scrollTo(0, 0);
    document.dispatchEvent(new Event("share:shown"));
  }
  function go() {
    const h = decodeURIComponent(location.hash.slice(1));
    const el = h && !h.startsWith("/") && document.getElementById(h);
    const page = el ? el.closest(".site-page") : pages.find((p) => p.dataset.route === h.slice(1));
    show(page || current || pages[0], el);
  }
  menu.onclick = () => document.body.classList.toggle("site-open");
  addEventListener("hashchange", go);
  // The viewer is about to scroll to a block: bring up the section it is in.
  document.addEventListener("share:show", (e) => {
    const page = e.target.closest(".site-page");
    if (!page || page === current) return;
    show(page, e.target);
    location.hash = "#/" + page.dataset.route;
  });
  addEventListener("DOMContentLoaded", () => { go(); document.body.classList.remove("site-loading"); });
})();
</script>
</body></html>
`
