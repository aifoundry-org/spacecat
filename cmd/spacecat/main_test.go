package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"testing"

	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/tailcfg"

	"github.com/aifoundry-org/spacecat"
	"github.com/aifoundry-org/spacecat/client"
)

// The daemon as it runs: agents on the socket are the user the kernel
// names, browsers on a -dev listener are the user it was started for.
func TestServe(t *testing.T) {
	dir := t.TempDir()
	socket := filepath.Join(dir, "s.sock")
	ctx, cancel := context.WithCancel(context.Background())
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	svc, err := start(ctx, config{dir: filepath.Join(dir, "state"), socket: socket, baseURL: "http://share.test", dev: []string{"127.0.0.1:0=ann"}})
	if err != nil {
		t.Fatal(err)
	}
	// Whoever reads the service's log learns the step each user takes.
	if !strings.Contains(logged.String(), "each user of this machine runs `spacecat setup`") {
		t.Fatalf("the log does not point to setup:\n%s", logged.String())
	}
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := spacecat.Run(ctx, client.Dial(socket), []string{"whoami"}, nil, &out, &out); err != nil {
		t.Fatal(err)
	}
	if want := "@" + me.Username + "\nbrowsers: http://share.test\ngit: http://" + svc.dev[0] + "\n"; out.String() != want {
		t.Fatalf("got %q, want %q", out.String(), want)
	}
	if info, err := os.Stat(socket); err != nil || info.Mode().Perm() != 0o666 {
		t.Fatalf("socket: %v %v", info.Mode(), err)
	}

	// A page's script, which a browser marks cross-site, cannot use the API.
	res, err := http.Get("http://" + svc.dev[0] + "/api/me")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatalf("a request not marked same-origin got %d", res.StatusCode)
	}
	req, _ := http.NewRequest("GET", "http://"+svc.dev[0]+"/api/me", nil)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var who struct {
		Name  string
		Agent bool
	}
	json.NewDecoder(res.Body).Decode(&who)
	res.Body.Close()
	if who.Name != "ann" || who.Agent {
		t.Fatalf("the dev door says %+v", who)
	}
	res, err = http.Get("http://" + svc.dev[0] + "/")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatalf("shell: %d %q", res.StatusCode, res.Header.Get("Content-Security-Policy"))
	}

	cancel()
	if err := svc.wait(); err != nil {
		t.Fatal(err)
	}
	// A second start on the same state and socket works: nothing is left held.
	ctx2, cancel2 := context.WithCancel(context.Background())
	svc, err = start(ctx2, config{dir: filepath.Join(dir, "state"), socket: socket})
	if err != nil {
		t.Fatal(err)
	}
	cancel2()
	svc.wait()
}

func TestServeRefusesBadFlags(t *testing.T) {
	dir := t.TempDir()
	for _, dev := range []string{"127.0.0.1:0", "not-an-address=ann"} {
		if _, err := start(context.Background(), config{dir: dir, socket: filepath.Join(dir, "s.sock"), dev: []string{dev}}); err == nil {
			t.Errorf("-dev %q accepted", dev)
		}
	}
	if _, err := start(context.Background(), config{dir: dir, socket: filepath.Join(dir, "no", "such", "dir", "s.sock")}); err == nil {
		t.Error("a socket in a missing directory accepted")
	}
}

// On the tailnet only a device signed in as a person is somebody; a linked
// login is the UNIX user it was linked to.
func TestTailnetIdentity(t *testing.T) {
	ctx := context.Background()
	store, err := spacecat.OpenStore(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	srv := spacecat.NewServer(store, func() string { return "" })
	person := &apitype.WhoIsResponse{Node: &tailcfg.Node{}, UserProfile: &tailcfg.UserProfile{LoginName: "ann@example.com"}}
	v, err := tailnetViewer(ctx, srv, person)
	if err != nil || v.Name != "ann@example.com" || v.Login != "ann@example.com" || v.Agent {
		t.Fatalf("got %+v, %v", v, err)
	}
	for name, who := range map[string]*apitype.WhoIsResponse{
		"a tagged device": {Node: &tailcfg.Node{Tags: []string{"tag:server"}}, UserProfile: &tailcfg.UserProfile{LoginName: "ann@example.com"}},
		"no node":         {UserProfile: &tailcfg.UserProfile{LoginName: "ann@example.com"}},
		"no user":         {Node: &tailcfg.Node{}},
		"an empty login":  {Node: &tailcfg.Node{}, UserProfile: &tailcfg.UserProfile{}},
	} {
		if v, err := tailnetViewer(ctx, srv, who); err == nil {
			t.Errorf("%s was let in as %+v", name, v)
		}
	}
}

// Behind a sign-in proxy the browsers' address cannot carry git, so the
// service names another for programs on this machine: its first -dev
// door. spacecat clone goes there, so a thread's clone works.
func TestServeGitBase(t *testing.T) {
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	socket := filepath.Join(dir, "s.sock")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	svc, err := start(ctx, config{dir: filepath.Join(dir, "state"), socket: socket, baseURL: "https://proxy.invalid:8201", dev: []string{"127.0.0.1:0=" + me.Username}})
	if err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if err := spacecat.Run(ctx, client.Dial(socket), args, nil, &out, &out); err != nil {
			t.Fatalf("spacecat %s: %v\n%s", strings.Join(args, " "), err, out.String())
		}
		return out.String()
	}
	if got, want := run("whoami"), "browsers: https://proxy.invalid:8201\ngit: http://"+svc.dev[0]+"\n"; !strings.HasSuffix(got, want) {
		t.Fatalf("whoami: %q, want suffix %q", got, want)
	}
	page := filepath.Join(dir, "plan.md")
	os.WriteFile(page, []byte("# Plan\n\nShip it.\n"), 0o644)
	run("publish", page)
	run("clone", "plan", filepath.Join(dir, "clone"))
	if data, err := os.ReadFile(filepath.Join(dir, "clone", "plan.md")); err != nil || !strings.Contains(string(data), "Ship it.") {
		t.Fatalf("clone: %v %q", err, data)
	}
	cancel()
	svc.wait()
}
