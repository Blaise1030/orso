package platform_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

// listedWorktrees is the paths `git worktree list` gives for repo, main worktree first.
func listedWorktrees(t *testing.T, repo string) []string {
	t.Helper()
	out, err := exec.Command("git", "-C", repo, "worktree", "list", "--porcelain").Output()
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, line := range strings.Split(string(out), "\n") {
		if p, ok := strings.CutPrefix(line, "worktree "); ok {
			paths = append(paths, p)
		}
	}
	return paths
}

func listed(paths []string, p string) bool {
	for _, q := range paths {
		if q == p {
			return true
		}
	}
	return false
}

// A user's worktree on an unplugged drive is offline: git keeps its entry, its folder is gone.
func TestRemoveWorktreesUnderRemovesOnlyThoseWorktreesAndKeepsTheUsersOfflineOne(t *testing.T) {
	root := t.TempDir()
	// Git lists worktrees by their real path; t.TempDir is behind a symlink on a Mac.
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	systemGit(t, repo, "init", "-q", "-b", "main")
	systemGit(t, repo, "commit", "-q", "--allow-empty", "-m", "base")
	for _, wt := range []string{"orso/live", "orso/gone/wt", "orso/broken", "drive/user"} {
		systemGit(t, repo, "worktree", "add", "--detach", "-q", filepath.Join(root, wt), "HEAD")
	}
	for _, gone := range []string{"orso/gone", "orso/broken/.git", "drive"} {
		if err := os.RemoveAll(filepath.Join(root, gone)); err != nil {
			t.Fatal(err)
		}
	}

	if err := platform.RemoveWorktreesUnder(repo, filepath.Join(root, "orso")); err != nil {
		t.Fatal(err)
	}

	paths := listedWorktrees(t, repo)
	if !listed(paths, filepath.Join(real, "drive/user")) {
		t.Fatal("forgot the user's offline worktree:", paths)
	}
	for _, wt := range []string{"orso/live", "orso/gone/wt", "orso/broken"} {
		if listed(paths, filepath.Join(real, wt)) {
			t.Fatal("kept the entry of", wt, paths)
		}
		if _, err := os.Stat(filepath.Join(root, wt)); err == nil {
			t.Fatal("kept the folder of", wt)
		}
	}
	if len(paths) != 2 {
		t.Fatal(paths)
	}
}

func TestRemoveWorktreesUnderNeverRemovesTheRepoItself(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	systemGit(t, repo, "init", "-q", "-b", "main")
	systemGit(t, repo, "commit", "-q", "--allow-empty", "-m", "base")

	_ = platform.RemoveWorktreesUnder(repo, root)

	if _, err := os.Stat(filepath.Join(repo, ".git")); err != nil {
		t.Fatal("removed the repo:", err)
	}
}
