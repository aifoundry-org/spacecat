package spacecat

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/aifoundry-org/spacecat/client"
)

// What a Shelley that knows nothing of spacecat needs: `deliver` posts
// comments into conversations with the `shelley client` command, Shelley's
// end-of-turn hook runs `turn-ended`, and `setup` installs both and the skill.

//go:embed skill/SKILL.md
var sharingSkill []byte

// shelleyCmd runs the shelley command and returns what it printed.
func shelleyCmd(ctx context.Context, shelley string, args ...string) ([]byte, error) {
	var out, errb bytes.Buffer
	cmd := exec.CommandContext(ctx, shelley, args...)
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(errb.String()); msg != "" {
			return nil, fmt.Errorf("%s", msg)
		}
		return nil, err
	}
	return out.Bytes(), nil
}

// deliver hands every comment that asks @shelley to its conversation, until
// ctx ends. One that Shelley does not take is reported on the page.
func deliver(ctx context.Context, c *client.Client, shelley string, log io.Writer) error {
	for {
		var got []client.Mention
		if err := c.Do(ctx, "GET", "/api/inbox?wait=55", nil, &got); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		for _, m := range got {
			_, failure := shelleyCmd(ctx, shelley, "client", "chat", "-c", m.ConversationID, "-p", m.Text())
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err := c.Do(ctx, "POST", "/api/inbox/ack", map[string]int64{"id": m.ID}, nil); err != nil {
				return err
			}
			if failure == nil {
				fmt.Fprintf(log, "comment %d on @%s/%s → conversation %s\n", m.ID, m.Owner, m.Slug, m.ConversationID)
				continue
			}
			fmt.Fprintf(log, "comment %d on @%s/%s: %v\n", m.ID, m.Owner, m.Slug, failure)
			done := map[string]any{"conversation_id": m.ConversationID, "id": m.ID, "error": "Shelley could not be reached: " + failure.Error()}
			if err := c.Do(ctx, "POST", "/api/inbox/done", done, nil); err != nil {
				return err
			}
		}
	}
}

// turnEnded reports the end of a turn, as Shelley's end-of-turn hook tells
// it on stdin. A turn that ended without words is looked up: if its
// conversation ends in an error, that is why its comments went unanswered.
func turnEnded(ctx context.Context, c *client.Client, shelley string, event io.Reader) error {
	var ev struct {
		ConversationID string `json:"conversation_id"`
		FinalResponse  string `json:"final_response"`
	}
	if err := json.NewDecoder(event).Decode(&ev); err != nil || ev.ConversationID == "" {
		return fmt.Errorf("turn-ended reads the event of Shelley's end-of-turn hook on stdin")
	}
	done := map[string]string{"conversation_id": ev.ConversationID}
	if ev.FinalResponse == "" {
		out, err := shelleyCmd(ctx, shelley, "client", "read", ev.ConversationID)
		if err != nil {
			return err
		}
		done["error"] = lastError(out)
	}
	return c.Do(ctx, "POST", "/api/inbox/done", done, nil)
}

// lastError is the text of the error a conversation ends in, if it does.
func lastError(transcript []byte) string {
	var failure string
	sc := bufio.NewScanner(bytes.NewReader(transcript))
	sc.Buffer(nil, 64<<20)
	for sc.Scan() {
		var m struct{ Type, Text string }
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			continue
		}
		switch m.Type {
		case "error":
			failure = m.Text
		case "user", "agent":
			failure = ""
		}
	}
	return failure
}

const deliverUnit = `[Unit]
Description=spacecat: bring comments on shared pages to Shelley conversations

[Service]
ExecStart=%s deliver
Restart=always
RestartSec=5

[Install]
WantedBy=default.target
`

// setup installs, for the user running it, what ties a stock Shelley to
// spacecat. It never replaces a hook it did not write.
func setup(out io.Writer) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	line := self + " turn-ended"
	hook := filepath.Join(home, ".config/shelley/hooks/end-of-turn")
	if old, err := os.ReadFile(hook); err == nil && !strings.Contains(string(old), line) {
		return fmt.Errorf("%s exists and is not ours; add this line to it, fed the hook's stdin, and run setup again:\n  %s", hook, line)
	}
	files := []struct {
		path    string
		content string
		mode    os.FileMode
	}{
		{hook, "#!/bin/sh\n# Tells spacecat that a turn ended, so pages show comments as dealt with.\nexec " + line + "\n", 0o755},
		{filepath.Join(home, ".config/agents/skills/sharing/SKILL.md"), string(sharingSkill), 0o644},
		{filepath.Join(home, ".config/systemd/user/spacecat-deliver.service"), fmt.Sprintf(deliverUnit, self), 0o644},
	}
	for _, f := range files {
		if old, err := os.ReadFile(f.path); err == nil && string(old) == f.content {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(f.path, []byte(f.content), f.mode); err != nil {
			return err
		}
		fmt.Fprintln(out, "wrote", f.path)
	}
	fmt.Fprintln(out, "Now start bringing comments to conversations:\n  systemctl --user daemon-reload && systemctl --user enable --now spacecat-deliver")
	return nil
}
