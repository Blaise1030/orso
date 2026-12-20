package preview

// src/preview/snapshot_build.rs managed-git tests.

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
	"github.com/Blaise1030/orso/wails/platform/gittest"
)

func TestABuildRunsTheProcessWideGit(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	rev := fixture(t, repo, ".", writesDist)
	fake := gittest.UseFake(t)

	if err := Build(settings, repo, rev, filepath.Join(tmp, "previews/out"), time.Minute); err != nil {
		t.Fatal(err)
	}

	// The worktree is added, then removed, all with the process-wide git.
	for _, command := range []string{"worktree add", "worktree list", "worktree remove"} {
		if !fake.Ran(repo, command) {
			t.Fatalf("git %s: %v", command, fake.CallsIn(repo))
		}
	}
	if worktrees(t, repo) != 1 {
		t.Fatal("worktree left")
	}
}

func TestWhileGitDownloadsABuildIsTurnedAwayAndWritesNothing(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	rev := fixture(t, repo, ".", writesDist)
	base := filepath.Join(tmp, "previews")
	gittest.Use(t, platform.NotReadyGit())

	err := Build(settings, repo, rev, filepath.Join(base, "out"), time.Minute)

	if !platform.IsGitNotReady(err) {
		t.Fatalf("%v", err)
	}
	if _, err := os.Stat(base); err == nil {
		t.Fatal("a turned-away build left", base)
	}
	if worktrees(t, repo) != 1 {
		t.Fatal("worktree added")
	}
}

func TestSweepRunsTheProcessWideGit(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	fixture(t, repo, ".", writesDist)
	gitT(t, repo, "worktree", "add", "--detach", "-q", filepath.Join(tmp, "previews/orphan"), "HEAD")
	fake := gittest.UseFake(t)

	Sweep(repo, filepath.Join(tmp, "previews"), nil)

	if !fake.Ran(repo, "worktree remove") {
		t.Fatal(fake.CallsIn(repo))
	}
}
