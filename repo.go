package spacecat

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// repo is one page's bare git repository: its files and their history.
// Each commit on main is a version, numbered from 1 in order. Anything git
// can read these with, can; the service only ever adds commits.
type repo string

// metaFile is the page's title and description as of a version. It travels
// with the files but is not one of them.
const metaFile = ".share.json"

type meta struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

// version is one commit on a page's main branch.
type version struct {
	Number    int64
	Commit    string
	Author    string
	Agent     bool // made by the author's Shelley
	Message   string
	CreatedAt time.Time
}

// viaShelley ends the message of a commit made by a person's Shelley.
const viaShelley = "\n\nVia: Shelley"

func (r repo) git(ctx context.Context, stdin []byte, env []string, args ...string) ([]byte, error) {
	var out bytes.Buffer
	err := r.run(ctx, bytes.NewReader(stdin), &out, env, args...)
	return out.Bytes(), err
}

func (r repo) run(ctx context.Context, stdin io.Reader, stdout io.Writer, env []string, args ...string) error {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = append([]string{"GIT_DIR=" + string(r), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "PATH=" + os.Getenv("PATH")}, env...)
	cmd.Stdin, cmd.Stdout = stdin, stdout
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// checkPush says whether commit, pushed by v, may follow parent ("" for
// none) as the next version, and returns the title and description it
// gives the page.
func (r repo) checkPush(ctx context.Context, commit, parent string, v Viewer) (meta, error) {
	var m meta
	raw, err := r.git(ctx, nil, nil, "cat-file", "commit", commit)
	if err != nil {
		return m, errf(400, "bad_request", "%s is not a commit.", commit)
	}
	header, msg, _ := strings.Cut(string(raw), "\n\n")
	var parents []string
	var author string
	for _, line := range strings.Split(header, "\n") {
		if p, ok := strings.CutPrefix(line, "parent "); ok {
			parents = append(parents, p)
		}
		if a, ok := strings.CutPrefix(line, "author "); ok {
			author, _, _ = strings.Cut(a, " <")
		}
	}
	if want := slices.DeleteFunc([]string{parent}, func(p string) bool { return p == "" }); !slices.Equal(parents, want) {
		return m, errf(409, "conflict", "Push one commit on top of the newest version: squash yours into one (git reset --soft origin/main, then git commit), or git pull --rebase first.")
	}
	if author != v.Name {
		return m, errf(403, "forbidden", "The commit's author is %q, and a version you push must be yours: set user.name to %s, then git commit --amend --reset-author.", author, v.Name)
	}
	if v.Agent && !strings.HasSuffix(strings.TrimSpace(msg), strings.TrimSpace(viaShelley)) {
		return m, errf(400, "bad_request", "End the commit message with the trailer \"Via: Shelley\": git commit --amend --trailer \"Via: Shelley\".")
	}
	tree, err := r.git(ctx, nil, nil, "ls-tree", "-r", "-z", commit)
	if err != nil {
		return m, err
	}
	for _, e := range strings.Split(strings.TrimSuffix(string(tree), "\x00"), "\x00") {
		if mode, _, _ := strings.Cut(e, " "); mode != "100644" && mode != "100755" {
			return m, errf(400, "bad_request", "Only plain files make a page, and %q is not one.", e[strings.Index(e, "\t")+1:])
		}
	}
	data, err := r.git(ctx, nil, nil, "cat-file", "blob", commit+":"+metaFile)
	if err != nil || json.Unmarshal(data, &m) != nil || m.Title == "" {
		return m, errf(400, "bad_request", "Keep %s, with the page's \"title\" and \"description\", in the commit.", metaFile)
	}
	return m, nil
}

// contents reads every file of a commit but the meta file.
func (r repo) contents(ctx context.Context, commit string) (map[string][]byte, error) {
	names, err := r.files(ctx, commit)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for _, n := range names {
		if files[n], err = r.git(ctx, nil, nil, "cat-file", "blob", commit+":"+n); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// uploadPack is git's side of a clone or fetch over smart HTTP: the refs
// (advertise) or the pack a client's wants and haves ask for. Only main is
// offered; the draft and anything else stay hidden.
func (r repo) uploadPack(ctx context.Context, in io.Reader, out io.Writer, advertise bool) error {
	args := []string{"-c", "transfer.hideRefs=refs/", "-c", "transfer.hideRefs=!refs/heads/main", "upload-pack", "--stateless-rpc", "--strict"}
	if advertise {
		args = append(args, "--advertise-refs")
	}
	return r.run(ctx, in, out, nil, append(args, string(r))...)
}

func (r repo) exists() bool {
	_, err := os.Stat(string(r))
	return err == nil
}

// head is the newest commit, or "" for a page with no version yet.
func (r repo) head(ctx context.Context) (string, error) {
	if !r.exists() {
		return "", nil
	}
	out, err := r.git(ctx, nil, nil, "for-each-ref", "--format=%(objectname)", "refs/heads/main")
	return strings.TrimSpace(string(out)), err
}

// versions lists the page's versions, oldest first.
func (r repo) versions(ctx context.Context) ([]version, error) {
	head, err := r.head(ctx)
	if err != nil || head == "" {
		return nil, err
	}
	out, err := r.git(ctx, nil, nil, "log", "--first-parent", "--reverse", "-z", "--format=%H%x1f%an%x1f%aI%x1f%B", head)
	if err != nil {
		return nil, err
	}
	var vs []version
	for i, rec := range strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		f := strings.SplitN(rec, "\x1f", 4)
		when, err := time.Parse(time.RFC3339, f[2])
		if err != nil {
			return nil, err
		}
		msg, agent := strings.CutSuffix(strings.TrimSpace(f[3]), strings.TrimSpace(viaShelley))
		vs = append(vs, version{Number: int64(i + 1), Commit: f[0], Author: f[1], Agent: agent, Message: strings.TrimSpace(msg), CreatedAt: when})
	}
	return vs, nil
}

// files lists the paths of a commit's files.
func (r repo) files(ctx context.Context, commit string) ([]string, error) {
	out, err := r.git(ctx, nil, nil, "ls-tree", "-r", "-z", "--name-only", commit)
	if err != nil {
		return nil, err
	}
	names := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	return slices.DeleteFunc(names, func(n string) bool { return n == metaFile }), nil
}

// file returns one file of a commit; ok is false if it has no such file.
func (r repo) file(ctx context.Context, commit, path string) (data []byte, ok bool, err error) {
	if path == metaFile || !fs.ValidPath(path) {
		return nil, false, nil
	}
	names, err := r.files(ctx, commit)
	if err != nil || !slices.Contains(names, path) {
		return nil, false, err
	}
	data, err = r.git(ctx, nil, nil, "cat-file", "blob", commit+":"+path)
	return data, err == nil, err
}

// propose writes files as a commit on top of parent ("" for the first) and
// returns it. Nothing points at the commit until advance accepts it.
func (r repo) propose(ctx context.Context, parent string, files map[string][]byte, m meta, author Viewer, message string, when time.Time) (string, error) {
	if !r.exists() {
		if err := os.MkdirAll(filepath.Dir(string(r)), 0o700); err != nil {
			return "", err
		}
		if _, err := r.git(ctx, nil, nil, "init", "--quiet", "--bare", "--initial-branch=main", string(r)); err != nil {
			return "", err
		}
	}
	mj, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return "", err
	}
	var index bytes.Buffer
	add := func(path string, data []byte) error {
		sum, err := r.git(ctx, data, nil, "hash-object", "-w", "--stdin")
		fmt.Fprintf(&index, "100644 %s\t%s\x00", bytes.TrimSpace(sum), path)
		return err
	}
	if err := add(metaFile, append(mj, '\n')); err != nil {
		return "", err
	}
	for path, data := range files {
		if err := add(path, data); err != nil {
			return "", err
		}
	}
	tmp, err := os.CreateTemp(string(r), "index-*")
	if err != nil {
		return "", err
	}
	tmp.Close()
	os.Remove(tmp.Name()) // git wants to create it itself
	defer os.Remove(tmp.Name())
	env := []string{"GIT_INDEX_FILE=" + tmp.Name()}
	if _, err := r.git(ctx, index.Bytes(), env, "update-index", "-z", "--index-info"); err != nil {
		return "", err
	}
	tree, err := r.git(ctx, nil, env, "write-tree")
	if err != nil {
		return "", err
	}
	return r.commitTree(ctx, strings.TrimSpace(string(tree)), parent, author, message, when)
}

// reproposes an old commit's tree as a new commit on top of parent.
func (r repo) repropose(ctx context.Context, parent, old string, author Viewer, message string) (string, error) {
	return r.commitTree(ctx, old+"^{tree}", parent, author, message, time.Now())
}

func (r repo) commitTree(ctx context.Context, tree, parent string, author Viewer, message string, when time.Time) (string, error) {
	if message == "" {
		message = "Published"
	}
	if author.Agent {
		message += viaShelley
	}
	date := when.Format(time.RFC3339)
	host, err := os.Hostname()
	if err != nil {
		return "", err
	}
	env := []string{
		"GIT_AUTHOR_NAME=" + author.Name, "GIT_AUTHOR_EMAIL=" + author.Name + "@" + host, "GIT_AUTHOR_DATE=" + date,
		"GIT_COMMITTER_NAME=spacecat", "GIT_COMMITTER_EMAIL=spacecat@" + host, "GIT_COMMITTER_DATE=" + date,
	}
	args := []string{"commit-tree", tree, "-F", "-"}
	if parent != "" {
		args = append(args, "-p", parent)
	}
	out, err := r.git(ctx, []byte(message+"\n"), env, args...)
	return strings.TrimSpace(string(out)), err
}

// sameTree reports whether two commits hold the same files and description.
func (r repo) sameTree(ctx context.Context, a, b string) (bool, error) {
	out, err := r.git(ctx, nil, nil, "rev-parse", a+"^{tree}", b+"^{tree}")
	f := strings.Fields(string(out))
	return err == nil && f[0] == f[1], err
}

// advance moves main from parent to commit, and fails if main has moved.
func (r repo) advance(ctx context.Context, parent, commit string) error {
	if parent == "" {
		parent = strings.Repeat("0", 40)
	}
	_, err := r.git(ctx, nil, nil, "update-ref", "refs/heads/main", commit, parent)
	return err
}
