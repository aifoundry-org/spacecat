package spacecat

import (
	"bytes"
	"fmt"
	"html"
	"mime"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	gmhtml "github.com/yuin/goldmark/renderer/html"
)

// contentCSP confines a shared page. The sandbox directive gives it an
// origin of its own, different from this service's and from every other
// page's, so its scripts cannot read anything here or call the API as the
// reader. It may still load libraries, fonts and images over HTTPS.
const contentCSP = "sandbox allow-scripts allow-forms allow-popups allow-downloads allow-modals; " +
	"default-src 'self' https: data: blob: 'unsafe-inline' 'unsafe-eval'; " +
	"form-action 'none'; base-uri 'none'"

// Markdown may carry HTML (<details>, say): what it becomes is confined
// exactly as a published HTML page is.
var markdown = goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	goldmark.WithRendererOptions(gmhtml.WithUnsafe()))

const (
	pageTag   = `<script src="/static/page.js"></script>`
	anchorTag = `<script src="/static/anchor.js"></script>`
)

// The page script goes after the first of these the page has, so that it
// never comes before the doctype.
var pageTagAfter = []*regexp.Regexp{
	regexp.MustCompile(`(?i)<head(\s[^>]*)?>`), regexp.MustCompile(`(?i)<html(\s[^>]*)?>`), regexp.MustCompile(`(?i)<!doctype[^>]*>`),
}

// entry picks the file a version opens with.
func entry(names []string) string {
	for _, p := range []string{"index.html", "index.md", "README.md"} {
		if slices.Contains(names, p) {
			return p
		}
	}
	first := ""
	for _, p := range names {
		ext := path.Ext(p)
		if (ext == ".html" || ext == ".md") && (first == "" || p < first) {
			first = p
		}
	}
	return first
}

// handleContent serves a published file to the frame inside the viewer.
func (s *Server) handleContent(w http.ResponseWriter, r *http.Request) error {
	a, _, err := s.loadVersion(r, r.PathValue("version"))
	if err != nil {
		return err
	}
	v, err := s.version(r.Context(), a, r.PathValue("version"))
	if err != nil {
		return err
	}
	repo := s.store.repo(a)
	p := r.PathValue("path")
	if p == "" {
		names, err := repo.files(r.Context(), v.Commit)
		if err != nil {
			return err
		}
		p = entry(names)
	}
	data, ok, err := repo.file(r.Context(), v.Commit, p)
	if err != nil {
		return err
	}
	if !ok {
		return errf(404, "not_found", "Version %d has no file %q.", v.Number, p)
	}
	h := w.Header()
	h.Set("Content-Security-Policy", contentCSP)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "private, no-cache")
	// local reads what a page names: the service's own scripts, or a file
	// published beside the page.
	local := func(ref string) ([]byte, bool) {
		if name, ok := strings.CutPrefix(ref, "/static/"); ok {
			data, err := webFS.ReadFile("web/" + name)
			return data, err == nil
		}
		if strings.Contains(ref, ":") || strings.HasPrefix(ref, "/") || strings.ContainsAny(ref, "?#") {
			return nil, false
		}
		data, ok, err := repo.file(r.Context(), v.Commit, path.Join(path.Dir(p), ref))
		return data, ok && err == nil
	}
	switch path.Ext(p) {
	case ".md":
		var body bytes.Buffer
		if err := markdown.Convert(data, &body); err != nil {
			return err
		}
		h.Set("Content-Type", "text/html; charset=utf-8")
		page := explorable(body.String(), "table")
		if strings.Contains(page, "data-kit=") {
			page += `<script src="/static/kit.js"></script>`
		}
		var out bytes.Buffer
		fmt.Fprintf(&out, markdownPage, html.EscapeString(a.Title), page, anchorTag)
		w.Write(carried(out.Bytes(), local))
	case ".html", ".htm":
		h.Set("Content-Type", "text/html; charset=utf-8")
		// The page script gives the page window.share and must run before
		// the page's own; the anchor script draws comment markers and
		// reports clicks and selections to the viewer around the frame.
		var out bytes.Buffer
		for _, re := range pageTagAfter {
			if m := re.FindIndex(data); m != nil {
				out.Write(data[:m[1]])
				data = data[m[1]:]
				break
			}
		}
		out.WriteString(pageTag)
		if i := bytes.LastIndex(bytes.ToLower(data), []byte("</body>")); i >= 0 {
			out.Write(data[:i])
			out.WriteString(anchorTag)
			out.Write(data[i:])
		} else {
			out.Write(data)
			out.WriteString(anchorTag)
		}
		w.Write(carried(out.Bytes(), local))
	default:
		ct := mime.TypeByExtension(path.Ext(p))
		if ct == "" || strings.HasPrefix(ct, "text/html") {
			ct = "application/octet-stream"
		}
		h.Set("Content-Type", ct)
		w.Write(data)
	}
	return nil
}

