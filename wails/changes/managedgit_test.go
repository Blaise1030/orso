package changes

// src/changes/conflict_preview.rs, conflicts.rs and mod.rs managed-git tests.

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
	"github.com/Blaise1030/orso/wails/platform/gittest"
)

// gitAwareBuilder is shBuilder turned away while git downloads, as preview.Build is.
func gitAwareBuilder(repo, revision, out string, timeout time.Duration) error {
	if err := platform.GitIsReady(); err != nil {
		return err
	}
	return shBuilder(repo, revision, out, timeout)
}

func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(time.Minute)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatal("timed out:", what)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestWhileGitDownloadsAPreviewCachesNothingAndBuildsOnceGitIsReady(t *testing.T) {
	repo := previewRepo(t, "mkdir -p dist && cp index.html dist/index.html")
	rev := previewCommit(t, repo, "<h1>Yours</h1>\n")
	m := NewConflictPreviews(filepath.Join(t.TempDir(), "previews"), gitAwareBuilder, httptestOpener)
	defer m.Shutdown()
	events := &platform.EventBus{}
	gittest.Use(t, platform.NotReadyGit())
	task := m.RerunWhenGitReady(events)
	defer task.Stop()

	first := m.Prepare(repo, "s", SourceYours, rev)
	again := m.Prepare(repo, "s", SourceYours, rev)

	for _, st := range []PreviewState{first, again} {
		if st.Status != "unavailable" || !strings.Contains(st.Reason, "Git") {
			t.Fatal(st)
		}
	}
	// Not cached as a failed side: asking again tried again.
	m.mu.Lock()
	cached := len(m.entries)
	m.mu.Unlock()
	if cached != 0 {
		t.Fatal("cached", cached)
	}
	if m.gitWait.Lines() != 1 {
		t.Fatal("logged", m.gitWait.Lines())
	}

	platform.SetGitBin(platform.SystemGit())
	events.Emit(platform.GitReady, nil)

	eventually(t, "the side builds once git is ready", func() bool { return m.HasPage("s", SourceYours, "/") })
}

func TestWhileGitDownloadsTheStartupPruneWaitsForGit(t *testing.T) {
	repo := previewRepo(t, "true")
	previewCommit(t, repo, "<h1>Yours</h1>\n")
	base := filepath.Join(t.TempDir(), "previews")
	stale := filepath.Join(base, "stale")
	gitq(t, repo, "worktree", "add", "--detach", "-q", stale, "HEAD")
	os.RemoveAll(stale)
	mine := offlineWorktree(t, repo)
	// Not gitq: the prune can delete .git/worktrees mid-list, failing the list; -1 makes eventually retry.
	listed := func() int {
		out, err := exec.Command("git", "-C", repo, "worktree", "list", "--porcelain").Output()
		if err != nil {
			return -1
		}
		return strings.Count(string(out), "worktree ")
	}
	m := NewConflictPreviews(base, gitAwareBuilder, httptestOpener)
	events := &platform.EventBus{}
	gittest.Use(t, platform.NotReadyGit())
	task := m.RerunWhenGitReady(events)
	defer task.Stop()

	m.Startup([]string{repo})

	if listed() != 3 {
		t.Fatal("pruned without git")
	}
	if m.gitWait.Lines() != 1 {
		t.Fatal(m.gitWait.Lines())
	}
	fake := gittest.New(t)
	platform.SetGitBin(platform.ManagedGit(fake.Launcher))
	events.Emit(platform.GitReady, nil)
	eventually(t, "the prune runs once git is ready", func() bool { return listed() == 2 })
	if !fake.Ran(repo, "worktree remove") {
		t.Fatal(fake.CallsIn(repo))
	}
	if !listsWorktree(t, repo, mine) {
		t.Fatal("the prune forgot the user's offline worktree")
	}
}

// The startup cleanup that waited for git removes worktrees under the previews folder, where a
// conflict preview may be building by then: it must wait for that build, not remove its worktree.
func TestTheStartupCleanupThatWaitedForGitLeavesARunningBuildAlone(t *testing.T) {
	repo := previewRepo(t, "true")
	previewCommit(t, repo, "<h1>Yours</h1>\n")
	building, finish := make(chan string), make(chan struct{})
	survived := make(chan bool, 1)
	builder := func(repo, revision, out string, timeout time.Duration) error {
		wt := filepath.Join(filepath.Dir(out), ".build-live")
		gitq(t, repo, "worktree", "add", "--detach", "-q", wt, revision)
		building <- wt
		<-finish
		survived <- exists(filepath.Join(wt, ".git"))
		return errors.New("done")
	}
	m := NewConflictPreviews(filepath.Join(t.TempDir(), "previews"), builder, httptestOpener)
	m.swept, m.waitingPrunes = []string{m.Base}, []string{repo}
	go m.Prepare(repo, "s", SourceYours, "HEAD")
	<-building

	cleaned := make(chan struct{})
	go func() { m.gitReady(); close(cleaned) }()
	select {
	case <-cleaned:
	case <-time.After(2 * time.Second):
	}
	close(finish)

	if !<-survived {
		t.Fatal("the startup cleanup removed a running build's worktree")
	}
	<-cleaned
}

func TestStartupSweepRunsTheProcessWideGit(t *testing.T) {
	repo := previewRepo(t, "true")
	previewCommit(t, repo, "<h1>Yours</h1>\n")
	base := filepath.Join(t.TempDir(), "base")
	gitq(t, repo, "worktree", "add", "--detach", "-q", filepath.Join(base, ".build-1"), "HEAD")
	fake := gittest.UseFake(t)

	StartupSweep(base, t.TempDir(), []string{repo})

	if !fake.Ran(repo, "worktree remove") {
		t.Fatal(fake.CallsIn(repo))
	}
}

func TestConflictGitRunsTheProcessWideGit(t *testing.T) {
	dir := t.TempDir()
	gitq(t, dir, "init", "-q", "-b", "main")
	fake := gittest.UseFake(t)

	head, err := checked(dir, nil, nil, "symbolic-ref", "HEAD")

	if err != nil || strings.TrimSpace(string(head)) != "refs/heads/main" {
		t.Fatal(string(head), err)
	}
	if !fake.Ran(dir, "symbolic-ref HEAD") {
		t.Fatal(fake.CallsIn(dir))
	}
}

func TestWhileGitDownloadsConflictGitAnswersGitNotReady(t *testing.T) {
	gittest.Use(t, platform.NotReadyGit())

	if _, err := checked(t.TempDir(), nil, nil, "status"); !platform.IsGitNotReady(err) {
		t.Fatal(err)
	}
}
