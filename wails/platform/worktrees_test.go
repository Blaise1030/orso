package platform_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
	"github.com/Blaise1030/orso/wails/platform/gittest"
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
	// orso2 starts with "orso" but is not inside it.
	for _, wt := range []string{"orso/live", "orso/gone/wt", "orso/broken", "drive/user", "orso2/user"} {
		systemGit(t, repo, "worktree", "add", "--detach", "-q", filepath.Join(root, wt), "HEAD")
	}
	for _, gone := range []string{"orso/gone", "orso/broken/.git", "drive", "orso2"} {
		if err := os.RemoveAll(filepath.Join(root, gone)); err != nil {
			t.Fatal(err)
		}
	}
	// Callers may name the folder through a symlink.
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}

	if err := platform.RemoveWorktreesUnder(repo, filepath.Join(alias, "orso")); err != nil {
		t.Fatal(err)
	}

	paths := listedWorktrees(t, repo)
	for _, user := range []string{"drive/user", "orso2/user"} {
		if !listed(paths, filepath.Join(real, user)) {
			t.Fatal("forgot the user's offline worktree", user, paths)
		}
	}
	for _, wt := range []string{"orso/live", "orso/gone/wt", "orso/broken"} {
		if listed(paths, filepath.Join(real, wt)) {
			t.Fatal("kept the entry of", wt, paths)
		}
		if _, err := os.Stat(filepath.Join(root, wt)); err == nil {
			t.Fatal("kept the folder of", wt)
		}
	}
	if len(paths) != 3 {
		t.Fatal(paths)
	}
}

func TestRemoveWorktreesUnderRunsTheProcessWideGit(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	systemGit(t, repo, "init", "-q", "-b", "main")
	systemGit(t, repo, "commit", "-q", "--allow-empty", "-m", "base")
	systemGit(t, repo, "worktree", "add", "--detach", "-q", filepath.Join(root, "orso/wt"), "HEAD")
	fake := gittest.UseFake(t)

	if err := platform.RemoveWorktreesUnder(repo, filepath.Join(root, "orso")); err != nil {
		t.Fatal(err)
	}

	for _, command := range []string{"worktree list", "worktree remove"} {
		if !fake.Ran(repo, command) {
			t.Fatalf("git %s: %v", command, fake.CallsIn(repo))
		}
	}
}

func TestRemoveWorktreesUnderNeverRemovesTheRepoItself(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	systemGit(t, repo, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "page.md"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	systemGit(t, repo, "add", ".")
	systemGit(t, repo, "commit", "-q", "-m", "base")

	err := platform.RemoveWorktreesUnder(repo, root)

	for _, kept := range []string{".git", "page.md"} {
		if _, err := os.Stat(filepath.Join(repo, kept)); err != nil {
			t.Fatal("removed the repo:", err)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
}

// newRepo is a repo with one commit at root/repo.
func newRepo(t *testing.T, root string) string {
	t.Helper()
	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	systemGit(t, repo, "init", "-q", "-b", "main")
	systemGit(t, repo, "commit", "-q", "--allow-empty", "-m", "base")
	return repo
}

// Git lists the path in .git/worktrees/<name>/gitdir as it is, unnormalised; anything that can
// write to .git (an agent, say) can point it anywhere.
func TestRemoveWorktreesUnderSkipsAPathThatClimbsOutOfTheFolder(t *testing.T) {
	root := t.TempDir()
	repo := newRepo(t, root)
	victim := filepath.Join(root, "victim")
	systemGit(t, repo, "worktree", "add", "--detach", "-q", victim, "HEAD")
	if err := os.WriteFile(filepath.Join(victim, "precious.md"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ours := filepath.Join(root, "orso")
	if err := os.MkdirAll(ours, 0o755); err != nil {
		t.Fatal(err)
	}
	gitdir := filepath.Join(repo, ".git/worktrees/victim/gitdir")
	if err := os.WriteFile(gitdir, []byte(ours+"/../victim/.git\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_ = platform.RemoveWorktreesUnder(repo, ours)

	if _, err := os.Stat(filepath.Join(victim, "precious.md")); err != nil {
		t.Fatal("removed a worktree outside the folder:", err)
	}
	if len(listedWorktrees(t, repo)) != 2 {
		t.Fatal("forgot a worktree outside the folder")
	}
}

func TestRemoveWorktreesUnderDoesNotFollowAFolderThatIsASymlink(t *testing.T) {
	root := t.TempDir()
	repo := newRepo(t, root)
	mine := filepath.Join(root, "elsewhere/mine")
	systemGit(t, repo, "worktree", "add", "--detach", "-q", mine, "HEAD")
	if err := os.WriteFile(filepath.Join(mine, "draft.md"), []byte("unsaved\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// orso's folder, swapped for a link to the user's folder.
	ours := filepath.Join(root, "orso")
	if err := os.Symlink(filepath.Join(root, "elsewhere"), ours); err != nil {
		t.Fatal(err)
	}

	_ = platform.RemoveWorktreesUnder(repo, ours)

	if _, err := os.Stat(filepath.Join(mine, "draft.md")); err != nil {
		t.Fatal("removed the user's worktree through a symlink:", err)
	}
	if len(listedWorktrees(t, repo)) != 2 {
		t.Fatal("forgot the user's worktree through a symlink")
	}
}

func TestRemoveWorktreesUnderIgnoresAnEmptyOrRelativeFolder(t *testing.T) {
	root := t.TempDir()
	repo := newRepo(t, root)
	mine := filepath.Join(root, "drive/mine")
	systemGit(t, repo, "worktree", "add", "--detach", "-q", mine, "HEAD")
	if err := os.RemoveAll(filepath.Join(root, "drive")); err != nil {
		t.Fatal(err)
	}

	_ = platform.RemoveWorktreesUnder(repo, "", "drive", ".")

	if len(listedWorktrees(t, repo)) != 2 {
		t.Fatal("an empty or relative folder matched the user's worktree")
	}
}
