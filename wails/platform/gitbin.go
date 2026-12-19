package platform

// Port of the process-wide git of src/git.rs (GitBin, set_git_bin, current_git_bin, git_bin,
// command, ready, GitWaitLog, is_not_ready, when_ready, ReadyTask, stop_all) and
// ErrorCode::GitNotReady from src/domain/error.rs.

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"
)

// GitReady is published once orso's own git becomes ready, or is updated: {version}. Modules
// that skipped work while git was downloading run it again (src/events.rs GIT_READY).
const GitReady = "git.ready"

// GitBinKind says which git orso runs.
type GitBinKind int

const (
	// GitSystem is the first `git` on PATH: Linux, and tests that set nothing.
	GitSystem GitBinKind = iota
	// GitNotReady: managed git is not installed yet (downloading, or its download failed).
	GitNotReady
	// GitManaged is the managed git launcher (`<root>/orso-bin/git`).
	GitManaged
)

// GitBin is which git orso runs. Held process-wide: startup sets it, and the "git is ready"
// subscriber in `server` updates it when a managed git install or update finishes.
type GitBin struct {
	Kind GitBinKind
	// Launcher is the managed git launcher: the one that runs (GitManaged), or the one the
	// download will install (GitNotReady, for PATH only; it may not exist yet).
	Launcher string
}

// SystemGit, NotReadyGit and ManagedGit build the three GitBins.
func SystemGit() GitBin                 { return GitBin{Kind: GitSystem} }
func NotReadyGit() GitBin               { return GitBin{Kind: GitNotReady} }
func ManagedGit(launcher string) GitBin { return GitBin{Kind: GitManaged, Launcher: launcher} }

// GitNotReadyErr is git_not_ready (503): nothing that needs git can run yet.
func GitNotReadyErr() *Error {
	return newErr(503, "git_not_ready", "Git isn't ready yet: it is downloading, or its download needs a retry.")
}

// Program is the program to start for a git command.
func (b GitBin) Program() (string, error) {
	switch b.Kind {
	case GitNotReady:
		return "", GitNotReadyErr()
	case GitManaged:
		return b.Launcher, nil
	}
	return "git", nil
}

var gitBin atomic.Pointer[GitBin]

// SetGitBin sets which git every git process starts from now on.
func SetGitBin(bin GitBin) { gitBin.Store(&bin) }

// CurrentGitBin is the git orso runs now.
func CurrentGitBin() GitBin {
	if b := gitBin.Load(); b != nil {
		return *b
	}
	return SystemGit()
}

// GitProgram is the git program to run: the launcher when managed, `git` otherwise,
// git_not_ready while managed git is still downloading.
func GitProgram() (string, error) { return CurrentGitBin().Program() }

// GitIsReady is git_not_ready while managed git downloads, else nil. Helpers that read a failed
// git command as an answer ("no commits yet") check this first, so the wait isn't mistaken
// for one.
func GitIsReady() error {
	_, err := GitProgram()
	return err
}

// GitCommand is a git process. Every git process orso starts begins here. Callers adding
// variables append to cmd.Env, which already holds the environment.
func GitCommand(args ...string) (*exec.Cmd, error) {
	return GitCommandContext(context.Background(), args...)
}

// GitCommandContext is GitCommand bound to ctx.
func GitCommandContext(ctx context.Context, args ...string) (*exec.Cmd, error) {
	program, err := GitProgram()
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, program, args...)
	// Read-only commands such as `git status` would otherwise take .git/index.lock to save a
	// refreshed index, and a checkpoint taking that lock at the same moment fails. Commands
	// that write still take it.
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	return cmd, nil
}

// IsGitNotReady is whether err says managed git is still downloading.
func IsGitNotReady(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == "git_not_ready"
}

// GitWaitLog: background work turned away with git_not_ready says so in the log once, however
// often it is turned away, so a long download doesn't flood the log.
type GitWaitLog struct{ logged atomic.Bool }

// Note notes that work waits for git; only the first note is logged.
func (l *GitWaitLog) Note(work string) {
	if !l.logged.Swap(true) {
		log.Printf("orso: %s waits for git, which is still downloading or needs a retry", work)
	}
}

// Lines is how many lines were logged so far: 0 or 1.
func (l *GitWaitLog) Lines() int {
	if l.logged.Load() {
		return 1
	}
	return 0
}

// ReadyTask is the task WhenGitReady started.
type ReadyTask struct {
	stop chan struct{}
	done chan struct{}
	once sync.Once
}

// Stop starts no other run and waits for the one in progress, so no git it started outlives
// the daemon.
func (t *ReadyTask) Stop() {
	t.once.Do(func() { close(t.stop) })
	<-t.done
}

// WhenGitReady runs work once now if git is ready, then each time GitReady is published: how
// background work turned away with git_not_ready runs again.
func WhenGitReady(events *EventBus, work func()) *ReadyTask {
	t := &ReadyTask{stop: make(chan struct{}), done: make(chan struct{})}
	ch, cancel := events.Subscribe()
	go func() {
		defer close(t.done)
		defer cancel()
		// Git may have become ready before this subscriber started.
		if GitIsReady() == nil {
			work()
		}
		for {
			// A run in progress always finishes: stopping only starts no other.
			select {
			case <-t.stop:
				return
			default:
			}
			select {
			case <-t.stop:
				return
			case text := <-ch:
				var event struct {
					Type string `json:"type"`
				}
				if json.Unmarshal([]byte(text), &event) == nil && event.Type == GitReady {
					work()
				}
			}
		}
	}()
	return t
}

// Every runs work every interval until stopped. Like WhenGitReady's task, Stop waits for the run
// in progress, so a git it started never outlives the daemon.
func Every(interval time.Duration, work func()) *ReadyTask {
	t := &ReadyTask{stop: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(t.done)
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			select {
			case <-t.stop:
				return
			case <-tick.C:
			}
			// A tick and a stop can be ready together; the stop wins.
			select {
			case <-t.stop:
				return
			default:
				work()
			}
		}
	}()
	return t
}

// StopAll stops every task at once and waits up to within for the runs in progress. A run
// still going then is left to finish on its own.
func StopAll(tasks []*ReadyTask, within time.Duration) {
	var wg sync.WaitGroup
	for _, t := range tasks {
		wg.Add(1)
		go func() { defer wg.Done(); t.Stop() }()
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(within):
	}
}
