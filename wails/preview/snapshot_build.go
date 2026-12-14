package preview

// Builds one revision of a project into a static site (src/preview/snapshot_build.rs).
//
// The build runs in a throwaway git worktree removed after success, failure, timeout and
// cancellation alike; only the built dist survives, moved to the caller's output directory.
// Git hooks are off for every git call, and the build's environment drops anything that looks
// like a secret. Settings (root, installDir) come from the checkout at repo, never from the
// revision being built.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

// BuildError: Invalid means the revision itself is broken; otherwise the preview is unavailable.
type BuildError struct {
	Invalid bool
	Message string
}

func (e *BuildError) Error() string { return e.Message }

func unavailable(msg string) *BuildError { return &BuildError{Message: msg} }

var noHooks = []string{"-c", "core.hooksPath=/dev/null"}

// gitNoHooks is a git process (the process-wide git, hooks off) in dir; git_not_ready while
// managed git downloads.
func gitNoHooks(dir string, args ...string) (*exec.Cmd, error) {
	cmd, err := platform.GitCommand(append(append([]string{}, noHooks...), args...)...)
	if err != nil {
		return nil, err
	}
	cmd.Dir = dir
	return cmd, nil
}

// runGitQuietly runs a cleanup git command; with no git to run there is nothing to clean.
func runGitQuietly(dir string, args ...string) {
	if cmd, err := gitNoHooks(dir, args...); err == nil {
		_ = cmd.Run()
	}
}

// Build builds revision and moves its dist to out. A settings file that fails to load means
// the defaults. While managed git downloads it answers git_not_ready (a *platform.Error, not a
// *BuildError) and writes nothing: the build can run once git is ready.
func Build(settings SettingsReader, repo, revision, out string, timeout time.Duration) error {
	// Checked before anything is written, so a turned-away build leaves nothing behind.
	if err := platform.GitIsReady(); err != nil {
		return err
	}
	s, err := settings.Load(repo)
	if err != nil {
		s = DefaultSettings(repo)
	}
	if st, err := os.Stat(filepath.Join(s.SiteDir, "package.json")); err != nil || !st.Mode().IsRegular() {
		return unavailable("This project has no preview build command")
	}
	parent := filepath.Dir(out)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return unavailable(err.Error())
	}
	tmp := filepath.Join(parent, ".build-"+randomToken()[:16])
	// Removed however the build ends, even a half-made worktree.
	defer removeWorktree(repo, tmp)
	return buildIn(repo, revision, out, timeout, s, tmp)
}

// rebase maps a path under repo to the same path under tmp.
func rebase(repo, tmp, p string) string {
	rel, err := filepath.Rel(repo, p)
	if err != nil {
		return tmp
	}
	return filepath.Join(tmp, rel)
}

func buildIn(repo, revision, out string, timeout time.Duration, s SiteSettings, tmp string) error {
	var stderr bytes.Buffer
	add, err := gitNoHooks(repo, "worktree", "add", "--detach", "--quiet", tmp, revision)
	if err != nil {
		return err
	}
	add.Stderr = &stderr
	if err := add.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return unavailable(stderr.String())
		}
		return unavailable(err.Error())
	}
	if err := linkNodeModules(s.InstallDir, rebase(repo, tmp, s.InstallDir)); err != nil {
		return unavailable(err.Error())
	}
	site := rebase(repo, tmp, s.SiteDir)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.Command("npm", "run", "build")
	cmd.Env = scrubSecrets(os.Environ())
	cmd.Dir = site
	var stdout, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &errOut
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return unavailable(err.Error())
	}
	// The whole process group dies before the worktree is removed, on every exit from here.
	pgid := cmd.Process.Pid
	defer signalGroup(pgid, syscall.SIGKILL)
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var runErr error
	select {
	case runErr = <-done:
	case <-ctx.Done():
		signalGroup(pgid, syscall.SIGKILL)
		<-done
		return unavailable("Preview build timed out")
	}
	var exit *exec.ExitError
	if errors.As(runErr, &exit) {
		return classifyFailure(stdout.Bytes(), errOut.Bytes())
	}
	if runErr != nil {
		return unavailable(runErr.Error())
	}
	dist := filepath.Join(site, "dist")
	if st, err := os.Stat(dist); err != nil || !st.IsDir() {
		return unavailable("Preview build produced no dist directory")
	}
	if st, err := os.Stat(filepath.Join(dist, "index.html")); err != nil || !st.Mode().IsRegular() {
		return unavailable("Preview build produced no home page")
	}
	if err := os.RemoveAll(out); err != nil {
		return unavailable(err.Error())
	}
	if err := os.Rename(dist, out); err != nil {
		return unavailable(err.Error())
	}
	return nil
}

// isSecret: an environment variable that likely holds a credential the build must not see.
func isSecret(name string) bool {
	n := strings.ToUpper(name)
	switch n {
	case "GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "NPM_TOKEN", "TOKEN":
		return true
	}
	return strings.HasSuffix(n, "_TOKEN") || strings.HasSuffix(n, "_SECRET") ||
		strings.HasSuffix(n, "_KEY") || strings.HasSuffix(n, "_PASSWORD") || strings.HasPrefix(n, "AWS_")
}

func scrubSecrets(env []string) []string {
	var out []string
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if !isSecret(name) {
			out = append(out, kv)
		}
	}
	return out
}

func classifyFailure(stdout, stderr []byte) *BuildError {
	message := lastChars(fmt.Sprintf("%s\n%s", stdout, stderr), 1800)
	for _, marker := range []string{"SyntaxError", "ParseError", "Unexpected token", "Could not resolve",
		"references missing section", "error during build", "CompileError"} {
		if strings.Contains(message, marker) {
			return &BuildError{Invalid: true, Message: message}
		}
	}
	return unavailable("Preview build could not complete: " + message)
}

// Sweep removes every directory under base not in keep (left by a crash or an older orso),
// then forgets worktrees whose directories are gone.
func Sweep(repo, base string, keep []string) {
	entries, _ := os.ReadDir(base)
	for _, e := range entries {
		p := filepath.Join(base, e.Name())
		kept := false
		for _, k := range keep {
			kept = kept || k == p
		}
		if !kept && e.IsDir() {
			_ = os.RemoveAll(p)
		}
	}
	runGitQuietly(repo, "worktree", "prune")
}

func removeWorktree(repo, dir string) {
	runGitQuietly(repo, "worktree", "remove", "--force", dir)
	_ = os.RemoveAll(dir)
	runGitQuietly(repo, "worktree", "prune")
}

// linkNodeModules lets a checkout at dir build with the dependencies installed at installed.
func linkNodeModules(installed, dir string) error {
	src := filepath.Join(installed, "node_modules")
	if _, err := os.Stat(src); err != nil {
		return nil
	}
	return os.Symlink(src, filepath.Join(dir, "node_modules"))
}