const markdownPage = `<!doctype html>
<html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>%s</title>
<style>
body{font:16px/1.65 system-ui,-apple-system,"Segoe UI",sans-serif;color:#1d1d1f;background:#fbfaf8;margin:0}
main{max-width:760px;margin:0 auto;padding:16px 24px 120px}
h1,h2,h3{line-height:1.25;margin:1.6em 0 .5em}h1{font-size:2em;margin-top:0}
a{color:#5b5bd6}
code{font:13.5px ui-monospace,SFMono-Regular,Menlo,monospace;background:#f0eee9;padding:.15em .35em;border-radius:5px}
pre{background:#f0eee9;padding:14px 16px;border-radius:12px;overflow:auto;max-height:420px}pre code{background:none;padding:0}
details{border:1px solid #e3e0d9;border-radius:10px;margin:.5em 0;background:#fff}
summary{cursor:pointer;padding:7px 12px;font-size:14px;color:#55534e;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
details[open]>summary{border-bottom:1px solid #e3e0d9}
details>:not(summary){margin-left:12px;margin-right:12px}
blockquote{margin:1em 0;padding:.1em 1em;border-left:3px solid #d9d6cf;color:#55534e}
table{border-collapse:collapse}th,td{border:1px solid #e3e0d9;padding:6px 12px;text-align:left}
img{max-width:100%%}hr{border:0;border-top:1px solid #e3e0d9;margin:2em 0}
@media (prefers-color-scheme:dark){body{background:#17171a;color:#e8e6e3}code,pre{background:#26262b}
details{background:#1e1e22}summary{color:#a8a6a1}
th,td,hr,details,details[open]>summary{border-color:#34343a}blockquote{border-color:#44444b;color:#a8a6a1}a{color:#9b9bf5}}
</style></head><body><main>%s</main>%s</body></html>`

var (
	// Whole comments, scripts and styles, so that nothing inside one is
	// taken for a tag.
	carriedTag = regexp.MustCompile(`(?is)<!--.*?-->|<script\b[^>]*>.*?</script>|<style\b[^>]*>.*?</style>|<link\b[^>]*>`)
	openTag    = regexp.MustCompile(`(?s)^<[a-zA-Z]+([^>]*)>(.*)$`)
	tagAttr    = regexp.MustCompile(`(?s)([^\s=]+)(?:\s*=\s*("[^"]*"|'[^']*'|[^\s>]+))?`)
)

// carried puts into a page the scripts and stylesheets it would load from
// this service. The frame a page lives in has no origin, so some browsers
// send no cookies with what it loads, and a sign-in proxy in front of the
// service then answers with its sign-in page instead of the file.
func carried(page []byte, local func(ref string) ([]byte, bool)) []byte {
	var last []string // deferred scripts: they run after the rest
	out := carriedTag.ReplaceAllStringFunc(string(page), func(tag string) string {
		m := openTag.FindStringSubmatch(tag)
		if m == nil {
			return tag
		}
		attr, kept := map[string]string{}, ""
		for _, a := range tagAttr.FindAllStringSubmatch(m[1], -1) {
			name := strings.ToLower(a[1])
			attr[name] = strings.Trim(a[2], `"'`)
			if name != "src" && name != "defer" && name != "async" {
				kept += " " + a[0]
			}
		}
		_, deferred := attr["defer"]
		_, async := attr["async"]
		switch strings.ToLower(tag[1:5]) {
		case "scri":
			if attr["src"] == "" || attr["type"] == "module" || strings.TrimSpace(strings.TrimSuffix(strings.ToLower(m[2]), "</script>")) != "" {
				return tag
			}
			code, ok := local(attr["src"])
			if !ok {
				return tag
			}
			script := "<script" + kept + ">" + strings.ReplaceAll(string(code), "</script", `<\/script`) + "</script>"
			if deferred || async {
				last = append(last, script)
				return ""
			}
			return script
		case "link":
			css, ok := local(attr["href"])
			if !ok || !strings.EqualFold(attr["rel"], "stylesheet") {
				return tag
			}
			media := ""
			if attr["media"] != "" {
				media = ` media="` + html.EscapeString(attr["media"]) + `"`
			}
			return "<style" + media + ">" + strings.ReplaceAll(string(css), "</style", `<\/style`) + "</style>"
		}
		return tag
	})
	end := strings.LastIndex(strings.ToLower(out), "</body>")
	if end < 0 {
		end = len(out)
	}
	return []byte(out[:end] + strings.Join(last, "") + out[end:])
}
