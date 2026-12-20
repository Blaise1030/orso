package preview

// Ports of src/preview/watch.rs unit tests and tests/preview/watch.rs.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRelativePathsAndIgnores(t *testing.T) {
	root := "/p/site"
	if got := relative(root, "/p/site/src/pages/index.astro"); got != "src/pages/index.astro" {
		t.Fatal(got)
	}
	for _, p := range []string{root, "/elsewhere/x", "/p/site/.git/index", "/p/site/node_modules/a/b.js",
		"/p/site/dist/index.html", "/p/site/src/.astro/types.d.ts"} {
		if got := relative(root, p); got != "" {
			t.Fatal(p, got)
		}
	}
}

func TestIgnoredChurnIsNeverStored(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "node_modules/pkg"), 0o755)
	for i := range 500 {
		writeFile(t, filepath.Join(root, fmt.Sprintf("node_modules/pkg/f%d.js", i)), "x")
	}
	if got := scan(root); len(got) != 0 {
		t.Fatal(len(got))
	}
}

func TestPendingIsCappedAndCollapsesOnOverflow(t *testing.T) {
	after := map[string]entry{}
	for i := range maxPerBatch * 50 {
		after[fmt.Sprintf("src/f%d.txt", i)] = entry{}
	}
	if changed, overflow := diff(map[string]entry{}, after); !overflow || changed != nil {
		t.Fatal(len(changed), overflow)
	}
	// The next batch tracks individual paths again.
	next := map[string]entry{"src/a.txt": {}}
	for k, v := range after {
		next[k] = v
	}
	if changed, overflow := diff(after, next); overflow || len(changed) != 1 || changed["src/a.txt"] != "create" {
		t.Fatal(changed, overflow)
	}
}

func nextFsChange(t *testing.T, ch chan map[string]any, path string) map[string]any {
	t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case ev := <-ch:
			if ev["type"] == "fs.change" && ev["path"] == path {
				return ev
			}
		case <-deadline:
			t.Fatalf("no fs.change for %s", path)
		}
	}
}

func TestEditsEmitFsChangeAndIgnoredDirsStayQuiet(t *testing.T) {
	reg, events := newRegistry(), &fakeEvents{}
	p := reg.add(t, t.TempDir(), "watch-me")
	w := NewWatcher(events)
	if err := w.Start(p.ID, p.Dir); err != nil {
		t.Fatal(err)
	}
	defer w.Shutdown()
	ch := events.subscribe()

	// Ignored dirs first; a sentinel edit afterwards proves the pipeline was live.
	os.MkdirAll(filepath.Join(p.Dir, "node_modules/x"), 0o755)
	writeFile(t, filepath.Join(p.Dir, "node_modules/x/a.js"), "1")
	writeFile(t, filepath.Join(p.Dir, ".git/probe"), "1")
	writeFile(t, filepath.Join(p.Dir, "src/watched.txt"), "hello")

	ev := nextFsChange(t, ch, "src/watched.txt")
	if ev["projectId"] != p.ID || (ev["kind"] != "create" && ev["kind"] != "modify") {
		t.Fatal(ev)
	}
	time.Sleep(300 * time.Millisecond)
	for len(ch) > 0 {
		ev := <-ch
		path, _ := ev["path"].(string)
		if strings.HasPrefix(path, "node_modules") || strings.HasPrefix(path, ".git") {
			t.Fatal("ignored path leaked:", ev)
		}
	}
	os.Remove(filepath.Join(p.Dir, "src/watched.txt"))
	if ev := nextFsChange(t, ch, "src/watched.txt"); ev["kind"] != "remove" {
		t.Fatal(ev)
	}
	// Deleting the project stops the watcher.
	w.Stop(p.ID)
}

// access_events_are_not_changes: the poller compares mtime/size/type, so reading a file is no
// change while creating one is.
func TestAccessEventsAreNotChanges(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.md"), "x")
	before := scan(dir)
	if _, err := os.ReadFile(filepath.Join(dir, "a.md")); err != nil {
		t.Fatal(err)
	}
	if got, _ := diff(before, scan(dir)); len(got) != 0 {
		t.Fatal(got)
	}
	writeFile(t, filepath.Join(dir, "b.md"), "y")
	if got, _ := diff(before, scan(dir)); got["b.md"] != "create" || len(got) != 1 {
		t.Fatal(got)
	}
}

// A project is watched only while something (an open project page) holds it.
func TestHoldWatchesUntilTheLastHolderReleases(t *testing.T) {
	dir := t.TempDir()
	w := NewWatcher(&fakeEvents{})
	defer w.Shutdown()
	watching := func() bool { w.mu.Lock(); defer w.mu.Unlock(); return w.running["p"] != nil }

	if err := w.Resume("p", dir); err != nil || watching() {
		t.Fatal("an unheld project must not be watched", err)
	}
	a, err := w.Hold("p", dir)
	if err != nil || !watching() {
		t.Fatal("first hold must start watching", err)
	}
	b, _ := w.Hold("p", dir)
	a()
	a() // releasing twice is one release
	if !watching() {
		t.Fatal("a second holder keeps it watched")
	}
	w.Stop("p") // project deleted…
	if err := w.Resume("p", dir); err != nil || !watching() {
		t.Fatal("…then restored: still held, so watched again", err)
	}
	b()
	if watching() {
		t.Fatal("the last release must stop watching")
	}
	if _, err := w.Hold("p", filepath.Join(dir, "missing")); err == nil {
		t.Fatal("a missing dir is an error")
	}
	c, err := w.Hold("p", dir)
	if err != nil || !watching() {
		t.Fatal("a failed hold must not count as a holder: the next hold must start watching", err)
	}
	c()
	if watching() {
		t.Fatal("a failed hold must not count as a holder")
	}
}

// A change between the page loading its tree and the watch's first snapshot would be missed, so a
// new watch tells the page to refresh once (a project-wide fs.change) after taking it.
func TestANewWatchAsksForOneRefreshAfterItsFirstSnapshot(t *testing.T) {
	events := &fakeEvents{}
	ch := events.subscribe()
	w := NewWatcher(events)
	defer w.Shutdown()
	release, err := w.Hold("p", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ev := nextFsChange(t, ch, "")
	if ev["projectId"] != "p" || ev["kind"] != "modify" {
		t.Fatal(ev)
	}
}
