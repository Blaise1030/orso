package chat

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
	"github.com/Blaise1030/orso/wails/platform/gittest"
)

// tests/chat/chat.rs turn_end_appends_checkpoint_chunk, with the state.rs wiring (WireTurnEnd).
func TestTurnEndAppendsCheckpointChunk(t *testing.T) {
	e := newEnv(t)
	dir := filepath.Join(e.root, "site")
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"commit", "-q", "--allow-empty", "-m", "init"}} {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	bus := &platform.EventBus{}
	events, cancel := bus.Subscribe()
	defer cancel()
	WireTurnEnd(e.chats, TurnEndDeps{Events: bus, Projects: platform.ProjectMap{"site": {Dir: dir}}, StateDir: e.stateDir()})
	id := e.createChat(t, "")
	must(0, os.WriteFile(filepath.Join(dir, "note.md"), []byte("edited by the agent\n"), 0o644))
	e.message(t, id, "edit something")
	var cp map[string]any
	e.waitDetail(t, id, func(b map[string]any) bool {
		return hasChunk(b, func(c map[string]any) bool {
			if c["type"] == "checkpoint" {
				cp = c
			}
			return cp != nil
		})
	}, "checkpoint chunk")
	sha, _ := cp["sha"].(string)
	files, _ := cp["files"].([]any)
	if _, blocked := cp["blocked"]; sha == "" || len(files) != 1 || files[0] != "note.md" || blocked || cp["summary"] != "Add sitemap and robots" {
		t.Fatal(cp)
	}
	// The turn end refreshes Content but leaves the preview to hot reload (both would be sent
	// before the checkpoint, so they are queued by now).
	refreshed := false
	for drained := false; !drained; {
		select {
		case ev := <-events:
			if strings.Contains(ev, `"preview.reload"`) {
				t.Fatal("turn end remounted the preview:", ev)
			}
			refreshed = refreshed || strings.Contains(ev, `"content.refresh"`)
		default:
			drained = true
		}
	}
	if !refreshed {
		t.Fatal("turn end didn't refresh Content")
	}
	transcript := string(must(os.ReadFile(filepath.Join(e.stateDir(), e.project, "chats", id+".jsonl"))))
	if !strings.Contains(transcript, `"type":"checkpoint"`) {
		t.Fatal(transcript)
	}
}

// A checkpoint that can't be made (here: the signer refuses) says so in the chat, instead of
// the turn's edits silently staying uncommitted.
func TestATurnEndCheckpointThatFailsSaysWhyInTheChat(t *testing.T) {
	e := newEnv(t)
	dir := filepath.Join(e.root, "site")
	program, _ := gittest.FakeSigner(t, false)
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"commit", "-q", "--allow-empty", "-m", "init"},
		{"config", "user.name", "t"}, {"config", "user.email", "t@t"},
		{"config", "commit.gpgsign", "true"}, {"config", "gpg.program", program}} {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	WireTurnEnd(e.chats, TurnEndDeps{Events: &platform.EventBus{}, Projects: platform.ProjectMap{"site": {Dir: dir}}, StateDir: e.stateDir()})
	id := e.createChat(t, "")
	must(0, os.WriteFile(filepath.Join(dir, "note.md"), []byte("edited by the agent\n"), 0o644))
	e.message(t, id, "edit something")
	var cp map[string]any
	e.waitDetail(t, id, func(b map[string]any) bool {
		return hasChunk(b, func(c map[string]any) bool {
			if c["type"] == "checkpoint" {
				cp = c
			}
			return cp != nil
		})
	}, "checkpoint chunk")
	if blocked, _ := cp["blocked"].(string); !strings.HasPrefix(blocked, "Couldn't sign the commit: ") {
		t.Fatal(cp)
	}
}
