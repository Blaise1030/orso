package content

// F7.1 (#365): the content sandbox (resolveIn in fs.go) must refuse every path that leaves the
// project, so a manifest or request path can never read outside it.

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

func TestContentReadsRefusePathsThatLeaveTheProject(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "site")
	write(t, filepath.Join(root, "package.json"), "{}")
	write(t, filepath.Join(parent, "secret.md"), "top secret")
	outside := t.TempDir()
	write(t, filepath.Join(outside, "out.md"), "outside")
	if err := os.Symlink(filepath.Join(outside, "out.md"), filepath.Join(root, "link.md")); err != nil {
		t.Fatal(err)
	}

	for _, rel := range []string{
		"../secret.md",                      // escapes upward
		"src/../package.json",               // a `..` component is refused even when it lands inside
		filepath.Join(root, "package.json"), // absolute, even inside the project
		"link.md",                           // a symlink that resolves outside
	} {
		text, _, err := readFile(root, rel)
		var e *platform.Error
		if !errors.As(err, &e) || e.Code != "SANDBOX" || e.Status != 403 {
			t.Errorf("readFile(%q) = %q, %v; want a 403 SANDBOX error", rel, text, err)
		}
		if _, err := tree(root, rel); !errors.As(err, &e) || e.Code != "SANDBOX" {
			t.Errorf("tree(%q): %v; want SANDBOX", rel, err)
		}
	}
	if text, _, err := readFile(root, "package.json"); err != nil || text != "{}" {
		t.Fatalf("a plain project file must still read: %q %v", text, err)
	}
}
