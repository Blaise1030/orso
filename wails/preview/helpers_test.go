package preview

// Test fakes for the seams this package declares: the project registry, the event bus and
// the settings reader. Projects live in a t.TempDir(); nothing touches a real checkout.

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

// must panics on err, which fails the running test.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// --- events ---

type fakeEvents struct {
	mu   sync.Mutex
	subs []chan map[string]any
}

func (e *fakeEvents) Emit(kind string, data map[string]any) {
	ev := map[string]any{"type": kind}
	for k, v := range data {
		ev[k] = v
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, s := range e.subs {
		select {
		case s <- ev:
		default: // a slow test subscriber loses events, like a lagging broadcast receiver
		}
	}
}

func (e *fakeEvents) subscribe() chan map[string]any {
	ch := make(chan map[string]any, 4096)
	e.mu.Lock()
	e.subs = append(e.subs, ch)
	e.mu.Unlock()
	return ch
}

// --- registry ---

type fakeRegistry struct {
	mu         sync.Mutex
	order      []string
	projects   map[string]*Project
	failWrites bool // like projects.json turned into a directory
}

func newRegistry() *fakeRegistry { return &fakeRegistry{projects: map[string]*Project{}} }

func freePort() int {
	l := must(net.Listen("tcp", "127.0.0.1:0"))
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// add registers project id with a git checkout under root (README committed).
func (r *fakeRegistry) add(t testing.TB, root, id string) Project {
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "README.md"), []byte("hello\n"), 0o644)
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"},
		{"-c", "user.name=Ada", "-c", "user.email=ada@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "init"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	p := &Project{ID: id, Dir: dir, Port: freePort(), Devserver: Starting}
	r.mu.Lock()
	r.projects[id] = p
	r.order = append(r.order, id)
	r.mu.Unlock()
	return *p
}

func (r *fakeRegistry) Get(id string) (Project, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.projects[id]
	if !ok {
		return Project{}, false
	}
	return *p, true
}

func (r *fakeRegistry) List() []Project {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []Project
	for _, id := range r.order {
		out = append(out, *r.projects[id])
	}
	return out
}

func (r *fakeRegistry) ClaimedPorts() map[int]bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[int]bool{}
	for _, p := range r.projects {
		out[p.Port] = true
	}
	return out
}

func (r *fakeRegistry) SetDevserver(id, state string) (string, int, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.projects[id]
	if !ok {
		return "", 0, false
	}
	prev, port := p.Devserver, p.Port
	p.Devserver = state
	return prev, port, true
}

func (r *fakeRegistry) EnsureFreePort(id string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.projects[id]
	if !ok {
		return 0, platform.Enoent("no such project: " + id)
	}
	shared := false
	for _, o := range r.projects {
		shared = shared || (o != p && o.Port == p.Port)
	}
	if l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p.Port)); err == nil && !shared && p.Port != 0 {
		l.Close()
		return p.Port, nil
	}
	if r.failWrites {
		return 0, platform.IOErr("cannot write projects.json")
	}
	p.Port = freePort()
	return p.Port, nil
}

func (r *fakeRegistry) SetPort(id string, port int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.projects[id]
	if !ok {
		return platform.Enoent("no such project: " + id)
	}
	if p.Port == port {
		return nil
	}
	if r.failWrites {
		return platform.IOErr("cannot write projects.json")
	}
	p.Port = port
	return nil
}

func (r *fakeRegistry) Info(id string) (any, error) {
	p, ok := r.Get(id)
	if !ok {
		return nil, platform.Enoent("no such project: " + id)
	}
	return map[string]any{"id": p.ID, "port": p.Port, "devserver": p.Devserver}, nil
}

func (r *fakeRegistry) state(id string) string {
	p, _ := r.Get(id)
	return p.Devserver
}

// --- settings: orso.json with root, installDir, install and dev ---

type fakeSettings struct{}

func (fakeSettings) File(project string) string {
	if _, err := os.Lstat(filepath.Join(project, "orso.yml")); err == nil {
		return "orso.yml"
	}
	if _, err := os.Lstat(filepath.Join(project, "orso.json")); err == nil {
		return "orso.json"
	}
	return "orso.yml"
}

func (s fakeSettings) HasFile(project string) bool {
	for _, n := range []string{"orso.yml", "orso.json"} {
		if st, err := os.Stat(filepath.Join(project, n)); err == nil && st.Mode().IsRegular() {
			return true
		}
	}
	return false
}

func (s fakeSettings) raw(project string) (map[string]any, bool) {
	b, err := os.ReadFile(filepath.Join(project, "orso.json"))
	if err != nil {
		return nil, false
	}
	var m map[string]any
	if json.Unmarshal(b, &m) != nil {
		return nil, false
	}
	return m, true
}

func (s fakeSettings) Load(project string) (SiteSettings, error) {
	out := DefaultSettings(project)
	m, ok := s.raw(project)
	if !ok {
		return out, nil
	}
	if v, ok := m["root"].(string); ok {
		out.SiteDir = filepath.Join(project, v)
	}
	if v, ok := m["installDir"].(string); ok {
		out.InstallDir = filepath.Join(project, v)
	}
	if v, ok := m["install"].(string); ok {
		out.Install = v
	}
	if v, ok := m["dev"].(string); ok {
		if !strings.Contains(v, "{port}") {
			return out, fmt.Errorf("%s: dev must contain {port}", s.File(project))
		}
		out.Dev = v
	}
	return out, nil
}

func (s fakeSettings) InstallDirLenient(project string) string {
	if m, ok := s.raw(project); ok {
		if v, ok := m["installDir"].(string); ok {
			return filepath.Join(project, v)
		}
	}
	return project
}

// --- waiting ---

const timeout = 10 * time.Second

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	start := time.Now()
	for !cond() {
		if time.Since(start) > timeout {
			t.Fatalf("timed out: %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func writeFile(t testing.TB, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
