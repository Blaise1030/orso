package platform_test

// src/git.rs managed-git tests.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
	"github.com/Blaise1030/orso/wails/platform/gittest"
)

func systemGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=T", "-c", "user.email=t@e", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
}

func TestNotReadyGitAnswersGitNotReadyWith503AndNamesNothingToRun(t *testing.T) {
	_, err := platform.NotReadyGit().Program()
	e, ok := err.(*platform.Error)
	if !ok || e.Code != "git_not_ready" || e.Status != 503 {
		t.Fatalf("%#v", err)
	}
	if !platform.IsGitNotReady(err) {
		t.Fatal("IsGitNotReady")
	}
}

func TestWithoutManagedGitTheProgramIsPlainGitFromPath(t *testing.T) {
	if p, err := platform.SystemGit().Program(); p != "git" || err != nil {
		t.Fatal(p, err)
	}
}

func TestManagedGitRunsItsLauncher(t *testing.T) {
	launcher := "/runtimes/git/2.56.1/orso-bin/git"
	if p, err := platform.ManagedGit(launcher).Program(); p != launcher || err != nil {
		t.Fatal(p, err)
	}
}

func TestEveryGitHelperRunsTheProcessWideGit(t *testing.T) {
	repo := t.TempDir()
	systemGit(t, repo, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "a.md"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	systemGit(t, repo, "add", "-A")
	systemGit(t, repo, "commit", "-q", "-m", "first")
	fake := gittest.UseFake(t)

	cmd, err := platform.GitCommand("status")
	if err != nil || cmd.Path != fake.Launcher {
		t.Fatal(cmd, err)
	}
	if _, err := platform.Run(repo, "config", "user.name", "Ada"); err != nil {
		t.Fatal(err)
	}
	if branch := platform.CurrentBranch(repo); branch != "main" {
		t.Fatal(branch)
	}
	if err := os.WriteFile(filepath.Join(repo, "a.md"), []byte("b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	systemGit(t, repo, "config", "user.email", "ada@example.com")
	if err := platform.CheckpointPaths(repo, "second", []string{"a.md"}); err != nil {
		t.Fatal(err)
	}
	// run (config), CurrentBranch, and the private-index helper (read-tree, write-tree).
	for _, command := range []string{"config", "branch --show-current", "read-tree", "write-tree"} {
		if !fake.Ran(repo, command) {
			t.Fatalf("git %s did not run through the managed git: %v", command, fake.CallsIn(repo))
		}
	}
}

func TestWhileGitDownloadsGitHelpersAnswerGitNotReady(t *testing.T) {
	gittest.Use(t, platform.NotReadyGit())
	repo := t.TempDir()
	if _, err := platform.Run(repo, "status"); !platform.IsGitNotReady(err) {
		t.Fatalf("%v", err)
	}
	if _, err := platform.GetBranchDiff(repo); !platform.IsGitNotReady(err) {
		t.Fatalf("%v", err)
	}
}

func TestGitWaitLogLogsOnce(t *testing.T) {
	var l platform.GitWaitLog
	l.Note("a")
	l.Note("b")
	if l.Lines() != 1 {
		t.Fatal(l.Lines())
	}
}

func TestStoppedWorkThatWaitedForGitNeverRunsAgain(t *testing.T) {
	gittest.Use(t, platform.NotReadyGit())
	events := &platform.EventBus{}
	var runs atomic.Int32
	task := platform.WhenGitReady(events, func() { runs.Add(1) })

	stopped := make(chan struct{})
	go func() { task.Stop(); close(stopped) }()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("stop never returned: the idle task kept waiting for git.ready")
	}
	platform.SetGitBin(platform.SystemGit())
	events.Emit(platform.GitReady, nil)
	time.Sleep(200 * time.Millisecond)

	if runs.Load() != 0 {
		t.Fatal("the work ran after the stop")
	}
}

func TestStoppingAllGivesUpOnAStuckRunAfterTheDeadline(t *testing.T) {
	gittest.Use(t, platform.SystemGit())
	events := &platform.EventBus{}
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	defer close(release)
	stuck := platform.WhenGitReady(events, func() { started <- struct{}{}; <-release })
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the work never ran")
	}

	begin := time.Now()
	platform.StopAll([]*platform.ReadyTask{stuck}, 200*time.Millisecond)

	if time.Since(begin) > 2*time.Second {
		t.Fatal("StopAll waited past its deadline")
	}
}

func TestStoppingWorkThatWaitedForGitWaitsForTheRunInProgressThenEnds(t *testing.T) {
	gittest.Use(t, platform.NotReadyGit())
	events := &platform.EventBus{}
	started := make(chan struct{}, 1)
	var finished atomic.Int32
	task := platform.WhenGitReady(events, func() {
		started <- struct{}{}
		time.Sleep(300 * time.Millisecond)
		finished.Add(1)
	})
	platform.SetGitBin(platform.SystemGit())
	events.Emit(platform.GitReady, nil)
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the work never ran on git.ready")
	}

	task.Stop()

	if finished.Load() != 1 {
		t.Fatal("stop returned mid-run")
	}
}

func TestWithPathFirstPutsTheFolderFirst(t *testing.T) {
	line := platform.WithPathFirst("/a b", "git")
	if !strings.HasPrefix(line, `export PATH='/a b':"$PATH"; git`) {
		t.Fatal(line)
	}
}

func TestStoppingPeriodicWorkWaitsForTheRunInProgressThenStartsNoOther(t *testing.T) {
	// Each round ends with a tick and the stop both pending; a run after the stop shows within a few.
	for round := 0; round < 30; round++ {
		started := make(chan struct{}, 1)
		release := make(chan struct{})
		var runs atomic.Int32
		task := platform.Every(time.Millisecond, func() {
			if runs.Add(1) == 1 {
				started <- struct{}{}
				<-release
			}
		})
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatal("the work never ran")
		}

		stopped := make(chan struct{})
		go func() { task.Stop(); close(stopped) }()
		select {
		case <-stopped:
			t.Fatal("stop returned while a run was still in progress")
		case <-time.After(20 * time.Millisecond):
		}
		close(release)
		select {
		case <-stopped:
		case <-time.After(5 * time.Second):
			t.Fatal("stop never returned after the run finished")
		}
		if runs.Load() != 1 {
			t.Fatalf("round %d: the work ran %d times, want 1: a run started after the stop", round, runs.Load())
		}
	}
}
