package chat

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

// F4.2: the same names as the web app's chatDraftName (web/src/modules/changes/onDraft.test.ts),
// going by the typed words only.
func TestDraftName(t *testing.T) {
	for message, want := range map[string]string{
		"Make the homepage hero shorter and punchier please": "Make the homepage hero shorter and…",
		"  Fix\n\nthe   typo ":                               "Fix the typo",
		strings.Repeat("a", 40):                              strings.Repeat("a", 40),
		strings.Repeat("a", 41):                              strings.Repeat("a", 39) + "…",
		"Rewrite the pricing page introduction so readers":   "Rewrite the pricing page introduction s…",
		"Reorganise the documentation navigation b footers":  "Reorganise the documentation navigation…",
		strings.Repeat("🎉", 41):                              strings.Repeat("🎉", 39) + "…",
		"":                                                   "",
		"Shorter hero\n[page-context]\ntab: content\n[/page-context]":                                                "Shorter hero",
		"[page-context]\ntab: content\n[/page-context]\nShorter hero":                                                "Shorter hero",
		"Use this\n/Users/a/My\\ Site/attachments/0123456789abcdef.png":                                              "Use this",
		"Please review the attached file:\n/s/attachments/0123456789abcdef.png":                                      "",
		"Please review the attached files:\n/s/attachments/0123456789abcdef.png\n/s/attachments/0123456789abcdee.md": "",
	} {
		if got := draftName(message); got != want {
			t.Errorf("%q is named %q, want %q", message, got, want)
		}
	}
}

// A follow-up sent before the turn's edits are saved isn't what was saved.
func TestAnsweredIsTheMessageOfTheLastFinishedTurn(t *testing.T) {
	user := func(s string) Chunk { return Chunk{Type: UserText, Text: s} }
	end := Chunk{Type: TurnEnd}
	if got := answered([]Chunk{user("First"), end, user("Shorter hero"), {Type: TextDelta, Text: "Done"}, end, user("Now the footer")}); got != "Shorter hero" {
		t.Fatal(got)
	}
	if got := answered([]Chunk{user("First")}); got != "" {
		t.Fatal(got)
	}
}

// F4.3: a turn that saved edits is announced with its message; one that only talked isn't.
func TestATurnThatSavedSaysWhichMessageItAnswered(t *testing.T) {
	e := newEnv(t)
	dir := filepath.Join(e.root, "site")
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"commit", "-q", "--allow-empty", "-m", "init"}} {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	saved := make(chan string, 4)
	bus := &platform.EventBus{}
	WireTurnEnd(e.chats, TurnEndDeps{Events: bus, Projects: platform.ProjectMap{"site": {Dir: dir}}, StateDir: e.stateDir(),
		Saved: func(project, name string) { saved <- project + ": " + name }})
	id := e.createChat(t, "")
	// The announcement follows the commit, so waiting for it keeps the next edit out of this turn.
	edits := func(file, ask, want string) {
		t.Helper()
		must(0, os.WriteFile(filepath.Join(dir, file), []byte("edited by the agent\n"), 0o644))
		e.message(t, id, ask)
		select {
		case got := <-saved:
			if got != want {
				t.Fatal(got)
			}
		case <-time.After(20 * time.Second):
			t.Fatal("the save wasn't announced")
		}
	}
	edits("note.md", "Add a note about parking", "site: Add a note about parking")
	edits("hero.md", "Make the homepage hero shorter and punchier please", "site: Make the homepage hero shorter and…")
	e.message(t, id, "What is on the homepage?")
	select {
	case got := <-saved:
		t.Fatal("a turn that only talked was announced: ", got)
	case <-time.After(time.Second):
	}
}
