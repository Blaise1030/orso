package terminal

// src/terminal managed-git tests.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

// orso downloads its own git on macOS, so no guide asks for Apple's developer tools (F1.6).
func TestXcodeSelectIsNotAllowed(t *testing.T) {
	if IsAllowed("xcode-select --install") {
		t.Fatal("allowed")
	}
	for _, command := range Allowed {
		if strings.Contains(command, "xcode-select") {
			t.Fatal(Allowed)
		}
	}
}

// gitScript writes an executable <dir>/git that prints name.
func gitScript(t *testing.T, dir, name string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	git := filepath.Join(dir, "git")
	if err := os.WriteFile(git, []byte("#!/bin/sh\necho "+name+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return git
}

// afterPathHelper runs the terminal's login-shell line for line after a startup that puts the
// system folders first (system, standing in for /usr/bin with its own git), as macOS's login
// path_helper does.
func afterPathHelper(t *testing.T, line string, git platform.GitBin, system string) string {
	t.Helper()
	cmd := command(line, git)
	if cmd.Args[1] != "-lic" {
		t.Fatal(cmd.Args)
	}
	out, err := exec.Command("/bin/sh", "-c", "PATH='"+system+"':/usr/bin:/bin; "+cmd.Args[2]).CombinedOutput()
	if err != nil {
		t.Fatal(err, string(out))
	}
	return strings.TrimSpace(string(out))
}

// F4.2: the built-in terminal finds managed git before the system's, even though the login
// shell rebuilds PATH before it runs the command.
func TestTheTerminalFindsManagedGitBeforeUsrBin(t *testing.T) {
	tmp := t.TempDir()
	launcher := gitScript(t, filepath.Join(tmp, "orso-bin"), "managed")
	system := filepath.Join(tmp, "usr-bin")
	gitScript(t, system, "system")

	if got := afterPathHelper(t, "git", platform.ManagedGit(launcher), system); got != "managed" {
		t.Fatal(got)
	}
}

// #325: a terminal opened while managed git downloads still puts its folder first, so a git the
// download installs mid-command is found before the system's.
func TestWhileManagedGitDownloadsTheTerminalPutsItsFolderFirst(t *testing.T) {
	tmp := t.TempDir()
	launcher := gitScript(t, filepath.Join(tmp, "orso-bin"), "managed")
	system := filepath.Join(tmp, "usr-bin")
	gitScript(t, system, "system")

	downloading := platform.GitBin{Kind: platform.GitNotReady, Launcher: launcher}
	if got := afterPathHelper(t, "git", downloading, system); got != "managed" {
		t.Fatal(got)
	}
}

// Linux runs the system git: the terminal's PATH is the login shell's own.
func TestWithoutManagedGitTheTerminalKeepsTheLoginPath(t *testing.T) {
	system := filepath.Join(t.TempDir(), "usr-bin")
	gitScript(t, system, "system")

	if got := afterPathHelper(t, "git", platform.SystemGit(), system); got != "system" {
		t.Fatal(got)
	}
}
