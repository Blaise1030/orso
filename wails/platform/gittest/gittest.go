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

// FakeSigner is a gpg.program that signs anything (ok) or always fails with "No secret key".
// args is the arguments of each run, one line per run, "" when it never ran.
func FakeSigner(t *testing.T, ok bool) (program string, args func() string) {
	t.Helper()
	dir := t.TempDir()
	program, marker := filepath.Join(dir, "gpg"), filepath.Join(dir, "called")
	body := "#!/bin/sh\ncat >/dev/null\necho \"$*\" >>'" + marker + "'\n"
	if ok {
		body += "echo '[GNUPG:] SIG_CREATED ' >&2\necho '-----BEGIN PGP SIGNATURE-----'\necho fake\necho '-----END PGP SIGNATURE-----'\n"
	} else {
		body += "echo 'gpg: signing failed: No secret key' >&2\nexit 2\n"
	}
	if err := os.WriteFile(program, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return program, func() string { b, _ := os.ReadFile(marker); return strings.TrimSpace(string(b)) }
}

// IsSigned is whether commit rev in repo carries a signature.
func IsSigned(t *testing.T, repo, rev string) bool {
	t.Helper()
	out, err := exec.Command("git", "-C", repo, "cat-file", "-p", rev).Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.Contains(string(out), "\ngpgsig ")
}

// RefusePush makes every `git push` fail with stderr, as GitHub refusing it, until the test ends or
// allow is called. Other commands, and git run by the test itself, reach the system git.
func RefusePush(t testing.TB, stderr string) (allow func()) {
	t.Helper()
	f := New(t)
	said := filepath.Join(t.TempDir(), "stderr")
	system, err := os.ReadFile(f.Launcher)
	if err != nil {
		t.Fatal(err)
	}
	script := strings.Replace(string(system), "#!/bin/sh\n",
		fmt.Sprintf("#!/bin/sh\ncase \" $* \" in *\" push \"*) if [ -e '%s' ]; then cat '%s' >&2; exit 1; fi ;; esac\n", said, said), 1)
	for path, content := range map[string]string{said: stderr, f.Launcher: script} {
		if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	Use(t, platform.ManagedGit(f.Launcher))
	return func() { _ = os.Remove(said) }
}

// Refused is git's stderr when GitHub refuses to update ref, for the reason in brackets.
func Refused(ref, reason string) string {
	return "To https://github.com/ada/site.git\n ! [remote rejected] " + ref + " (" + reason + ")\n" +
		"error: failed to push some refs to 'https://github.com/ada/site.git'\n"
}

// GitHub's words for a push with a workflow file the sign-in may not send: through a GitHub App (recorded
// from github.com on 2026-12-25), and through an OAuth App or gh (not recorded: as GitHub users report it).
const (
	WorkflowRefusal      = "refusing to allow a GitHub App to create or update workflow `.github/workflows/deploy.yml` without `workflows` permission"
	OAuthWorkflowRefusal = "refusing to allow an OAuth App to create or update workflow `.github/workflows/deploy.yml` without `workflow` scope"
)
