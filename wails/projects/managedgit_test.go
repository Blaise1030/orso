package projects

// src/projects/mod.rs managed-git tests.

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
	"github.com/Blaise1030/orso/wails/platform/gittest"
)

func localName(dir string) string {
	cmd := exec.Command("git", "config", "--local", "user.name")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func TestWhileGitDownloadsApplyingAnIdentityWritesNothingAndSaysSo(t *testing.T) {
	tmp := t.TempDir()
	reg := openReg(t, tmp, false)
	info := must(reg.Create("Site"))
	gittest.Use(t, platform.NotReadyGit())
	ada := Identity{Name: "Ada", Email: "ada@example.com"}

	first := reg.ApplyIdentity(ada)
	again := reg.ApplyIdentity(ada)

	if first || again {
		t.Fatal(first, again)
	}
	if reg.gitWait.Lines() != 1 {
		t.Fatal(reg.gitWait.Lines())
	}
	if name := localName(filepath.Join(tmp, info.ID)); name != "orso" {
		t.Fatal(name)
	}
}

func TestCreateRunsTheProcessWideGit(t *testing.T) {
	tmp := t.TempDir()
	reg := openReg(t, tmp, false)
	fake := gittest.UseFake(t)

	info := must(reg.Create("Site"))

	dir := filepath.Join(tmp, info.ID)
	for _, command := range []string{"init -b main", "add -A", "commit -m"} {
		if !fake.Ran(dir, command) {
			t.Fatalf("git %s: %v", command, fake.CallsIn(dir))
		}
	}
}

func TestWhileGitDownloadsTheIdentityScanWaitsAndRunsOnceGitIsReady(t *testing.T) {
	tmp := t.TempDir()
	reg := openReg(t, tmp, false)
	var dirs []string
	for _, name := range []string{"One", "Two"} {
		dir := filepath.Join(tmp, must(reg.Create(name)).ID)
		// A project from before per-repo identities.
		gitCLI(t, dir, "config", "--local", "--unset", "user.name")
		gitCLI(t, dir, "config", "--local", "--unset", "user.email")
		dirs = append(dirs, dir)
	}
	stale := Identity{Name: "Stale", Email: "stale@example.com"}
	events := &platform.EventBus{}
	gittest.Use(t, platform.NotReadyGit())
	// Who authors commits is read again when git is ready: it may have changed meanwhile.
	task := reg.RescanWhenGitReady(events, func() Identity { return Identity{Name: "Ada", Email: "ada@example.com"} })
	defer task.Stop()

	reg.EnsureIdentities(stale)
	reg.EnsureIdentities(stale)

	if reg.gitWait.Lines() != 1 {
		t.Fatal("logged once for both scans:", reg.gitWait.Lines())
	}
	for _, dir := range dirs {
		if localName(dir) != "" {
			t.Fatal("set while git downloads")
		}
	}
	fake := gittest.New(t)
	platform.SetGitBin(platform.ManagedGit(fake.Launcher))
	events.Emit(platform.GitReady, nil)
	deadline := time.Now().Add(30 * time.Second)
	for localName(dirs[0]) != "Ada" || localName(dirs[1]) != "Ada" {
		if time.Now().After(deadline) {
			t.Fatal("the scan never ran again:", localName(dirs[0]), localName(dirs[1]))
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !fake.Ran(dirs[0], "config --local user.name Ada") {
		t.Fatal(fake.CallsIn(dirs[0]))
	}
}
