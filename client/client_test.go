package client_test

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aifoundry-org/spacecat/client"
	"github.com/aifoundry-org/spacecat/spacecattest"
)

// Programs that only talk to the service import this package and nothing
// else of ours, so it must stay free of what the service itself needs.
func TestOnlyTheStandardLibrary(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(out)); got != "github.com/aifoundry-org/spacecat/client" {
		t.Fatalf("the client package depends on:\n%s", got)
	}
}

func TestClient(t *testing.T) {
	ctx := context.Background()
	c := client.Dial(spacecattest.Start(t, "ann").Socket)
	var me struct {
		Name  string
		Agent bool
		API   int
	}
	if err := c.Do(ctx, "GET", "/api/me", nil, &me); err != nil {
		t.Fatal(err)
	}
	if me.Name != "ann" || !me.Agent || me.API != client.APIVersion {
		t.Fatalf("me: %+v", me)
	}
	err := c.Do(ctx, "GET", "/api/a/ann/nope", nil, nil)
	var e *client.Error
	if !errors.As(err, &e) || e.Code != "not_found" || e.Error() == "" {
		t.Fatalf("got %v", err)
	}
	raw, err := c.Raw(ctx, "GET", "/api/artifacts", nil)
	if err != nil || strings.TrimSpace(string(raw)) != "[]" {
		t.Fatalf("raw: %q %v", raw, err)
	}

	gone := client.Dial(filepath.Join(t.TempDir(), "none.sock"))
	err = gone.Do(ctx, "GET", "/api/me", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "not reachable") || !strings.Contains(err.Error(), "none.sock") {
		t.Fatalf("got %v", err)
	}
}

func TestSocketPath(t *testing.T) {
	t.Setenv("SPACECAT_SOCKET", "/somewhere/else.sock")
	if client.SocketPath() != "/somewhere/else.sock" {
		t.Fatal(client.SocketPath())
	}
	t.Setenv("SPACECAT_SOCKET", "")
	if client.SocketPath() != client.DefaultSocket {
		t.Fatal(client.SocketPath())
	}
}

func TestSlugFor(t *testing.T) {
	for title, want := range map[string]string{
		"Hello, World!": "hello-world",
		"Arguing the chip into existence · interdisciplinary co-design, 2017–2024": "arguing-the-chip-into-existence",
		"":                      "",
		strings.Repeat("a", 60): strings.Repeat("a", 40),
	} {
		if got := client.SlugFor(title); got != want {
			t.Errorf("%q: got %q, want %q", title, got, want)
		}
	}
}

func TestNoticeText(t *testing.T) {
	for kind, want := range map[string]string{
		"comment": "@bob commented on “T”", "reply": "@bob replied on “T”", "mention": "@bob mentioned you on “T”",
		"failed": "@bob could not answer a comment on “T”", "shared": "@bob shared “T” with you", "record": "@bob answered “T”",
	} {
		if got := (client.Notice{Kind: kind, Actor: "bob", Title: "T"}).Text(); got != want {
			t.Errorf("%s: %q", kind, got)
		}
	}
	if got := (client.Notice{Kind: "reply", Actor: "bob", Agent: true, Title: "T"}).Text(); got != "@bob's Shelley replied on “T”" {
		t.Error(got)
	}
}

func TestGitURL(t *testing.T) {
	if got := client.GitURL("https://share.test", "ann", "plan b"); got != "https://share.test/git/@ann/plan%20b.git" {
		t.Fatal(got)
	}
}
