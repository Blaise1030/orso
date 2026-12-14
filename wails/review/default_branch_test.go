package review

// The review half of tests/changes/default_branch.rs: reviewing a change in a clone whose
// default branch is master fetches and diffs against origin/master.

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewingAChangeFetchesAndDiffsAgainstOriginMaster(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "src")
	git(t, tmp, "init", "-q", "-b", "master", "src")
	write(t, filepath.Join(src, "README.md"), "hello\n")
	git(t, src, "add", "-A")
	git(t, src, "commit", "-q", "-m", "init")
	git(t, tmp, "clone", "-q", "--bare", "src", "remote.git")
	git(t, tmp, "clone", "-q", "remote.git", "work")
	work := filepath.Join(tmp, "work")
	// A teammate's pull request #7, and master moving on after it branched.
	git(t, tmp, "clone", "-q", "remote.git", "teammate")
	push := filepath.Join(tmp, "teammate")
	git(t, push, "checkout", "-q", "-b", "content/theirs")
	write(t, filepath.Join(push, "theirs.md"), "theirs\n")
	git(t, push, "add", "-A")
	git(t, push, "commit", "-q", "-m", "theirs")
	git(t, push, "push", "-q", "origin", "HEAD:refs/pull/7/head")
	git(t, push, "checkout", "-q", "master")
	write(t, filepath.Join(push, "later.md"), "later\n")
	git(t, push, "add", "-A")
	git(t, push, "commit", "-q", "-m", "later")
	git(t, push, "push", "-q", "origin", "master")
	masterTip := git(t, push, "rev-parse", "HEAD")

	head, err := FetchHead(work, 7, nil)
	if err != nil {
		t.Fatal(err)
	}
	diff, err := Diff(work, head, "")
	if err != nil {
		t.Fatal(err)
	}

	if got := git(t, work, "rev-parse", "refs/remotes/origin/master"); got != masterTip {
		t.Fatal(got, masterTip)
	}
	if !strings.Contains(diff, "theirs.md") || strings.Contains(diff, "later.md") {
		t.Fatal(diff)
	}
}
