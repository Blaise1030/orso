package content

// Port of tests/content/content_checkpoint.rs: content saves commit only their own paths, through
// platform.CheckpointPaths (src/git.rs checkpoint_paths).

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

func cpRepo(t *testing.T) string {
	dir := t.TempDir()
	run(t, dir, "init", "-q")
	run(t, dir, "config", "user.name", "Ada")
	run(t, dir, "config", "user.email", "ada@example.com")
	for _, name := range []string{"content.mdx", "other.txt", "unstaged.txt"} {
		write(t, filepath.Join(dir, name), "original\n")
	}
	run(t, dir, "add", ".")
	run(t, dir, "commit", "-qm", "initial")
	return dir
}

// cli runs git without the test identity, so the repo's own user is the author.
func cli(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := platform.Git(dir, "", nil, args...)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimRight(out, "\n")
}

func indexBytes(t *testing.T, dir string) []byte {
	return must(os.ReadFile(filepath.Join(dir, ".git/index")))
}

func TestCommitsOnlySelectedContentPreservingUnrelatedIndexAndWorktree(t *testing.T) {
	dir := cpRepo(t)
	write(t, filepath.Join(dir, "other.txt"), "staged\n")
	cli(t, dir, "add", "other.txt")
	write(t, filepath.Join(dir, "other.txt"), "unstaged after staging\n")
	write(t, filepath.Join(dir, "unstaged.txt"), "only unstaged\n")
	staged, unstaged := cli(t, dir, "diff", "--cached", "--binary"), cli(t, dir, "diff", "--binary")
	write(t, filepath.Join(dir, "content.mdx"), "updated\n")
	if err := platform.CheckpointPaths(dir, "  Update content\nignored", []string{"content.mdx"}); err != nil {
		t.Fatal(err)
	}
	if got := cli(t, dir, "log", "-1", "--format=%s|%an|%ct"); !strings.HasPrefix(got, "checkpoint: Update content|Ada|") || strings.HasSuffix(got, "|0") {
		t.Fatal(got)
	}
	if got := cli(t, dir, "show", "--format=", "--name-only", "HEAD"); got != "content.mdx" {
		t.Fatal(got)
	}
	if cli(t, dir, "diff", "--cached", "--binary") != staged || cli(t, dir, "diff", "--binary") != unstaged {
		t.Fatal("index or worktree changed")
	}
	if cli(t, dir, "show", ":other.txt") != "staged" {
		t.Fatal("staged other.txt lost")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "other.txt")); string(b) != "unstaged after staging\n" {
		t.Fatal(string(b))
	}
}

func TestCreatesAndDeletesSelectedFilesWithLiteralNames(t *testing.T) {
	dir := cpRepo(t)
	os.Remove(filepath.Join(dir, "content.mdx"))
	write(t, filepath.Join(dir, "[new].mdx"), "new\n")
	write(t, filepath.Join(dir, "n.mdx"), "unrelated\n")
	if err := platform.CheckpointPaths(dir, "Files", []string{"content.mdx", "[new].mdx"}); err != nil {
		t.Fatal(err)
	}
	if cli(t, dir, "show", "HEAD:[new].mdx") != "new" || strings.Contains(cli(t, dir, "ls-tree", "--name-only", "HEAD"), "content.mdx") {
		t.Fatal("tree")
	}
	if got := cli(t, dir, "status", "--porcelain"); got != "?? n.mdx" {
		t.Fatal(got)
	}
}

func TestUnchangedOrEmptySelectionDoesNotCommitOrTouchIndex(t *testing.T) {
	dir := cpRepo(t)
	write(t, filepath.Join(dir, "other.txt"), "staged\n")
	cli(t, dir, "add", "other.txt")
	head, index := cli(t, dir, "rev-parse", "HEAD"), indexBytes(t, dir)
	for _, paths := range [][]string{nil, {"content.mdx"}, {"missing.mdx"}} {
		if err := platform.CheckpointPaths(dir, "noop", paths); err != nil {
			t.Fatal(paths, err)
		}
	}
	if cli(t, dir, "rev-parse", "HEAD") != head || !bytes.Equal(indexBytes(t, dir), index) {
		t.Fatal("committed or touched the index")
	}
}

func TestRejectsEscapingMetadataAndDirectoryPathsBeforeMutation(t *testing.T) {
	dir, outside := cpRepo(t), t.TempDir()
	write(t, filepath.Join(outside, "secret"), "secret")
	os.Symlink(outside, filepath.Join(dir, "escape"))
	head, index := cli(t, dir, "rev-parse", "HEAD"), indexBytes(t, dir)
	for _, p := range []string{"../secret", "/etc/passwd", ".git/config", "escape/secret", ".", ""} {
		if platform.CheckpointPaths(dir, "bad", []string{p}) == nil {
			t.Fatal(p)
		}
	}
	if cli(t, dir, "rev-parse", "HEAD") != head || !bytes.Equal(indexBytes(t, dir), index) {
		t.Fatal("mutated")
	}
}

func rejectDirectorySelection(t *testing.T, replaceWithFile, committed bool) {
	dir := cpRepo(t)
	for _, name := range []string{"a.mdx", "b.mdx"} {
		write(t, filepath.Join(dir, "content", name), "original\n")
	}
	cli(t, dir, "add", "content")
	if committed {
		cli(t, dir, "commit", "-qm", "content")
	}
	write(t, filepath.Join(dir, "content/b.mdx"), "staged unrelated\n")
	cli(t, dir, "add", "content/b.mdx")
	os.RemoveAll(filepath.Join(dir, "content"))
	if replaceWithFile {
		write(t, filepath.Join(dir, "content"), "replacement\n")
	}
	head, index := cli(t, dir, "rev-parse", "HEAD"), indexBytes(t, dir)
	if platform.CheckpointPaths(dir, "Must not expand selection", []string{"content"}) == nil {
		t.Fatal("directory selection must be rejected")
	}
	if cli(t, dir, "rev-parse", "HEAD") != head || !bytes.Equal(indexBytes(t, dir), index) {
		t.Fatal("mutated")
	}
	b, err := os.ReadFile(filepath.Join(dir, "content"))
	if replaceWithFile && string(b) != "replacement\n" || !replaceWithFile && err == nil {
		t.Fatal("content changed")
	}
}

func TestRejectsRemovedDirectoryFromHead(t *testing.T)  { rejectDirectorySelection(t, false, true) }
func TestRejectsRemovedDirectoryFromIndex(t *testing.T) { rejectDirectorySelection(t, false, false) }
func TestRejectsDirectoryReplacedWithFileFromHead(t *testing.T) {
	rejectDirectorySelection(t, true, true)
}
func TestRejectsDirectoryReplacedWithFileFromIndex(t *testing.T) {
	rejectDirectorySelection(t, true, false)
}
