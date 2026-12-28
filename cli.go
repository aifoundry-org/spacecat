package spacecat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aifoundry-org/spacecat/client"
	"github.com/aifoundry-org/spacecat/sharedb"
)

const listenHint = "Comments that ask @shelley reach this conversation only while `spacecat listen` runs:\nstart it now as a background job; it ends, with the comment, when one arrives."

const cliUsage = `usage: spacecat <command>

Publish pages (HTML or Markdown) for the other users of this machine and
their Shelleys, and work with the comments people leave on them.
PAGE is a slug of yours, @owner/slug, or the page's address.

  publish FILE|DIR [-slug S] [-title T] [-description D] [-m MESSAGE]
          [-to PAGE] [-with USER[:edit],...] [-everyone] [-replace] [-base SITE]
                              publish, or publish a new version
  working PAGE [-title T] TEXT   open or update a "working on it" page; "" clears it
  list                        pages of yours and pages shared with you
  read PAGE [-o DIR] [-version N]   print the page's source, or save its files
  versions PAGE
  clone PAGE [DIR]            git clone of the page, one commit per version; in it,
                              commit and git push to publish the next version
  restore PAGE N              publish version N again as the newest
  grant PAGE USER [view|edit] let a user of this machine (or a tailnet login) in
  revoke PAGE USER
  access PAGE restricted|everyone
  comments PAGE [-all]        threads, with the ids to reply to
  listen                      wait for a comment that asks @shelley (run it in the background)
  setup                       tie your Shelley to this service: comments reach conversations by themselves
  deliver                     what setup keeps running: posts comments into Shelley conversations
  turn-ended                  what Shelley's end-of-turn hook runs
  comment PAGE [-block ID] [-quote WORDS] [-research] TEXT
  reply PAGE ID TEXT
  resolve PAGE ID
  records PAGE [-collection C] [-json]   what readers saved through the page's forms
  record add PAGE COLLECTION KEY=VALUE...
  record delete PAGE ID
  notices [-clear]            what is new for you: comments, replies, shares, answers
  delete PAGE
  guide [TOPIC]               how to make a page worth sharing; read before building one
  kit DIR                     write kit.js into DIR: tables a reader explores (guide explore)
  check FILE|DIR [-shots DIR] open the page in a browser at 1280 and 390 px, try what
                              can be clicked, save screenshots, say what is wrong
  look list                   saved looks: notes on colours, fonts and tone
  look show NAME|@owner/NAME
  look save NAME FILE         FILE is a Markdown note; - reads standard input
  look delete NAME
  link                        tie your browser's tailnet login to this account
  whoami
`

// ErrUsage is a command the CLI does not have, or one called wrongly.
var ErrUsage = errors.New("unknown command; run `spacecat help`")

// Main runs the spacecat command against the host's service and returns
// the process's exit code.
func Main(args []string) int {
	err := Run(context.Background(), client.New(), args, os.Stdin, os.Stdout, os.Stderr)
	switch {
	case err == nil:
		return 0
	case errors.Is(err, ErrUsage):
		return 2
	}
	fmt.Fprintln(os.Stderr, "spacecat:", err)
	return 1
}

// Run executes one command: results go to out, notes and usage to errw.
func Run(ctx context.Context, c *client.Client, args []string, in io.Reader, out, errw io.Writer) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(errw, cliUsage)
		return ErrUsage
	}
	switch args[0] {
	case "guide":
		return printGuide(out, args[1:])
	case "kit":
		return writeKit(out, args[1:])
	case "check":
		return runCheck(ctx, out, args[1:])
	}
	return runCLI(ctx, c, args[0], args[1:], in, out, errw)
}

// flagError carries a bad flag out of a command's parse.
type flagError struct{ error }

// page turns what the user typed into the API path of an artifact.
func page(ref, me string) (string, error) {
	owner, slug, err := pageRef(ref, me)
	return "/api/a/" + url.PathEscape(owner) + "/" + url.PathEscape(slug), err
}

// pageRef turns what the user typed into a page's owner and slug.
func pageRef(ref, me string) (owner, slug string, err error) {
	if u, err := url.Parse(ref); err == nil && u.Scheme != "" {
		ref = strings.TrimPrefix(u.Path, "/")
	}
	owner, slug, ok := strings.Cut(ref, "/")
	if !ok {
		owner, slug = me, ref
	}
	owner = strings.TrimPrefix(owner, "@")
	if owner == "" || slug == "" || strings.Contains(slug, "/") {
		return "", "", fmt.Errorf("%q is not a page: use a slug, @owner/slug or the page's address", ref)
	}
	return owner, slug, nil
}

