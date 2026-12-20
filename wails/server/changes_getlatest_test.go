package server

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/assistant"
)

// F4.1: a Get latest that skipped the checked-out change during a turn leaves no to-do. When
// the turn ends nothing updates the change by itself; GET /api/changes/sync still says it's
// needed, and the writer's next Get latest brings the change up to date.
func TestTurnEndAfterASkippedGetLatestRunsNoUpdate(t *testing.T) {
	tmp := t.TempDir()
	projectsDir := filepath.Join(tmp, "projects")
	d := changesDaemon(t, projectsDir, changesNoGithub())
	info, err := d.registry.Create("Site")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(projectsDir, info.ID)
	changesGit(t, dir, "config", "user.name", "Ada")
	changesGit(t, dir, "config", "user.email", "ada@example.com")
	changesWrite(t, filepath.Join(dir, "page.md"), "old\n")
	changesGit(t, dir, "add", "-A")
	changesGit(t, dir, "commit", "-q", "-m", "base")
	changesGit(t, dir, "checkout", "-q", "-b", "content/page")
	changesWrite(t, filepath.Join(dir, "page.md"), "mine\n")
	changesGit(t, dir, "commit", "-q", "-am", "mine")
	changesGit(t, dir, "checkout", "-q", "main")
	changesWrite(t, filepath.Join(dir, "home.md"), "latest\n")
	changesGit(t, dir, "add", "-A")
	changesGit(t, dir, "commit", "-q", "-m", "latest")
	changesGit(t, dir, "checkout", "-q", "content/page")
	main := changesRev(t, dir, "main")

	// The assistant's turn runs until `go` exists, then edits a page, so the turn end checkpoints.
	gate := filepath.Join(tmp, "go")
	script := filepath.Join(tmp, "turn.sh")
	changesWrite(t, script, "touch '"+gate+".started'\nwhile [ ! -e '"+gate+"' ]; do sleep 0.05; done\necho edit >> page.md\n")
	agent, err := filepath.Abs("../chat/testdata/fake_agent.py")
	if err != nil {
		t.Fatal(err)
	}
	assistant.SetTestACPArgv("getlatest-turn", []string{"python3", agent, "sync:" + script})
	s, c := changesCall(t, d, "POST", "/api/chat/"+info.ID, map[string]any{"provider": "getlatest-turn"})
	chatID, _ := c["id"].(string)
	if s != 201 || chatID == "" {
		t.Fatal(s, c)
	}
	if s, v := changesCall(t, d, "POST", "/api/chat/"+info.ID+"/"+chatID+"/message", map[string]any{"text": "edit"}); s != 202 {
		t.Fatal(s, v)
	}
	changesWaitFor(t, "the turn to start", func() bool { _, err := os.Stat(gate + ".started"); return err == nil })

	s, v := changesCall(t, d, "POST", "/api/changes/update", map[string]any{"project": info.ID})
	skipped, _ := v["skipped"].(map[string]any)
	if s != 200 || skipped["branch"] != "content/page" {
		t.Fatal("Get latest did not skip the checked-out change:", s, v)
	}

	tip := changesRev(t, dir, "content/page")
	changesWrite(t, gate, "")
	changesWaitFor(t, "the turn-end checkpoint", func() bool { return changesRev(t, dir, "content/page") != tip })
	// The old turn-end catch-up ran within moments of the checkpoint; give one the chance to show
	// (a catch-up slower than this would slip past).
	time.Sleep(time.Second)
	if changesIsAncestor(dir, main, "content/page") {
		t.Fatal("the turn end updated the checked-out change by itself")
	}
	if s, v := changesCall(t, d, "GET", "/api/changes/sync?project="+info.ID, nil); s != 200 || v["needed"] != true {
		t.Fatal("Get latest is not offered after the turn:", s, v)
	}

	if s, v := changesCall(t, d, "POST", "/api/changes/update", map[string]any{"project": info.ID}); s != 200 || v["skipped"] != nil {
		t.Fatal(s, v)
	}
	if !changesIsAncestor(dir, main, "content/page") {
		t.Fatal("the writer's Get latest did not update the checked-out change")
	}
}

func changesRev(t *testing.T, dir, ref string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "rev-parse", ref).Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func changesIsAncestor(dir, ancestor, branch string) bool {
	return exec.Command("git", "-C", dir, "merge-base", "--is-ancestor", ancestor, branch).Run() == nil
}
