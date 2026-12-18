package platform_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
	"github.com/Blaise1030/orso/wails/platform/gittest"
)

// signingRepo is a repo with one commit and an uncommitted edit to a.md, whose own git
// config sets commit.gpgsign to sign and gpg.program to program.
func signingRepo(t *testing.T, sign bool, program string) string {
	t.Helper()
	repo := t.TempDir()
	systemGit(t, repo, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "a.md"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	systemGit(t, repo, "add", "-A")
	systemGit(t, repo, "commit", "-q", "-m", "first")
	for _, kv := range [][2]string{{"user.name", "T"}, {"user.email", "t@e"}, {"user.signingkey", "ABC123"},
		{"gpg.program", program}, {"commit.gpgsign", strconv.FormatBool(sign)}} {
		systemGit(t, repo, "config", kv[0], kv[1])
	}
	if err := os.WriteFile(filepath.Join(repo, "a.md"), []byte("b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return repo
}

func head(t *testing.T, repo string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", repo, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// Both ways orso checkpoints: `git commit` (CheckpointSHA) and commit-tree (CheckpointPaths).
var checkpointers = map[string]func(repo string) error{
	"CheckpointSHA":   func(repo string) error { _, err := platform.CheckpointSHA(repo, "edit"); return err },
	"CheckpointPaths": func(repo string) error { return platform.CheckpointPaths(repo, "edit", []string{"a.md"}) },
}

func TestCheckpointsAreSignedWhenTheRepoGitConfigAsksForSignedCommits(t *testing.T) {
	for name, checkpoint := range checkpointers {
		t.Run(name, func(t *testing.T) {
			program, args := gittest.FakeSigner(t, true)
			repo := signingRepo(t, true, program)
			before := head(t, repo)
			if err := checkpoint(repo); err != nil {
				t.Fatal(err)
			}
			if after := head(t, repo); after == before || !gittest.IsSigned(t, repo, after) {
				t.Fatalf("checkpoint %s is not a signed commit", after)
			}
			// git runs it as `gpg --status-fd=2 -bsau <user.signingkey>`.
			if !strings.HasSuffix(args(), "-bsau ABC123") {
				t.Fatalf("signer ran with %q, want the configured key ABC123", args())
			}
		})
	}
}

func TestCheckpointsStayUnsignedAndNeverCallTheSignerWhenSigningIsOff(t *testing.T) {
	for name, checkpoint := range checkpointers {
		t.Run(name, func(t *testing.T) {
			program, args := gittest.FakeSigner(t, true)
			repo := signingRepo(t, false, program)
			before := head(t, repo)
			if err := checkpoint(repo); err != nil {
				t.Fatal(err)
			}
			if after := head(t, repo); after == before || gittest.IsSigned(t, repo, after) {
				t.Fatalf("checkpoint %s: want a new, unsigned commit with commit.gpgsign=false", after)
			}
			if args() != "" {
				t.Fatal("the signing program ran with commit.gpgsign=false")
			}
		})
	}
}

func TestASigningFailureMakesNoCommitAndSaysTheCommitCouldNotBeSigned(t *testing.T) {
	for name, checkpoint := range checkpointers {
		t.Run(name, func(t *testing.T) {
			program, _ := gittest.FakeSigner(t, false)
			repo := signingRepo(t, true, program)
			before := head(t, repo)
			err := checkpoint(repo)
			if err == nil || !strings.HasPrefix(err.Error(), "Couldn't sign the commit: ") || !strings.Contains(err.Error(), "No secret key") {
				t.Fatalf("err = %v, want \"Couldn't sign the commit: …No secret key…\"", err)
			}
			if after := head(t, repo); after != before {
				t.Fatalf("HEAD moved to %s although signing failed", after)
			}
			if got, _ := os.ReadFile(filepath.Join(repo, "a.md")); string(got) != "b\n" {
				t.Fatalf("a.md = %q, want the edit kept", got)
			}
		})
	}
}

func TestACommitThatFailsForAnotherReasonIsNotBlamedOnSigning(t *testing.T) {
	program, _ := gittest.FakeSigner(t, true)
	repo := signingRepo(t, true, program)
	_, err := platform.Run(repo, "commit-tree", "4b825dc642cb6eb9a060e54bf8d69288fbee4904", "-p", strings.Repeat("0", 40), "-m", "x")
	if err == nil || strings.Contains(err.Error(), "Couldn't sign the commit") {
		t.Fatalf("err = %v, want git's own error, not a signing one", err)
	}
}

func TestASignerThatNeverAnswersGivesUpWithoutACommit(t *testing.T) {
	restore := platform.SetSignTimeout(300 * time.Millisecond)
	defer restore()
	program := filepath.Join(t.TempDir(), "gpg")
	if err := os.WriteFile(program, []byte("#!/bin/sh\nsleep 30\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	repo := signingRepo(t, true, program)
	before, start := head(t, repo), time.Now()
	err := platform.CheckpointPaths(repo, "edit", []string{"a.md"})
	if err == nil || !strings.HasPrefix(err.Error(), "Couldn't sign the commit: ") || time.Since(start) > 10*time.Second {
		t.Fatalf("err = %v after %s, want a signing error well before the signer's 30 s", err, time.Since(start))
	}
	if head(t, repo) != before {
		t.Fatal("HEAD moved although signing timed out")
	}
}
