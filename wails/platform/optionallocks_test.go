package platform_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

// optionalLocks is GIT_OPTIONAL_LOCKS as the git process sees it, through a shell alias.
var optionalLocks = []string{"-c", "alias.optlocks=!printenv GIT_OPTIONAL_LOCKS || true", "optlocks"}

// Breaks if daemon git takes optional locks: a read-only `git status` (change polling) would
// hold .git/index.lock and a checkpoint taking it at the same moment fails with "File exists".
func TestGitRunsWithoutOptionalLocks(t *testing.T) {
	t.Setenv("GIT_OPTIONAL_LOCKS", "1") // the daemon's own value must not decide the result
	for name, env := range map[string][]string{"no env": nil, "extra env": {"ORSO_TEST=1"}} {
		out, err := platform.Git(t.TempDir(), "", env, optionalLocks...)
		if err != nil {
			t.Fatal(name, err)
		}
		if got := strings.TrimSpace(out); got != "0" {
			t.Errorf("%s: GIT_OPTIONAL_LOCKS = %q, want 0", name, got)
		}
	}
}

func TestGitCommandRunsWithoutOptionalLocks(t *testing.T) {
	t.Setenv("GIT_OPTIONAL_LOCKS", "1") // the daemon's own value must not decide the result
	cmd, err := platform.GitCommand(optionalLocks...)
	if err != nil {
		t.Fatal(err)
	}
	cmd.Dir = t.TempDir()
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(out)); got != "0" {
		t.Errorf("GIT_OPTIONAL_LOCKS = %q, want 0", got)
	}
}

// Breaks if change polling's `git status` still holds .git/index.lock now and then, the race
// that failed checkpoints with "index.lock: File exists". Before the fix, a quarter of tries.
func TestStatusLeavesIndexLockFree(t *testing.T) {
	repo := signingRepo(t, false, "true")
	lock := filepath.Join(repo, ".git", "index.lock")
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 100; i++ {
			now := time.Now()
			_ = os.Chtimes(filepath.Join(repo, "a.md"), now, now) // a stale index makes status refresh it
			_, _ = platform.Run(repo, "status", "--porcelain")
		}
	}()
	tries, busy := 0, 0
	for running := true; running; tries++ {
		select {
		case <-done:
			running = false
		default:
		}
		f, err := os.OpenFile(lock, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			busy++
			continue
		}
		f.Close()
		_ = os.Remove(lock)
	}
	if busy > 0 {
		t.Errorf("index.lock was busy %d of %d tries while git status ran", busy, tries)
	}
}
