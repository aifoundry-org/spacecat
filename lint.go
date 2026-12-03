package share

import (
	"fmt"
	"maps"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	lintBlocks   = regexp.MustCompile(`(?is)<(script|style)\b[^>]*>.*?</(script|style)>`)
	lintTags     = regexp.MustCompile(`(?s)<[^>]*>`)
	lintViewport = regexp.MustCompile(`(?i)<meta[^>]+name=["']?viewport`)
	lintMetaDesc = regexp.MustCompile(`(?i)<meta[^>]+name=["']?description`)
	lintVisual   = regexp.MustCompile(`(?i)<(svg|canvas|table|img|figure|video)\b`)
	lintRef      = regexp.MustCompile(`(?i)<(?:script|img|link|source|video|audio|iframe|a)\b[^>]*?\s(?:src|href)\s*=\s*["']([^"']+)["']`)
	lintWidth    = regexp.MustCompile(`(?i)(?:^|[;{\s"'])width\s*:\s*(\d+)px`)
	lintStripe   = regexp.MustCompile(`(?i)border-(?:left|inline-start)\s*:\s*(?:[3-9]|\d\d)px\s+solid`)
)

// lint looks over what was just published for the mistakes that most often
// make a page break or read badly. It returns advice, never a refusal: the
// publisher is usually a model, which acts on the text.
var lintForm = regexp.MustCompile(`(?i)<form\b[^>]*>`)

func lint(files map[string][]byte, description string) []string {
	names := map[string]string{}
	for p := range files {
		names[p] = ""
	}
	first := entry(names)
	var out []string
	if description == "" && !lintMetaDesc.Match(files[first]) {
		out = append(out, "No description. Pass -description with one line on what the page is; lists of pages show it.")
	}
	if path.Ext(first) == ".md" {
		return out
	}
	page := string(files[first])
	if !lintViewport.MatchString(page) {
		out = append(out, `No viewport tag, so phones show the page shrunk. Add <meta name="viewport" content="width=device-width, initial-scale=1"> to <head>.`)
	}
	if !htmlTitle.MatchString(page) {
		out = append(out, "No <title>. Add one; the browser tab and the list of pages use it.")
	}
	missing := map[string]bool{}
	for p, data := range files {
		if ext := path.Ext(p); ext != ".html" && ext != ".htm" {
			continue
		}
		for _, m := range lintRef.FindAllSubmatch(data, -1) {
			ref := string(m[1])
			u, err := url.Parse(ref)
			switch {
			case err != nil || strings.HasPrefix(ref, "#") || strings.HasPrefix(ref, "//"):
			case u.Scheme == "http":
				missing[ref+" is plain http, which browsers block on this page: use https or publish the file beside the page"] = true
			case u.Scheme != "":
			case strings.HasPrefix(u.Path, "/"):
				missing[ref+" starts with /, which points outside the page: use a relative path"] = true
			case u.Path != "":
				if _, ok := files[path.Join(path.Dir(p), u.Path)]; !ok {
					missing[ref+" is not among the published files: publish the folder that holds it"] = true
				}
			}
		}
	}
	for _, m := range slices.Sorted(maps.Keys(missing)) {
		out = append(out, "Broken link: "+m+".")
	}
	if !lintVisual.MatchString(page) {
		text := lintTags.ReplaceAllString(lintBlocks.ReplaceAllString(page, " "), " ")
		if n := len(strings.Fields(text)); n > 400 {
			out = append(out, fmt.Sprintf("%d words and no chart, diagram, table or picture. Show what can be shown: run `shelley share guide design`.", n))
		}
	}
	for _, m := range lintWidth.FindAllStringSubmatch(page, -1) {
		if px, _ := strconv.Atoi(m[1]); px > 480 {
			out = append(out, fmt.Sprintf("A fixed width of %dpx scrolls sideways on a phone. Use max-width with width:100%%.", px))
			break
		}
	}
	for _, m := range lintForm.FindAllString(page, -1) {
		if !strings.Contains(m, "data-share-form") {
			out = append(out, "A <form> that saves nothing: a page cannot post anywhere. Give it data-share-form=\"NAME\" to keep the answers: run `shelley share guide forms`.")
			break
		}
	}
	if lintStripe.MatchString(page) {
		out = append(out, "A thick coloured border on one side of a box is decoration that says nothing. Use a thin border on all sides, or a label.")
	}
	return out
}
