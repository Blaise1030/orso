// Package gittest is a fake git for tests (src/git.rs `fake` and `test_override`): a script that
// logs its working folder and arguments, then runs the system git, and a way to make it (or
// another GitBin) the process-wide git for one test.
package gittest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

// FakeGit is a git launcher that logs each call.
type FakeGit struct {
	Launcher string // the script to run as git
	log      string
}

// New writes a fake git into a temp dir of t.
func New(t testing.TB) *FakeGit {
	t.Helper()
	dir := t.TempDir()
	system, err := exec.LookPath("git")
	if err != nil {
		t.Fatal("a system git on PATH:", err)
	}
	if system, err = filepath.Abs(system); err != nil {
		t.Fatal(err)
	}
	f := &FakeGit{Launcher: filepath.Join(dir, "git"), log: filepath.Join(dir, "calls.log")}
	script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\t%%s\\n' \"$(pwd -P)\" \"$*\" >> '%s'\nexec '%s' \"$@\"\n", f.log, system)
	if err := os.WriteFile(f.Launcher, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return f
}

// CallsIn is the argument lists of the calls made with repo as the working folder, each with a
// space on both ends.
func (f *FakeGit) CallsIn(repo string) []string {
	real, err := filepath.EvalSymlinks(repo)
	if err != nil {
		return nil
	}
	text, _ := os.ReadFile(f.log)
	var out []string
	for _, line := range strings.Split(string(text), "\n") {
		pwd, args, ok := strings.Cut(line, "\t")
		if ok && pwd == real {
			out = append(out, " "+args+" ")
		}
	}
	return out
}

// Ran is whether a call in repo ran `git … command …` (command may be several words).
func (f *FakeGit) Ran(repo, command string) bool {
	for _, args := range f.CallsIn(repo) {
		if strings.Contains(args, " "+command+" ") {
			return true
		}
	}
	return false
}

// Use makes bin the process-wide git until the test ends, then restores the previous one.
func Use(t testing.TB, bin platform.GitBin) {
	t.Helper()
	previous := platform.CurrentGitBin()
	platform.SetGitBin(bin)
	t.Cleanup(func() { platform.SetGitBin(previous) })
}

// UseFake makes a new FakeGit the process-wide git until the test ends.
func UseFake(t testing.TB) *FakeGit {
	t.Helper()
	f := New(t)
	Use(t, platform.ManagedGit(f.Launcher))
	return f
}
