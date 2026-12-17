package content

// Fakes for the Deps seams.

import (
	"net/http"
	"path/filepath"
	"sync"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

// events records emitted event kinds.
type events struct {
	mu    sync.Mutex
	kinds []string
	all   []map[string]any
}

func (e *events) Emit(kind string, fields map[string]any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.kinds = append(e.kinds, kind)
	all := map[string]any{"type": kind}
	for k, v := range fields {
		all[k] = v
	}
	e.all = append(e.all, all)
}

func (e *events) has(kind string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, k := range e.kinds {
		if k == kind {
			return true
		}
	}
	return false
}

type identity struct{ name, email string }

func (i identity) Identity() (string, string) { return i.name, i.email }

// previewEnv is tests/content env(change): the fixture blog/helpDocs project on a change branch when change.
func previewEnv(t *testing.T, change bool) (*env, *events) {
	dir := scaffold(t)
	write(t, filepath.Join(dir, ".gitignore"), ".astro/\nnode_modules/\n")
	write(t, filepath.Join(dir, "astro.config.mjs"), "export default {}\n")
	writeFixtureContent(t, dir, "")
	seedFixtureContent(t, dir, "")
	if change {
		run(t, dir, "checkout", "-q", "-b", "content/edit-content")
	}
	ev := &events{}
	return envWith(t, dir, Deps{Events: ev}), ev
}

func envWith(t *testing.T, dir string, deps Deps) *env {
	return envProjects(t, platform.ProjectMap{"site": {Dir: dir}}, dir, deps)
}

func envProjects(t *testing.T, projects platform.Projects, dir string, deps Deps) *env {
	mux := http.NewServeMux()
	Register(mux, projects, deps)
	return &env{t, mux, dir}
}

func arr(v any) []any { a, _ := asArr(v); return a }
