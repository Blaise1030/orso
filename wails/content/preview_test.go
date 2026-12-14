package content

// The fake preview for tests: the repo's Node stand-in for `astro dev` with the orso integration
// (packages/astro/test/fixtures/fake-devserver.mjs, as tests/common::fake_devserver runs it),
// and fakes for the Deps seams.

import (
	"bufio"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

var (
	fakeOnce sync.Once
	fakeEP   *Endpoint
	fakeErr  string
)

// fakeEndpoint starts the fake dev server once for the test binary; the test skips when node or
// the Astro package's dependencies aren't installed.
func fakeEndpoint(t *testing.T) *Endpoint {
	t.Helper()
	fakeOnce.Do(func() {
		script := must(filepath.Abs("../../packages/astro/test/fixtures/fake-devserver.mjs"))
		if _, err := os.Stat(filepath.Join(filepath.Dir(script), "../../node_modules/astro")); err != nil {
			fakeErr = "packages/astro dependencies are not installed"
			return
		}
		node, err := exec.LookPath("node")
		if err != nil {
			fakeErr = "node is not installed"
			return
		}
		const token = "test-token"
		cmd := exec.Command(node, script, "0")
		cmd.Env = append(os.Environ(), "ORSO_CONTENT_TOKEN="+token)
		out := must(cmd.StdoutPipe())
		if err := cmd.Start(); err != nil {
			fakeErr = err.Error()
			return
		}
		// The fake exits on its own after a minute; long runs restart it below.
		port := regexp.MustCompile(`http://127\.0\.0\.1:(\d+)/`)
		lines := bufio.NewScanner(out)
		for lines.Scan() {
			if m := port.FindStringSubmatch(lines.Text()); m != nil {
				fakeEP = &Endpoint{URL: "http://127.0.0.1:" + m[1] + "/__orso", Token: token}
				fakeStarted = time.Now()
				go func() {
					for lines.Scan() {
					}
					_ = cmd.Wait()
				}()
				return
			}
		}
		fakeErr = "fake dev server exited before announcing its port"
	})
	if fakeEP == nil {
		t.Skip(fakeErr)
	}
	if time.Since(fakeStarted) > 50*time.Second {
		// Past the fake's lifetime guard: start a fresh one.
		fakeOnce = sync.Once{}
		fakeEP = nil
		return fakeEndpoint(t)
	}
	return fakeEP
}

var fakeStarted time.Time

// previews is a fake Previews: ep while running, nil after stop.
type previews struct {
	mu sync.Mutex
	ep *Endpoint
}

func (p *previews) ContentEndpoint(string) (*Endpoint, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.ep, nil
}

func (p *previews) stop() { p.mu.Lock(); p.ep = nil; p.mu.Unlock() }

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

// previewEnv is tests/content env(change): the fixture blog/helpDocs project with the fake
// preview running, on a change branch when change.
func previewEnv(t *testing.T, change bool) (*env, *previews, *events) {
	dir := scaffold(t)
	write(t, filepath.Join(dir, ".gitignore"), ".astro/\nnode_modules/\n")
	write(t, filepath.Join(dir, "astro.config.mjs"), "export default {}\n")
	write(t, filepath.Join(dir, "orso.yml"), "{}\n")
	writeContentManifest(t, dir, "")
	seedFixtureContent(t, dir, "")
	if change {
		run(t, dir, "checkout", "-q", "-b", "content/edit-content")
	}
	p := &previews{ep: fakeEndpoint(t)}
	ev := &events{}
	return envWith(t, dir, Deps{Previews: p, Events: ev}), p, ev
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
