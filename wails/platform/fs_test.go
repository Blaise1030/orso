//go:build unix

package platform

// Port of the #[cfg(test)] block in src/fs.rs, plus end-to-end checks of Tree/ReadFile/ReadRaw.

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func code(t *testing.T, err error) string {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("not an *Error: %v", err)
	}
	return e.Code
}

func canonTemp(t *testing.T) string {
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestWritePrivateResetsPermissionsOfAStaleTmpFile(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"github.json", "installs.dat"} {
		path, tmp := filepath.Join(dir, name), filepath.Join(dir, name+".tmp")
		write(t, tmp, "old")
		os.Chmod(tmp, 0o644)
		if err := WritePrivate(path, []byte("secret")); err != nil {
			t.Fatal(err)
		}
		fi, _ := os.Stat(path)
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("%s: mode %o", name, fi.Mode().Perm())
		}
		if b, _ := os.ReadFile(path); string(b) != "secret" {
			t.Errorf("%s: %q", name, b)
		}
		if _, err := os.Stat(tmp); err == nil {
			t.Errorf("%s: tmp left behind", name)
		}
	}
}

func TestVCSNamesMatchCaseInsensitively(t *testing.T) {
	for _, n := range []string{".git", ".GIT", ".Hg", ".svn", ".bzr", "_darcs", ".jj"} {
		if !isVCSName(n) {
			t.Error(n)
		}
	}
	for _, n := range []string{"git", ".gitignore", ".github", "x.git", ""} {
		if isVCSName(n) {
			t.Error(n)
		}
	}
	if !hasVCSComponent("a/b/.git/config") || hasVCSComponent("a/.github/x") {
		t.Error("hasVCSComponent")
	}
}

// A symlink swapped in after canonicalisation: the final component is now a link out.
func TestSwappedFinalSymlinkIsRefused(t *testing.T) {
	root, outside := canonTemp(t), t.TempDir()
	write(t, filepath.Join(outside, "s.txt"), "secret")
	link := filepath.Join(root, "f.txt")
	os.Symlink(filepath.Join(outside, "s.txt"), link)
	_, _, err := openVerified(root, link, false)
	if c := code(t, err); c != "SANDBOX" {
		t.Fatal(c, err)
	}
}

// The swap happened on an intermediate dir (O_NOFOLLOW does not cover it): the fd check catches it.
func TestSwappedIntermediateSymlinkIsCaughtByFDCheck(t *testing.T) {
	root, outside := canonTemp(t), t.TempDir()
	write(t, filepath.Join(outside, "s.txt"), "secret")
	os.Symlink(outside, filepath.Join(root, "d"))
	_, _, err := openVerified(root, filepath.Join(root, "d/s.txt"), false)
	if c := code(t, err); c != "SANDBOX" {
		t.Fatal(c, err)
	}
	_, _, err = openVerified(root, filepath.Join(root, "d"), true)
	if c := code(t, err); c != "SANDBOX" {
		t.Fatal(c, err)
	}
}

func TestSwapIntoVCSDirIsCaughtByFDCheck(t *testing.T) {
	root := canonTemp(t)
	write(t, filepath.Join(root, "sub/.git/config"), "x")
	_, _, err := openVerified(root, filepath.Join(root, "sub/.git/config"), false)
	if c := code(t, err); c != "SANDBOX" {
		t.Fatal(c, err)
	}
}

func TestReadsAreCappedEvenIfTheFileGrewAfterFstat(t *testing.T) {
	data := bytes.Repeat([]byte{7}, 11)
	if b, err := readLimited(bytes.NewReader(data), 11); err != nil || len(b) != 11 {
		t.Fatal(len(b), err)
	}
	_, err := readLimited(bytes.NewReader(data), 10)
	var e *Error
	if !errors.As(err, &e) || e.Status != 413 {
		t.Fatal(err)
	}
}

func TestFifoDoesNotBlockAndIsRejected(t *testing.T) {
	root := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(root, "p"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err := openFile(root, "p")
	if c := code(t, err); c != "BADREQ" {
		t.Fatal(c, err)
	}
}

// Go-only: the public functions end to end.
func TestTreeAndReadsStayInTheSandbox(t *testing.T) {
	root, outside := canonTemp(t), t.TempDir()
	write(t, filepath.Join(root, "b.md"), "hi")
	write(t, filepath.Join(root, "a/x.txt"), "x")
	write(t, filepath.Join(root, ".git/config"), "x")
	write(t, filepath.Join(root, "bin.dat"), "\xff\xfe")
	write(t, filepath.Join(outside, "s.txt"), "secret")
	os.Symlink(filepath.Join(outside, "s.txt"), filepath.Join(root, "out"))
	os.Symlink("b.md", filepath.Join(root, "in"))
	os.Symlink(".git", filepath.Join(root, "g"))

	entries, err := Tree(root, "")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Kind+":"+e.Path)
	}
	want := "[dir:a file:b.md file:bin.dat file:in]"
	if s := fmt.Sprint(got); s != want {
		t.Fatalf("tree %s, want %s", s, want)
	}
	if e, err := Tree(root, "a"); err != nil || len(e) != 1 || e[0].Path != "a/x.txt" || *e[0].Size != 1 {
		t.Fatal(e, err)
	}

	for rel, want := range map[string]string{
		"/etc/passwd": "SANDBOX", "../x": "SANDBOX", "a/../../x": "SANDBOX", ".git/config": "SANDBOX",
		"A/.GIT/x": "SANDBOX", "out": "SANDBOX", "g/config": "SANDBOX", "nope": "ENOENT",
		"b.md/x": "BADREQ", "a": "BADREQ", "x\x00": "BADREQ",
	} {
		if _, err := ReadFile(root, rel); code(t, err) != want {
			t.Errorf("%q: %v, want %s", rel, err, want)
		}
	}
	if fc, err := ReadFile(root, "in"); err != nil || *fc.Content != "hi" || fc.Binary {
		t.Fatal(fc, err)
	}
	if fc, err := ReadFile(root, "bin.dat"); err != nil || fc.Content != nil || !fc.Binary || fc.Size != 2 {
		t.Fatal(fc, err)
	}
	if b, ct, err := ReadRaw(root, "b.md"); err != nil || string(b) != "hi" || ct != "text/plain; charset=utf-8" {
		t.Fatal(string(b), ct, err)
	}
	if _, err := Tree(root, "b.md"); code(t, err) != "BADREQ" {
		t.Fatal(err)
	}
}