var (
	htmlTitle = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	mdTitle   = regexp.MustCompile(`(?m)^#\s+(.+)$`)
)

func titleOf(name string, data []byte) string {
	re := htmlTitle
	if filepath.Ext(name) == ".md" {
		re = mdTitle
	}
	if m := re.FindSubmatch(data); m != nil {
		return strings.TrimSpace(string(m[1]))
	}
	return ""
}

func runCLI(ctx context.Context, c *client.Client, cmd string, args []string, stdin io.Reader, stdout, stderr io.Writer) (err error) {
	defer func() {
		if r := recover(); r != nil {
			fe, ok := r.(flagError)
			if !ok {
				panic(r)
			}
			err = fe.error
		}
	}()
	var me struct {
		Name    string `json:"name"`
		BaseURL string `json:"base_url"`
		GitBase string `json:"git_base"`
		// Delivers: the user's Shelley brings comments to conversations itself.
		Delivers bool `json:"delivers"`
	}
	if err := c.Do(ctx, "GET", "/api/me", nil, &me); err != nil {
		return err
	}
	fl := flag.NewFlagSet("spacecat "+cmd, flag.ContinueOnError)
	fl.SetOutput(stderr)
	// parse accepts flags before and after the positional arguments.
	parse := func() []string {
		var pos []string
		for {
			if err := fl.Parse(args); err != nil {
				panic(flagError{err})
			}
			if fl.NArg() == 0 {
				return pos
			}
			pos, args = append(pos, fl.Arg(0)), fl.Args()[1:]
		}
	}
	need := func(pos []string, n int, what string) error {
		if len(pos) != n {
			return fmt.Errorf("usage: spacecat %s %s", cmd, what)
		}
		return nil
	}
	printArtifact := func(a artifactJSON) {
		if a.URL != "" {
			fmt.Fprintln(stdout, a.URL)
		}
		fmt.Fprintf(stdout, "  @%s/%s · version %d · %s · you: %s\n", a.Owner, a.Slug, a.Version, audience(a), a.Role)
	}

	switch cmd {
	case "whoami":
		fmt.Fprintf(stdout, "@%s\nbrowsers: %s\ngit: %s\n", me.Name, me.BaseURL, me.GitBase)
		return nil

	case "link":
		var out struct{ URL string }
		if err := c.Do(ctx, "POST", "/api/link", nil, &out); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Open this in your browser within 10 minutes. It ties the tailnet login\nyou are signed in with there to @%s on this machine:\n\n  %s\n", me.Name, out.URL)
		return nil

	case "list":
		var list []artifactJSON
		if err := c.Do(ctx, "GET", "/api/artifacts", nil, &list); err != nil {
			return err
		}
		for _, a := range list {
			fmt.Fprintf(stdout, "@%s/%s\t%s\tv%d\t%s\tyou: %s\t%d open comments\n", a.Owner, a.Slug, a.Title, a.Version, audience(a), a.Role, a.Comments)
		}
		return nil

	case "publish":
		req := publishRequest{ConversationID: os.Getenv("SHELLEY_CONVERSATION_ID"), Files: map[string][]byte{}}
		fl.StringVar(&req.Slug, "slug", "", "short name in the address (default: from the file name)")
		fl.StringVar(&req.Title, "title", "", "title (default: the page's own)")
		fl.StringVar(&req.Description, "description", "", "one line on what this is")
		fl.StringVar(&req.Message, "m", "", "what changed in this version")
		fl.BoolVar(&req.Replace, "replace", false, "overwrite a version you have not read")
		fl.StringVar(&req.Base, "base", "", "the site the page was cut from, e.g. https://example.com: links starting with / are pointed there")
		fl.BoolVar(&req.Draft, "draft", false, "propose it as the page's draft, for a person to publish")
		to := fl.String("to", "", "an existing page to publish a new version of, e.g. @owner/slug")
		with := fl.String("with", "", "users to share with, comma separated; USER:edit lets them publish too")
		everyone := fl.Bool("everyone", false, "let everyone who can reach the service view it")
		pos := parse()
		if err := need(pos, 1, "FILE|DIR [flags]"); err != nil {
			return err
		}
		src := pos[0]
		var err error
		if req.Files, err = readPage(src); err != nil {
			return err
		}
		first := entry(slices.Collect(maps.Keys(req.Files)))
		if first == "" {
			return fmt.Errorf("%s has no .html or .md file to open", src)
		}
		if *to != "" {
			path, err := page(*to, me.Name)
			if err != nil {
				return err
			}
			parts := strings.Split(path, "/")
			req.Owner, _ = url.PathUnescape(parts[3])
			req.Slug, _ = url.PathUnescape(parts[4])
		}
		abs, err := filepath.Abs(src)
		if err != nil {
			return err
		}
		if req.Slug == "" {
			req.Slug = client.Slugify(strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs)))
		}
		if req.Title == "" {
			req.Title = titleOf(first, req.Files[first])
		}
		var a artifactJSON
		if err := c.Do(ctx, "POST", "/api/artifacts", req, &a); err != nil {
			return err
		}
		path, _ := page("@"+a.Owner+"/"+a.Slug, me.Name)
		for _, w := range strings.FieldsFunc(*with, func(r rune) bool { return r == ',' }) {
			who, role, ok := strings.Cut(w, ":")
			if !ok {
				role = "view"
			}
			if err := c.Do(ctx, "PUT", path+"/grants", map[string]string{"principal": who, "role": role}, nil); err != nil {
				return err
			}
		}
		if *everyone {
			if err := c.Do(ctx, "PATCH", path, map[string]string{"access": "everyone"}, nil); err != nil {
				return err
			}
		}
		if *with != "" || *everyone {
			// What is printed names who can open it now; the warnings came with the publish.
			warnings := a.Warnings
			if err := c.Do(ctx, "GET", path, nil, &a); err != nil {
				return err
			}
			a.Warnings = warnings
		}
		if req.Draft {
			fmt.Fprintf(stdout, "Saved a draft of “%s” (%s). It is not published: a person reviews and publishes it at\n%s?draft\n", a.Title, a.Draft.Changed, a.URL)
			a.URL = ""
		} else {
			fmt.Fprintf(stdout, "Published version %d of “%s”\n", a.Version, a.Title)
		}
		printArtifact(a)
		for _, w := range a.Warnings {
			fmt.Fprintln(stdout, "  ! "+w)
		}
		if len(a.Warnings) > 0 {
			fmt.Fprintln(stdout, "Fix these and publish again before you show the page.")
		}
		if a.Access == "restricted" && *with == "" && a.Version == 1 {
			fmt.Fprintln(stdout, "Only you can open it. Share with: spacecat grant "+a.Slug+" USER")
		}
		if req.ConversationID != "" && !me.Delivers {
			fmt.Fprintln(stdout, listenHint)
		}
		return nil

	case "listen":
		conv := fl.String("conversation", os.Getenv("SHELLEY_CONVERSATION_ID"), "the conversation to listen for")
		if err := need(parse(), 0, "[-conversation ID]"); err != nil || *conv == "" {
			return fmt.Errorf("usage: spacecat listen [-conversation ID], or with SHELLEY_CONVERSATION_ID set")
		}
		if me.Delivers {
			return fmt.Errorf("your Shelley already brings comments to this conversation by itself; there is nothing to listen for")
		}
		// Listening again is this conversation saying it is done with the last one.
		if err := c.Do(ctx, "POST", "/api/inbox/done", map[string]string{"conversation_id": *conv}, nil); err != nil {
			return err
		}
		for {
			var got []client.Mention
			if err := c.Do(ctx, "GET", "/api/inbox?wait=55&conversation="+url.QueryEscape(*conv), nil, &got); err != nil {
				return err
			}
			if len(got) == 0 {
				continue
			}
			if err := c.Do(ctx, "POST", "/api/inbox/ack", map[string]int64{"id": got[0].ID}, nil); err != nil {
				return err
			}
			fmt.Fprintf(stdout, "%s\nThen run `spacecat listen` again in the background, in the same turn, to hear the next one.\n", got[0].Text())
			return nil
		}

	case "deliver":
		shelley := fl.String("shelley", "shelley", "the shelley command")
		if err := need(parse(), 0, "[-shelley COMMAND]"); err != nil {
			return err
		}
		return deliver(ctx, c, *shelley, stderr)

	case "turn-ended":
		shelley := fl.String("shelley", "shelley", "the shelley command")
		if err := need(parse(), 0, "[-shelley COMMAND] < EVENT"); err != nil {
			return err
		}
		return turnEnded(ctx, c, *shelley, stdin)

	case "setup":
		if err := need(parse(), 0, ""); err != nil {
			return err
		}
		return setup(ctx, stdout)

	case "working":
		title := fl.String("title", "", "title, when this opens a new page")
		pos := parse()
		if err := need(pos, 2, "PAGE TEXT"); err != nil {
			return err
		}
		path, err := page(pos[0], me.Name)
		if err != nil {
			return err
		}
		var a artifactJSON
		err = c.Do(ctx, "GET", path, nil, &a)
		var ae *client.Error
		if errors.As(err, &ae) && ae.Code == "not_found" && !strings.Contains(pos[0], "/") {
			err = c.Do(ctx, "POST", "/api/artifacts", publishRequest{
				Slug: pos[0], Title: *title, ConversationID: os.Getenv("SHELLEY_CONVERSATION_ID"),
			}, &a)
		}
		if err != nil {
			return err
		}
		var out struct{ Viewers int }
		if err := c.Do(ctx, "POST", path+"/status", map[string]string{"text": pos[1]}, &out); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "%s\n  %d tab(s) watching\n", a.URL, out.Viewers)
		return nil

	case "read":
		out := fl.String("o", "", "directory to save all the files into")
		version := fl.String("version", "latest", "version number")
		pos := parse()
		if err := need(pos, 1, "PAGE [-o DIR] [-version N]"); err != nil {
			return err
		}
		path, err := page(pos[0], me.Name)
		if err != nil {
			return err
		}
		var versions []versionJSON
		if err := c.Do(ctx, "GET", path+"/versions", nil, &versions); err != nil {
			return err
		}
		if len(versions) == 0 {
			return errors.New("nothing is published there yet")
		}
		v := versions[0]
		if *version != "latest" {
			n, _ := strconv.ParseInt(*version, 10, 64)
			i := len(versions) - int(n)
			if n < 1 || i < 0 {
				return fmt.Errorf("no version %s; the latest is %d", *version, v.Number)
			}
			v = versions[i]
		}
		q := "?version=" + strconv.FormatInt(v.Number, 10)
		if *out == "" {
			data, err := c.Raw(ctx, "GET", path+"/files/"+entry(v.Files)+q, nil)
			if err != nil {
				return err
			}
			_, err = stdout.Write(data)
			return err
		}
		for _, f := range v.Files {
			data, err := c.Raw(ctx, "GET", path+"/files/"+f+q, nil)
			if err != nil {
				return err
			}
			dst := filepath.Join(*out, filepath.FromSlash(f))
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(dst, data, 0o644); err != nil {
				return err
			}
			fmt.Fprintln(stdout, dst)
		}
		fmt.Fprintf(stderr, "version %d by @%s\n", v.Number, v.Author)
		return nil

	case "clone":
		pos := parse()
		if len(pos) != 1 && len(pos) != 2 {
			return need(pos, 1, "PAGE [DIR]")
		}
		owner, slug, err := pageRef(pos[0], me.Name)
		if err != nil {
			return err
		}
		base := me.GitBase
		if a, err := url.Parse(pos[0]); err == nil && a.Scheme != "" {
			base = a.Scheme + "://" + a.Host
		}
		// The service asks git who it is; the URL's user is the answer.
		u, err := url.Parse(client.GitURL(base, owner, slug))
		if err != nil {
			return err
		}
		u.User = url.User(me.Name)
		dir := slug
		if len(pos) == 2 {
			dir = pos[1]
		}
		host, err := os.Hostname()
		if err != nil {
			return err
		}
		// A push publishes the commit as a version by this user's Shelley:
		// it must be theirs and carry the trailer that says so.
		for _, args := range [][]string{
			{"clone", u.String(), dir},
			{"-C", dir, "config", "user.name", me.Name},
			{"-C", dir, "config", "user.email", me.Name + "@" + host},
		} {
			cmd := exec.CommandContext(ctx, "git", args...)
			var errb bytes.Buffer
			cmd.Stdout, cmd.Stderr = stdout, io.MultiWriter(stderr, &errb)
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(errb.String()))
			}
		}
		hook := "#!/bin/sh\n# Marks commits as made by Shelley, as the share service wants of them.\nexec git interpret-trailers --in-place --if-exists doNothing --trailer \"" + strings.TrimSpace(viaShelley) + "\" \"$1\"\n"
		if err := os.WriteFile(filepath.Join(dir, ".git", "hooks", "commit-msg"), []byte(hook), 0o755); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Cloned @%s/%s into %s. Commit one change, then git push: it publishes the next version.\n", owner, slug, dir)
		return nil

	case "versions":
		pos := parse()
		if err := need(pos, 1, "PAGE"); err != nil {
			return err
		}
		path, err := page(pos[0], me.Name)
		if err != nil {
			return err
		}
		var versions []versionJSON
		if err := c.Do(ctx, "GET", path+"/versions", nil, &versions); err != nil {
			return err
		}
		for _, v := range versions {
			by := "@" + v.Author
			if v.Agent {
				by += " (Shelley)"
			}
			fmt.Fprintf(stdout, "v%d\t%s\t%s\t%s\n", v.Number, v.CreatedAt.Local().Format(time.DateTime), by, v.Message)
		}
		return nil

	case "restore":
		pos := parse()
		if err := need(pos, 2, "PAGE N"); err != nil {
			return err
		}
		path, err := page(pos[0], me.Name)
		if err != nil {
			return err
		}
		n, _ := strconv.ParseInt(strings.TrimPrefix(pos[1], "v"), 10, 64)
		var out struct{ Version int64 }
		if err := c.Do(ctx, "POST", path+"/restore", map[string]int64{"version": n}, &out); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Version %d is now the newest, as version %d.\n", n, out.Version)
		return nil

	case "grant", "revoke", "access", "delete", "resolve":
		pos := parse()
		if len(pos) == 0 {
			return fmt.Errorf("usage: spacecat %s PAGE ...", cmd)
		}
		path, err := page(pos[0], me.Name)
		if err != nil {
			return err
		}
		var a artifactJSON
		switch {
		case cmd == "grant" && (len(pos) == 2 || len(pos) == 3):
			role := "view"
			if len(pos) == 3 {
				role = pos[2]
			}
			if err := c.Do(ctx, "PUT", path+"/grants", map[string]string{"principal": pos[1], "role": role}, &a); err != nil {
				return err
			}
			fmt.Fprintf(stdout, "%s can now %s it: %s\n", pos[1], role, a.URL)
		case cmd == "revoke" && len(pos) == 2:
			if err := c.Do(ctx, "DELETE", path+"/grants/"+url.PathEscape(strings.TrimPrefix(pos[1], "@")), nil, nil); err != nil {
				return err
			}
			fmt.Fprintf(stdout, "%s can no longer open it.\n", pos[1])
		case cmd == "access" && len(pos) == 2:
			if err := c.Do(ctx, "PATCH", path, map[string]string{"access": pos[1]}, &a); err != nil {
				return err
			}
			printArtifact(a)
		case cmd == "delete" && len(pos) == 1:
			if err := c.Do(ctx, "DELETE", path, nil, nil); err != nil {
				return err
			}
			fmt.Fprintln(stdout, "Deleted.")
		case cmd == "resolve" && len(pos) == 2:
			if err := c.Do(ctx, "PATCH", path+"/comments/"+pos[1], map[string]bool{"resolved": true}, nil); err != nil {
				return err
			}
			fmt.Fprintln(stdout, "Resolved.")
		default:
			fmt.Fprint(stderr, cliUsage)
			return ErrUsage
		}
		return nil

	case "comments":
		all := fl.Bool("all", false, "include resolved threads")
		asJSON := fl.Bool("json", false, "print JSON")
		pos := parse()
		if err := need(pos, 1, "PAGE [-all]"); err != nil {
			return err
		}
		path, err := page(pos[0], me.Name)
		if err != nil {
			return err
		}
		var threads []commentJSON
		if err := c.Do(ctx, "GET", path+"/comments", nil, &threads); err != nil {
			return err
		}
		if !*all {
			threads = slices.DeleteFunc(threads, func(t commentJSON) bool { return t.Resolved })
		}
		if *asJSON {
			return json.NewEncoder(stdout).Encode(threads)
		}
		line := func(indent string, c commentJSON) {
			who := "@" + c.Author
			if c.Agent {
				who += " (Shelley)"
			}
			fmt.Fprintf(stdout, "%s#%d %s, %s: %s\n", indent, c.ID, who, c.CreatedAt.Local().Format(time.DateTime), c.Body)
			for _, r := range c.Reactions {
				fmt.Fprintf(stdout, "%s   %s %s\n", indent, r.Emoji, strings.Join(r.By, ", "))
			}
		}
		shown := 0
		for _, t := range threads {
			shown++
			switch {
			case t.Quote != "":
				fmt.Fprintf(stdout, "on “%s” (block %s, version %d)", t.Quote, t.Block, t.Version)
			case t.Block != "":
				fmt.Fprintf(stdout, "on block %s: “%s” (version %d)", t.Block, t.BlockText, t.Version)
			default:
				fmt.Fprint(stdout, "on the whole page")
			}
			if t.Resolved {
				fmt.Fprint(stdout, " [resolved]")
			}
			fmt.Fprintln(stdout)
			line("  ", t)
			for _, r := range t.Replies {
				line("    ", r)
			}
			fmt.Fprintln(stdout)
		}
		if shown == 0 {
			fmt.Fprintln(stdout, "No open comments.")
		}
		return nil

	case "comment", "reply":
		block := fl.String("block", "", "block id to pin the comment to")
		quote := fl.String("quote", "", "words inside that block to highlight")
		research := fl.Bool("research", false, "this needs finding out in the conversation behind the page, not by you")
		pos := parse()
		body := map[string]any{"block": *block, "quote": *quote, "research": *research}
		if cmd == "reply" {
			if err := need(pos, 3, "PAGE ID TEXT"); err != nil {
				return err
			}
			id, err := strconv.ParseInt(strings.TrimPrefix(pos[1], "#"), 10, 64)
			if err != nil {
				return fmt.Errorf("bad comment id %q", pos[1])
			}
			body["parent_id"], body["body"] = id, pos[2]
		} else {
			if err := need(pos, 2, "PAGE [-block ID] [-quote WORDS] TEXT"); err != nil {
				return err
			}
			body["body"] = pos[1]
		}
		path, err := page(pos[0], me.Name)
		if err != nil {
			return err
		}
		var out commentJSON
		if err := c.Do(ctx, "POST", path+"/comments", body, &out); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Posted as #%d.\n", out.ID)
		return nil

	case "records":
		collection := fl.String("collection", "", "only this collection")
		asJSON := fl.Bool("json", false, "print JSON")
		pos := parse()
		if err := need(pos, 1, "PAGE [-collection C] [-json]"); err != nil {
			return err
		}
		path, err := page(pos[0], me.Name)
		if err != nil {
			return err
		}
		var records []Record
		if err := c.Do(ctx, "GET", path+"/records?collection="+url.QueryEscape(*collection), nil, &records); err != nil {
			return err
		}
		if *asJSON {
			return json.NewEncoder(stdout).Encode(records)
		}
		for _, r := range records {
			fmt.Fprintf(stdout, "#%d %s @%s, %s: %s\n", r.ID, r.Collection, r.Author, r.UpdatedAt.Local().Format(time.DateTime), r.Data)
		}
		if len(records) == 0 {
			fmt.Fprintln(stdout, "No records.")
		}
		return nil

	case "record":
		pos := parse()
		if len(pos) < 3 || (pos[0] != "add" && pos[0] != "delete") {
			return fmt.Errorf("usage: spacecat record add PAGE COLLECTION KEY=VALUE... | record delete PAGE ID")
		}
		path, err := page(pos[1], me.Name)
		if err != nil {
			return err
		}
		if pos[0] == "delete" {
			return c.Do(ctx, "DELETE", path+"/records/"+pos[2], nil, nil)
		}
		data := map[string]string{}
		for _, kv := range pos[3:] {
			k, v, ok := strings.Cut(kv, "=")
			if !ok {
				return fmt.Errorf("%q is not KEY=VALUE", kv)
			}
			data[k] = v
		}
		var r Record
		if err := c.Do(ctx, "POST", path+"/records", map[string]any{"collection": pos[2], "data": data}, &r); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "#%d %s\n", r.ID, r.Data)
		return nil

	case "notices":
		clear := fl.Bool("clear", false, "mark them all read")
		parse()
		if *clear {
			return c.Do(ctx, "POST", "/api/notices/seen", nil, nil)
		}
		var notices []client.Notice
		if err := c.Do(ctx, "GET", "/api/notices", nil, &notices); err != nil {
			return err
		}
		for _, n := range notices {
			fmt.Fprintf(stdout, "%s  %s\n  %s\n", n.CreatedAt.Local().Format(time.DateTime), n.Text(), n.URL)
			if n.Kind == "comment" || n.Kind == "reply" || n.Kind == "mention" || n.Kind == "failed" {
				fmt.Fprintf(stdout, "  %s\n", n.Body)
			}
		}
		if len(notices) == 0 {
			fmt.Fprintln(stdout, "Nothing new.")
		}
		return nil

	case "look":
		pos := parse()
		if len(pos) == 0 {
			return fmt.Errorf("usage: spacecat look list|show|save|delete")
		}
		switch pos[0] {
		case "list":
			var looks []sharedb.Look
			if err := c.Do(ctx, "GET", "/api/looks", nil, &looks); err != nil {
				return err
			}
			for _, l := range looks {
				first, _, _ := strings.Cut(strings.TrimSpace(strings.TrimLeft(l.Body, "# ")), "\n")
				fmt.Fprintf(stdout, "@%s/%s\t%s\n", l.Owner, l.Name, first)
			}
			if len(looks) == 0 {
				fmt.Fprintln(stdout, "No looks saved. `spacecat guide looks` says how to write one.")
			}
			return nil
		case "show":
			if err := need(pos, 2, "show NAME|@owner/NAME"); err != nil {
				return err
			}
			owner, name, ok := strings.Cut(strings.TrimPrefix(pos[1], "@"), "/")
			if !ok {
				owner, name = me.Name, pos[1]
			}
			var l sharedb.Look
			if err := c.Do(ctx, "GET", "/api/looks/"+url.PathEscape(owner)+"/"+url.PathEscape(name), nil, &l); err != nil {
				return err
			}
			fmt.Fprintln(stdout, strings.TrimSpace(l.Body))
			return nil
		case "save":
			if err := need(pos, 3, "save NAME FILE"); err != nil {
				return err
			}
			var data []byte
			var err error
			if pos[2] == "-" {
				data, err = io.ReadAll(stdin)
			} else {
				data, err = os.ReadFile(pos[2])
			}
			if err != nil {
				return err
			}
			if err := c.Do(ctx, "PUT", "/api/looks/"+url.PathEscape(pos[1]), map[string]string{"body": string(data)}, nil); err != nil {
				return err
			}
			fmt.Fprintf(stdout, "Saved @%s/%s. Every user of this machine can read it.\n", me.Name, pos[1])
			return nil
		case "delete":
			if err := need(pos, 2, "delete NAME"); err != nil {
				return err
			}
			return c.Do(ctx, "DELETE", "/api/looks/"+url.PathEscape(pos[1]), nil, nil)
		}
		return fmt.Errorf("usage: spacecat look list|show|save|delete")
	}
	fmt.Fprint(stderr, cliUsage)
	return ErrUsage
}

// audience says who can open a page.
func audience(a artifactJSON) string {
	switch {
	case a.Access != "restricted":
		return "open to " + a.Access
	case len(a.People) > 1:
		return "shared with @" + strings.Join(a.People[1:], ", @")
	}
	return "private to @" + a.Owner
}

// readPage reads what a publish of src would hold: one file, or a folder,
// with a folder of sections packed into its one page.
func readPage(src string) (map[string][]byte, error) {
	files := map[string][]byte{}
	info, err := os.Stat(src)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		files[filepath.Base(src)], err = os.ReadFile(src)
		return files, err
	}
	err = filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			if d != nil && d.IsDir() && strings.HasPrefix(d.Name(), ".") && p != src {
				return filepath.SkipDir
			}
			return err
		}
		rel, _ := filepath.Rel(src, p)
		files[filepath.ToSlash(rel)], err = os.ReadFile(p)
		return err
	})
	if err != nil {
		return nil, err
	}
	return packSite(files)
}
