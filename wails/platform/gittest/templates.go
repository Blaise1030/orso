package gittest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// SeedTemplates seeds root/Blaise1030/orso.git, a bare stand-in for orso's GitHub repo: this
// checkout's templates/ (tracked and new files) plus a README.md outside them, committed on
// main. It returns root as a file:// git URL base (github.Config.GitURL), so creating a
// project downloads its template from here, never the network. The repo allows --filter, as
// GitHub does; git ignores the filter for a plain path, so use the file:// URL.
func SeedTemplates(t testing.TB, root string) string {
	t.Helper()
	once.Do(func() { cache, cacheErr = seed() })
	if cacheErr != nil {
		t.Fatal(cacheErr)
	}
	bare := filepath.Join(root, "Blaise1030", "orso.git")
	// No background gc after a test pushes to it: it would still be writing when the test removes it.
	for _, args := range [][]string{{"clone", "-q", "--bare", cache, bare}, {"-C", bare, "config", "uploadpack.allowFilter", "true"},
		{"-C", bare, "config", "receive.autogc", "false"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return "file://" + root
}

// The seeded repo, made once per test binary, which every SeedTemplates clones.
// shortcut: it stays in the OS temp dir after the run (about 1 MB); clean it if runs pile up.
var (
	once     sync.Once
	cache    string
	cacheErr error
)

func seed() (string, error) {
	run := func(dir string, args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null",
			"-c", "user.name=orso", "-c", "user.email=orso@localhost",
			// No background repack after the commit: it races the --bare clone below, which then misses objects.
			"-c", "gc.auto=0", "-c", "maintenance.auto=false"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("git %v: %v", args, err)
		}
		return string(out), nil
	}
	top, err := run(".", "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	checkout := strings.TrimSpace(top)
	list, err := run(checkout, "ls-files", "-co", "--exclude-standard", "-z", "--", "templates")
	if err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp("", "orso-gittest-templates-")
	if err != nil {
		return "", err
	}
	src := filepath.Join(tmp, "src")
	for _, rel := range strings.Split(list, "\x00") {
		if rel == "" {
			continue
		}
		if err := copyEntry(filepath.Join(checkout, rel), filepath.Join(src, rel)); err != nil {
			return "", err
		}
	}
	if err := os.WriteFile(filepath.Join(src, "README.md"), []byte("outside templates/\n"), 0o644); err != nil {
		return "", err
	}
	bare := filepath.Join(tmp, "orso.git")
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"commit", "-q", "-m", "templates"}, {"clone", "-q", "--bare", src, bare}} {
		if _, err := run(src, args...); err != nil {
			return "", err
		}
	}
	return bare, nil
}

// copyEntry copies one file or symlink, keeping the symlink as one.
func copyEntry(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	if link, err := os.Readlink(from); err == nil {
		return os.Symlink(link, to)
	}
	data, err := os.ReadFile(from)
	if os.IsNotExist(err) {
		return nil // deleted in the working tree but still tracked
	}
	if err != nil {
		return err
	}
	return os.WriteFile(to, data, 0o644)
}
