package github

// src/github managed-git tests.

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
	"github.com/Blaise1030/orso/wails/platform/gittest"
)

func TestGlobalGitIdentityRunsTheProcessWideGit(t *testing.T) {
	global := filepath.Join(t.TempDir(), "gitconfig")
	os.WriteFile(global, []byte("[user]\n\tname = Ada\n\temail = ada@example.com\n"), 0o644)
	fake := gittest.UseFake(t)

	identity := globalGitIdentity(global)

	if identity == nil || *identity != (Identity{Name: "Ada", Email: "ada@example.com"}) {
		t.Fatal(identity)
	}
	here, _ := os.Getwd()
	if !fake.Ran(here, "config --global --get user.email") {
		t.Fatal(fake.CallsIn(here))
	}
}

func TestWhileGitDownloadsTheGlobalGitIdentityIsNotCached(t *testing.T) {
	dir := t.TempDir()
	cfg := testCfg()
	cfg.GhPath = writeGh(t, dir, okGh)
	cfg.GitGlobalConfig = filepath.Join(dir, "gitconfig")
	os.WriteFile(cfg.GitGlobalConfig, []byte("[user]\n\tname = Ada Lovelace\n\temail = ada@lovelace.example\n"), 0o644)
	auth := Open(cfg, dir)
	gittest.Use(t, platform.NotReadyGit())
	if waiting := auth.Identity(); waiting.Email != "42+ada@users.noreply.github.com" {
		t.Fatal(waiting)
	}

	platform.SetGitBin(platform.SystemGit())

	// Read again at once, not a minute later.
	if got := auth.Identity(); got != (Identity{Name: "Ada Lovelace", Email: "ada@lovelace.example"}) {
		t.Fatal(got)
	}
}

// waitingProjects is projects whose git is still downloading.
type waitingProjects struct{ calls int }

func (w *waitingProjects) ApplyIdentity(Identity) bool { w.calls++; return false }

func TestWhileGitDownloadsAnIdentityIsNotRecordedAsApplied(t *testing.T) {
	dir := t.TempDir()
	cfg := testCfg()
	cfg.GhPath = writeGh(t, dir, okGh)
	cfg.GitGlobalConfig = filepath.Join(dir, "none")
	auth := Open(cfg, dir)
	projects := &waitingProjects{}

	ApplyCurrent(auth, projects)
	ApplyCurrent(auth, projects)

	// Not recorded, so the next status call tries again.
	if auth.applied != nil || projects.calls != 2 {
		t.Fatal(auth.applied, projects.calls)
	}
}
