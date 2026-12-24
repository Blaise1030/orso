package updates

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// plant creates each path under dir: a folder when it ends in "/", a link when it has " -> ", or a file.
func plant(t *testing.T, dir string, paths ...string) {
	t.Helper()
	for _, path := range paths {
		var err error
		if name, target, ok := strings.Cut(path, " -> "); ok {
			err = os.Symlink(target, filepath.Join(dir, name))
		} else if err = os.MkdirAll(filepath.Dir(filepath.Join(dir, path)), 0o755); err == nil {
			if strings.HasSuffix(path, "/") {
				err = os.MkdirAll(filepath.Join(dir, path), 0o755)
			} else {
				err = os.WriteFile(filepath.Join(dir, path), []byte("x"), 0o644)
			}
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// age makes everything under dir, itself included, look last changed by ago.
func age(t *testing.T, dir string, by time.Duration) {
	t.Helper()
	then := time.Now().Add(-by)
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 { // Chtimes would change what it points at
			return exec.Command("touch", "-h", "-t", then.Format("200601021504"), path).Run()
		}
		return os.Chtimes(path, then, then)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// start is Orso starting from folder/orso.app.
func start(t *testing.T, folder string) {
	t.Helper()
	plant(t, folder, "orso.app/Contents/MacOS/orso")
	s := newService(t, newRelease(t, "0.1.0", "0.1.0").URL)
	s.exe = filepath.Join(folder, "orso.app/Contents/MacOS/orso")
	s.Run(t.Context())
}

func exists(path string) bool { _, err := os.Lstat(path); return err == nil }

// F2.6: what a crash can leave behind is deleted at the next start, a day later.
func TestOldLeftoversAreDeleted(t *testing.T) {
	for name, contents := range map[string][]string{
		"unpacked":          {"orso.app/Contents/MacOS/orso"},
		"downloading":       {".artifact"},
		"downloaded":        {"orso-aarch64-apple-darwin.app.zip"},
		"downloaded, Intel": {"orso-x86_64-apple-darwin.app.zip"},
		"unpacking":         {"orso-aarch64-apple-darwin.app.zip", ".payload-123/orso.app/Contents/Info.plist"},
		"about to unpack":   {"orso-aarch64-apple-darwin.app.zip", ".payload-123/"},
		"just unpacked":     {"orso.app/Contents/MacOS/orso", ".payload-123/"},
		"nothing in it yet": {},
	} {
		t.Run(name, func(t *testing.T) {
			apps := t.TempDir()
			left := filepath.Join(apps, "wails-update-2119090831")
			plant(t, apps, "wails-update-2119090831/", "notes.txt")
			plant(t, left, contents...)
			age(t, left, 25*time.Hour)
			start(t, apps)
			if exists(left) {
				t.Error("the leftover is still there")
			}
			if !exists(filepath.Join(apps, "orso.app/Contents/MacOS/orso")) || !exists(filepath.Join(apps, "notes.txt")) {
				t.Error("something else was deleted")
			}
		})
	}
}

// F2.6: the folder is often /Applications, so anything that could be someone else's stays.
func TestAnythingElseIsLeftAlone(t *testing.T) {
	const dir = "wails-update-1"
	for name, c := range map[string]struct {
		folder   string
		contents []string
		age      time.Duration
	}{
		"fresh":                          {dir, []string{"orso.app/Contents/MacOS/orso"}, 23 * time.Hour},
		"from the future":                {dir, []string{"orso.app/Contents/MacOS/orso"}, -48 * time.Hour},
		"another app":                    {dir, []string{"other.app/Contents/MacOS/other"}, 48 * time.Hour},
		"another app beside Orso's":      {dir, []string{"orso.app/Contents/MacOS/orso", "other.app/Contents/MacOS/other"}, 48 * time.Hour},
		"a file beside Orso's":           {dir, []string{"orso.app/Contents/MacOS/orso", "notes.txt"}, 48 * time.Hour},
		"orso.app is a file":             {dir, []string{"orso.app"}, 48 * time.Hour},
		"orso.app is a link":             {dir, []string{"orso.app -> ../mine"}, 48 * time.Hour},
		"the download is a folder":       {dir, []string{".artifact/notes.txt"}, 48 * time.Hour},
		"the download is a link":         {dir, []string{".artifact -> ../mine/notes.txt"}, 48 * time.Hour},
		"another download":               {dir, []string{"other-aarch64-apple-darwin.app.zip"}, 48 * time.Hour},
		"unpacking another app":          {dir, []string{".payload-123/other.app/Contents/Info.plist"}, 48 * time.Hour},
		"unpacking a file":               {dir, []string{".payload-123/orso.app"}, 48 * time.Hour},
		"the unpacking is a link":        {dir, []string{".payload-123 -> ../copy"}, 48 * time.Hour},
		"unpacking Orso and another app": {dir, []string{".payload-123/orso.app/Contents/Info.plist", ".payload-123/other.app/Contents/Info.plist"}, 48 * time.Hour},
		"a hidden file beside Orso's":    {dir, []string{"orso.app/Contents/MacOS/orso", ".notes"}, 48 * time.Hour},
		"the zip is a folder":            {dir, []string{"orso-aarch64-apple-darwin.app.zip/notes.txt"}, 48 * time.Hour},
		"a name around it":               {"my-wails-update-1", []string{"orso.app/Contents/MacOS/orso"}, 48 * time.Hour},
		"a name the package never makes": {"wails-update-notes", []string{"orso.app/Contents/MacOS/orso"}, 48 * time.Hour},
		"Finder's name for a duplicate":  {"wails-update-1 copy", []string{"orso.app/Contents/MacOS/orso"}, 48 * time.Hour},
		"another case":                   {"Wails-Update-1", []string{"orso.app/Contents/MacOS/orso"}, 48 * time.Hour},
		"in a folder below":              {"tools/wails-update-1", []string{"orso.app/Contents/MacOS/orso"}, 48 * time.Hour},
	} {
		t.Run(name, func(t *testing.T) {
			apps := t.TempDir()
			plant(t, apps, "mine/notes.txt", "copy/orso.app/notes.txt", c.folder+"/")
			plant(t, filepath.Join(apps, c.folder), c.contents...)
			age(t, apps, c.age)
			start(t, apps)
			for _, path := range append(c.contents, "") {
				path, _, _ = strings.Cut(path, " -> ")
				if !exists(filepath.Join(apps, c.folder, path)) {
					t.Errorf("%s/%s was deleted", c.folder, path)
				}
			}
			if !exists(filepath.Join(apps, "mine/notes.txt")) {
				t.Error("the folder a link points at was emptied")
			}
		})
	}
}

// F2.6: a link or a file with the folder's name isn't the folder.
func TestOnlyARealFolderIsDeleted(t *testing.T) {
	apps, elsewhere := t.TempDir(), t.TempDir()
	plant(t, elsewhere, "orso.app/Contents/MacOS/orso")
	plant(t, apps, "wails-update-1 -> "+elsewhere, "wails-update-2")
	age(t, elsewhere, 48*time.Hour)
	age(t, apps, 48*time.Hour)
	start(t, apps)
	for _, path := range []string{filepath.Join(apps, "wails-update-1"), filepath.Join(apps, "wails-update-2"), filepath.Join(elsewhere, "orso.app/Contents/MacOS/orso")} {
		if !exists(path) {
			t.Errorf("%s was deleted", path)
		}
	}
}

// F2.6: a folder just made is kept, however old the app in it is.
func TestAFreshFolderWithAnOldAppIsLeftAlone(t *testing.T) {
	apps := t.TempDir()
	left := filepath.Join(apps, "wails-update-1")
	plant(t, left, "orso.app/Contents/MacOS/orso")
	age(t, filepath.Join(left, "orso.app"), 48*time.Hour)
	start(t, apps)
	if !exists(filepath.Join(left, "orso.app/Contents/MacOS/orso")) {
		t.Error("the copy was deleted")
	}
}

// F2.6: a download still being written keeps its folder, however long ago the folder was made.
func TestADownloadInProgressIsLeftAlone(t *testing.T) {
	apps := t.TempDir()
	left := filepath.Join(apps, "wails-update-1")
	plant(t, left, ".artifact")
	age(t, left, 48*time.Hour)
	if err := os.Chtimes(filepath.Join(left, ".artifact"), time.Now(), time.Now()); err != nil {
		t.Fatal(err)
	}
	start(t, apps)
	if !exists(filepath.Join(left, ".artifact")) {
		t.Error("the download was deleted")
	}
}

// F2.6: the running app is never deleted, not even when it was opened from such a folder; and only an app
// has a folder to tidy.
func TestTheRunningAppIsNeverDeleted(t *testing.T) {
	inside := filepath.Join(t.TempDir(), "wails-update-1")
	plant(t, inside, "orso.app/Contents/MacOS/orso")
	s := newService(t, newRelease(t, "0.1.0", "0.1.0").URL)
	s.exe = filepath.Join(inside, "orso.app/Contents/MacOS/orso")
	age(t, inside, 48*time.Hour)
	s.Run(t.Context())
	if !exists(filepath.Join(inside, "orso.app/Contents/MacOS/orso")) {
		t.Error("the running app was deleted")
	}

	for _, exe := range []string{"orso", "a/b/c/orso"} { // as deep as in an .app, too
		bin := t.TempDir()
		plant(t, bin, "wails-update-1/orso.app/Contents/MacOS/orso", exe)
		age(t, bin, 48*time.Hour)
		s := newService(t, newRelease(t, "0.1.0", "0.1.0").URL)
		s.exe = filepath.Join(bin, exe)
		s.Run(t.Context())
		if !exists(filepath.Join(bin, "wails-update-1/orso.app/Contents/MacOS/orso")) {
			t.Errorf("%s, outside an .app, deleted a folder", exe)
		}
	}
}
