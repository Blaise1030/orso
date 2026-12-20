package preview

// Per-project file watcher → `fs.change` events (src/preview/watch.rs).
//
// Each change is emitted as {projectId, path, kind} with path project-relative and
// `/`-separated. VCS and build-output directories are ignored. Past maxPerBatch distinct paths
// in one batch a single project-wide event (path "") goes out instead.
//
// shortcut: polls the tree every coalesce interval instead of using OS notifications (no
// fsnotify dependency in wails/go.mod); memory is one entry per watched file. Swap in fsnotify
// or kqueue/inotify if large sites make the walk costly.

import (
	"encoding/json"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	coalesce    = 100 * time.Millisecond
	maxPerBatch = 200
)

var ignoredDirs = map[string]bool{".git": true, "node_modules": true, "dist": true, ".astro": true,
	".vite": true, ".wrangler": true, ".cache": true}

// Watcher runs one watch loop per held project: only projects open in the UI are watched, so
// idle projects cost nothing.
type Watcher struct {
	events  Events
	mu      sync.Mutex
	running map[string]chan struct{}
	holdMu  sync.Mutex // guards holders; never held across a scan
	holders map[string]int
}

func NewWatcher(events Events) *Watcher {
	return &Watcher{events: events, running: map[string]chan struct{}{}, holders: map[string]int{}}
}

// Hold watches dir for project id until every holder has released it; release is idempotent.
func (w *Watcher) Hold(id, dir string) (release func(), err error) {
	w.holdMu.Lock()
	first := w.holders[id] == 0
	w.holders[id]++
	w.holdMu.Unlock()
	var once sync.Once
	release = func() { once.Do(func() { w.release(id) }) }
	if first {
		if err := w.startHeld(id, dir); err != nil {
			release()
			return nil, err
		}
	}
	return release, nil
}

func (w *Watcher) release(id string) {
	w.holdMu.Lock()
	defer w.holdMu.Unlock()
	if w.holders[id]--; w.holders[id] <= 0 {
		delete(w.holders, id)
		w.Stop(id)
	}
}

// Resume restarts a held project's watch after a Stop (a delete that failed); unheld, no-op.
func (w *Watcher) Resume(id, dir string) error {
	w.holdMu.Lock()
	held := w.holders[id] > 0
	w.holdMu.Unlock()
	if !held {
		return nil
	}
	return w.startHeld(id, dir)
}

// startHeld runs Start outside holdMu (a large project's first scan is slow and must not stall
// other projects' holds), then undoes it if every holder released the project meanwhile.
func (w *Watcher) startHeld(id, dir string) error {
	if err := w.Start(id, dir); err != nil {
		return err
	}
	w.holdMu.Lock()
	defer w.holdMu.Unlock()
	if w.holders[id] == 0 {
		w.Stop(id)
	}
	return nil
}

// Follow serves one client connection's watch messages until recv fails: each
// {"type":"watch","projectId":id} ("" for none) moves the connection's single hold to that
// project, and returning releases it. dirOf resolves a project id to its folder.
//
// shortcut: a hold that fails (unknown project, missing folder) is only logged and not retried
// until the client names a project again; report it to the client if users hit it.
func (w *Watcher) Follow(recv func() (string, error), dirOf func(id string) (string, error)) {
	release := func() {}
	defer func() { release() }()
	for {
		text, err := recv()
		if err != nil {
			return
		}
		var m struct {
			Type      string `json:"type"`
			ProjectID string `json:"projectId"`
		}
		if json.Unmarshal([]byte(text), &m) != nil || m.Type != "watch" {
			continue
		}
		next := func() {}
		if m.ProjectID != "" {
			dir, err := dirOf(m.ProjectID)
			if err == nil {
				next, err = w.Hold(m.ProjectID, dir)
			}
			if err != nil {
				log.Printf("orso: cannot watch %q: %v", m.ProjectID, err)
				next = func() {}
			}
		}
		release() // after the new hold, so re-sending the same project never restarts it
		release = next
	}
}

type entry struct {
	mod  time.Time
	size int64
	mode fs.FileMode
}

// relative: project-relative `/` path, or "" for the root, paths outside it and anything
// under an ignored directory.
func relative(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return ""
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for _, p := range parts {
		if ignoredDirs[p] || p == "" || p == ".." {
			return ""
		}
	}
	return strings.Join(parts, "/")
}

func scan(root string) map[string]entry {
	out := map[string]entry{}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p == root {
			return nil
		}
		if d.IsDir() && ignoredDirs[d.Name()] {
			return filepath.SkipDir
		}
		rel := relative(root, p)
		if rel == "" {
			return nil
		}
		if info, err := d.Info(); err == nil {
			e := entry{mode: info.Mode().Type()}
			if !d.IsDir() { // a directory's mtime moves with its entries, which are reported anyway
				e.mod, e.size = info.ModTime(), info.Size()
			}
			out[rel] = e
		}
		return nil
	})
	return out
}

// changes between two scans, path → kind, collapsed to nil+true past maxPerBatch.
func diff(before, after map[string]entry) (map[string]string, bool) {
	out := map[string]string{}
	for p, a := range after {
		b, ok := before[p]
		switch {
		case !ok:
			out[p] = "create"
		case a != b:
			out[p] = "modify"
		}
		if len(out) > maxPerBatch {
			return nil, true
		}
	}
	for p := range before {
		if _, ok := after[p]; !ok {
			out[p] = "remove"
			if len(out) > maxPerBatch {
				return nil, true
			}
		}
	}
	return out, false
}

// Start (re)starts watching dir for project id.
func (w *Watcher) Start(id, dir string) error {
	// macOS reports canonical paths (/var → /private/var); work from the same.
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	if _, err := os.Stat(root); err != nil {
		return err
	}
	stop := make(chan struct{})
	snapshot := scan(root)
	w.mu.Lock()
	if old := w.running[id]; old != nil {
		close(old)
	}
	w.running[id] = stop
	w.mu.Unlock()
	// Changes made before the first snapshot went unseen: the client refreshes the whole project.
	w.events.Emit("fs.change", map[string]any{"projectId": id, "path": "", "kind": "modify"})
	go func() {
		t := time.NewTicker(coalesce)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
			}
			now := scan(root)
			changed, overflow := diff(snapshot, now)
			snapshot = now
			if overflow {
				w.events.Emit("fs.change", map[string]any{"projectId": id, "path": "", "kind": "modify"})
				continue
			}
			paths := make([]string, 0, len(changed))
			for p := range changed {
				paths = append(paths, p)
			}
			sort.Strings(paths)
			for _, p := range paths {
				w.events.Emit("fs.change", map[string]any{"projectId": id, "path": p, "kind": changed[p]})
			}
		}
	}()
	return nil
}

func (w *Watcher) Stop(id string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if old := w.running[id]; old != nil {
		close(old)
		delete(w.running, id)
	}
}

func (w *Watcher) Shutdown() {
	w.mu.Lock()
	defer w.mu.Unlock()
	for id, stop := range w.running {
		close(stop)
		delete(w.running, id)
	}
}
