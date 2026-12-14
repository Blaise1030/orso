// Package terminal is the port of src/terminal: run one of the setup guides' commands for the
// user, in the Terminal app (Launcher, this file) or in onboarding's built-in terminal over
// WS /ws/terminal (pty.go, http.go). Security path: only commands in Allowed ever run.
package terminal

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/Blaise1030/orso/wails/platform"
)

// Allowed is every command a setup guide may ask the daemon to run, exactly as the guide shows
// it (web/src/modules/assistant/install.ts, web/src/modules/github/guide.ts).
var Allowed = []string{
	// Assistants: install
	"curl -fsSL https://opencode.ai/v2/install | bash",
	"curl -fsSL https://claude.ai/install.sh | bash",
	"curl -fsSL https://chatgpt.com/codex/install.sh | sh",
	"curl https://cursor.com/install -fsS | bash",
	// Assistants: sign in
	"opencode auth login",
	"claude auth login",
	"codex login",
	"cursor-agent login",
	// GitHub (orso downloads its own git on macOS, so there is no git step)
	"brew install gh",
	"gh auth login --web",
}

const (
	intro  = "orso opened this window to run:"
	done   = "All done. You can close this window and go back to orso."
	failed = "That didn't finish. Scroll up to see what went wrong, then try again from orso."
)

func IsAllowed(command string) bool { return slices.Contains(Allowed, command) }

func quote(text string) string { return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'" }

// Script is the one-shot .command script: removes itself, shows what it runs, runs it in the
// user's login shell, then says whether it worked.
func Script(command string) string {
	body := fmt.Sprintf("if %s; then echo; echo %s; else echo; echo %s; fi", command, quote(done), quote(failed))
	return strings.Join([]string{
		"#!/bin/sh",
		`rm -f -- "$0"`,
		"clear",
		fmt.Sprintf(`printf '%%s\n\n  %%s\n\n' %s %s`, quote(intro), quote(command)),
		fmt.Sprintf(`exec "${SHELL:-/bin/zsh}" -lic %s`, quote(body)),
		"",
	}, "\n")
}

func writeScript(dir, command string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return "", err
	}
	random := make([]byte, 8)
	_, _ = rand.Read(random)
	path := filepath.Join(dir, "setup-"+hex.EncodeToString(random)+".command")
	// O_EXCL never follows or overwrites anything already at the path.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o700)
	if err != nil {
		return "", err
	}
	defer f.Close()
	_, err = f.WriteString(Script(command))
	return path, err
}

// Launcher opens Terminal; it is settings.Terminal for POST /api/setup/terminal.
type Launcher struct {
	ScriptsDir string // private to the user: platform.PrefsDir()/terminal in the daemon
}

// DefaultLauncher writes its scripts under the app prefs dir, like src/terminal scripts_dir.
func DefaultLauncher() Launcher { return Launcher{filepath.Join(platform.PrefsDir(), "terminal")} }

// Run opens Terminal running command, which must be in Allowed.
func (l Launcher) Run(command string) error {
	if !IsAllowed(command) {
		return platform.BadReq("orso can't run that command for you")
	}
	if runtime.GOOS != "darwin" {
		e := platform.BadReq("Opening Terminal only works on a Mac. Copy the command into your terminal instead.")
		e.Status = http.StatusNotImplemented
		return e
	}
	path, err := writeScript(l.ScriptsDir, command)
	if err != nil {
		return platform.IOErr("couldn't prepare the Terminal window: " + err.Error())
	}
	var stderr strings.Builder
	cmd := exec.Command("open", path)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		_ = os.Remove(path)
		if stderr.Len() == 0 {
			return platform.IOErr("couldn't open Terminal: " + err.Error())
		}
		return platform.IOErr("couldn't open Terminal: " + strings.TrimSpace(stderr.String()))
	}
	return nil
}
