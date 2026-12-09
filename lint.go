package spacecat

import (
	"bytes"
	"fmt"
	"maps"
	"net/url"
	"path"
	"path/filepath"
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
var lintKind = regexp.MustCompile(`(?i)<meta[^>]+name=["']?share-kind["']?[^>]+content=["']?(research|briefing|proposal)`)

var (
	lintH2      = regexp.MustCompile(`(?i)<h2[\s>]`)
	lintCell    = regexp.MustCompile(`(?is)<td[^>]*>(.*?)</td>`)
	lintQuote   = regexp.MustCompile(`(?is)<blockquote[^>]*>(.*?)</blockquote>`)
	lintTag     = regexp.MustCompile(`<[^>]+>`)
	lintDetails = regexp.MustCompile(`(?i)<details[\s>]`)
	lintH2Text  = regexp.MustCompile(`(?is)<h2[^>]*>(.*?)</h2>`)
	lintFigure  = regexp.MustCompile(`(?i)<figure[\s>]`)
	lintCaption = regexp.MustCompile(`(?i)<figcaption[\s>]`)
	lintDiagram = regexp.MustCompile(`(?i)<svg[\s>]|class=["'][^"']*\b(diagram|timeline|matrix)\b`)
	lintEv      = regexp.MustCompile(`(?i)class=["'][^"']*\bev\b`)
	lintChart   = regexp.MustCompile(`(?i)<(table|svg|canvas)[\s>]|class=["'][^"']*\bbars\b`)
)

// lintResearch holds a research report to being readable at a glance: a
// reader sees the shape of the page, its numbers and its evidence without
// opening anything.
func lintResearch(page string) []string {
	var out []string
	if n := len(lintH2.FindAllString(page, -1)); n > 5 && !strings.Contains(page, "<nav") {
		out = append(out, fmt.Sprintf("%d sections and no list of contents. Put an \"On this page\" list of links (<nav class=\"toc\">) under the introduction.", n))
	}
	if n := len(lintDetails.FindAllString(page, -1)); n > 4 {
		out = append(out, fmt.Sprintf("%d fold-outs (<details>). Evidence a reader needs to judge a finding stays visible; fold away only raw inputs, method detail and the source list.", n))
	}
	if !lintChart.MatchString(page) {
		out = append(out, "A research page with no chart or table. Numbers that can be compared go in a chart or a table, each with what the number is and is not (`spacecat guide charts`).")
	}
	long := 0
	for _, cell := range lintCell.FindAllStringSubmatch(page, -1) {
		if len(strings.Fields(lintTag.ReplaceAllString(cell[1], " "))) > 25 {
			long++
		}
	}
	if long >= 5 {
		out = append(out, fmt.Sprintf("%d table cells hold more than 25 words. A table is for comparing at a glance: a few words per cell. Where a cell needs sentences, use cards or a short section instead.", long))
	}
	for _, quote := range lintQuote.FindAllStringSubmatch(page, -1) {
		if n := len(strings.Fields(lintTag.ReplaceAllString(quote[1], " "))); n > 60 {
			out = append(out, fmt.Sprintf("The page quotes %d words in one block. Do not paste the request: say in a few lines what the research set out to learn, its constraints, and the asker's leaning, labelled as theirs.", n))
		}
	}
	if !lintEv.MatchString(page) {
		out = append(out, "No finding says what it rests on. Label each key finding and each number: measured, read from the source, inferred, or assumed (<span class=\"ev ev-measured\">; `spacecat guide research`).")
	}
	if n := len(lintFigure.FindAllString(page, -1)) - len(lintCaption.FindAllString(page, -1)); n > 0 {
		out = append(out, fmt.Sprintf("%d figure with no caption. Every picture has one sentence saying what it shows (<figcaption>): `spacecat guide diagrams`.", n))
	}
	heads, asks := lintH2Text.FindAllStringSubmatch(page, -1), 0
	for _, h := range heads {
		if strings.HasSuffix(strings.TrimSpace(lintTag.ReplaceAllString(h[1], "")), "?") {
			asks++
		}
	}
	if asks > 3 && asks*2 > len(heads) {
		out = append(out, fmt.Sprintf("%d of %d section headings are questions. A heading states what was found (\"The pipeline lost 4 of 11 stages\"), so the page can be read by its headings; it never says what to do.", asks, len(heads)))
	}
	if n := len(strings.Fields(lintTags.ReplaceAllString(lintBlocks.ReplaceAllString(page, " "), " "))); n > 1500 && !lintDiagram.MatchString(page) {
		out = append(out, fmt.Sprintf("%d words and no diagram. A finding with a shape is drawn: change over time as a timeline, things that connect as a block diagram, evidence against explanations as a matrix (`spacecat guide diagrams`).", n))
	}
	return out
}

var lintForm = regexp.MustCompile(`(?i)<form\b[^>]*>`)

var lintTable = regexp.MustCompile(`<table[\s>]`)

func lint(files map[string][]byte, description string) []string {
	first := entry(slices.Collect(maps.Keys(files)))
	var out []string
	if description == "" && !lintMetaDesc.Match(files[first]) {
		out = append(out, "No description, so lists of pages show the start of its first paragraph. Pass -description with one line on what the page is.")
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
		if strings.HasPrefix(p, "pages/") && bytes.Contains(files["index.html"], []byte(siteMark)) {
			continue // a site's index.html holds them, and their links start from it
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
				missing[ref+" starts with /, which points outside the page: use a relative path, or if the page was cut from a site publish with -base https://THE-SITE to point such links there"] = true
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
			out = append(out, fmt.Sprintf("%d words and no chart, diagram, table or picture. Show what can be shown: run `spacecat guide design`.", n))
		}
	}
	for _, m := range lintWidth.FindAllStringSubmatch(page, -1) {
		if px, _ := strconv.Atoi(m[1]); px > 480 {
			out = append(out, fmt.Sprintf("A fixed width of %dpx scrolls sideways on a phone. Use max-width with width:100%%.", px))
			break
		}
	}
	for _, at := range lintTable.FindAllStringIndex(page, -1) {
		body, _, _ := strings.Cut(page[at[0]:], "</table>")
		rows := strings.Count(body, "<tr")
		if strings.Contains(body, "<thead") {
			rows--
		}
		if rows > 15 && !strings.Contains(page[max(0, at[0]-300):at[0]], "data-kit=") {
			out = append(out, fmt.Sprintf("A plain table of %d rows. Past 15 a reader stops reading and starts searching: keep every row and give it a form to explore (run `spacecat guide explore`).", rows))
			break
		}
	}
	if strings.Contains(page, "data-fact=") && !strings.Contains(page, `data-kit="facts"`) {
		out = append(out, `Numbers are marked data-fact but the page has no facts table (<div data-kit="facts" id="facts">): run `+"`spacecat guide explore`.")
	}
	for _, m := range lintForm.FindAllString(page, -1) {
		if !strings.Contains(m, "data-share-form") {
			out = append(out, "A <form> that saves nothing: a page cannot post anywhere. Give it data-share-form=\"NAME\" to keep the answers: run `spacecat guide forms`.")
			break
		}
	}
	if m := lintKind.FindStringSubmatch(page); m != nil {
		need := []string{"source-report"}
		if m[1] == "research" {
			need = []string{"key-findings", "question", "disagreements", "unknowns", "method", "history"}
			out = append(out, lintResearch(page)...)
		}
		need = slices.DeleteFunc(need, func(part string) bool { return strings.Contains(page, `data-part="`+part+`"`) })
		if len(need) > 0 {
			out = append(out, fmt.Sprintf("A %s page with no part named %s (data-part). Run `spacecat guide research` for what each holds.", m[1], strings.Join(need, ", ")))
		}
	}
	if lintStripe.MatchString(page) {
		out = append(out, "A thick coloured border on one side of a box is decoration that says nothing. Use a thin border on all sides, or a label.")
	}
	return out
}

// rebase points the links that start with / at the site the files were cut
// from, where they still lead somewhere. A link one of the files answers is
// made relative, so it leads to that file.
func rebase(files map[string][]byte, base string) error {
	site, err := url.Parse(base)
	if err != nil || site.Scheme != "https" || site.Host == "" {
		return fmt.Errorf("-base must be an https address, such as https://example.com")
	}
	for p, data := range files {
		if ext := path.Ext(p); ext != ".html" && ext != ".htm" {
			continue
		}
		files[p] = lintRef.ReplaceAllFunc(data, func(tag []byte) []byte {
			m := lintRef.FindSubmatchIndex(tag)
			ref := string(tag[m[2]:m[3]])
			if !strings.HasPrefix(ref, "/") || strings.HasPrefix(ref, "//") {
				return tag
			}
			u, err := url.Parse(ref)
			if err != nil {
				return tag
			}
			to := site.ResolveReference(u).String()
			if _, ok := files[strings.TrimPrefix(u.Path, "/")]; ok {
				rel, err := filepath.Rel("/"+path.Dir(p), u.Path)
				if err != nil {
					return tag
				}
				u.Path = filepath.ToSlash(rel)
				to = u.String()
			}
			return slices.Concat(tag[:m[2]], []byte(to), tag[m[3]:])
		})
	}
	return nil
}
