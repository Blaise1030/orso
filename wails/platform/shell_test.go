package platform

// Port of the #[cfg(test)] block in src/shell.rs.

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestLoginPathIsTheLoginShellsPath(t *testing.T) {
	path, ok := LoginPath()
	if !ok || !slices.Contains(filepath.SplitList(path), "/usr/bin") {
		t.Fatalf("%q %v", path, ok)
	}
}

func TestExecLineQuotesEveryArgument(t *testing.T) {
	got := execLine([]string{"claude", "it's a test", "$HOME", "a b"})
	if want := `exec 'claude' 'it'\''s a test' '$HOME' 'a b'`; got != want {
		t.Fatal(got)
	}
}

func TestShimDirLeadsTheLoginPath(t *testing.T) {
	got := ExecLineWithShim([]string{"claude"}, "/x/.orso/bin")
	if want := `export PATH='/x/.orso/bin':"$PATH"; exec 'claude'`; got != want {
		t.Fatal(got)
	}
}

func TestLoginShellFallbackFindsAShell(t *testing.T) {
	t.Setenv("SHELL", "")
	if s := userShell(); s == "" || s[0] != '/' {
		t.Fatal(s)
	}
}
