package projects

// Shared fakes and helpers for the ported tests.

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/Blaise1030/orso/wails/platform/gittest"
)

const repoRoot = "../.."

func testAssets(t *testing.T) Assets {
	schema, err := os.ReadFile(filepath.Join(repoRoot, SchemaPath))
	if err != nil {
		t.Fatal(err)
	}
	// The same layout static/gen.go embeds: the vendored skills plus orso's own bundled ones.
	skills := t.TempDir()
	if err := os.CopyFS(skills, os.DirFS(filepath.Join(repoRoot, "skills/vendor/vibesdk"))); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(filepath.Join(skills, "send-orso-feedback"), os.DirFS(filepath.Join(repoRoot, "skills/send-orso-feedback"))); err != nil {
		t.Fatal(err)
	}
	return Assets{Skills: os.DirFS(skills), Schema: schema}
}

// fakeSettings stands in for the settings port: defaults when there is no file, `dev` must
// contain {port}, and `root` is not checked.
type fakeSettings struct{}

func (fakeSettings) Load(dir string) (Loaded, error) {
	file := settingsFile(dir)
	s := Loaded{Root: ".", InstallDir: ".", Install: DefaultInstall}
	raw, err := os.ReadFile(filepath.Join(dir, file))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	var v map[string]any
	if err == nil {
		err = yaml.Unmarshal(raw, &v)
	}
	if err != nil {
		return s, errors.New(file + ": invalid settings")
	}
	if dev, ok := v["dev"].(string); ok && !strings.Contains(dev, "{port}") {
		return s, errors.New(file + ": dev must contain {port}")
	}
	if root, ok := v["root"].(string); ok {
		s.Root = root
	}
	if d, ok := v["installDir"].(string); ok {
		s.InstallDir = d
	}
	if i, ok := v["install"].(string); ok {
		s.Install = i
	}
	return s, nil
}

func (fakeSettings) InstallDirLenient(dir string) string { return dir }
func (fakeSettings) HasFile(dir string) bool {
	for _, f := range []string{"orso.yml", "orso.yaml", "orso.json"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
			return true
		}
	}
	return false
}

type fakeGitHub struct {
	mu       sync.Mutex
	identity Identity
	gitURL   string          // CloneURL's base; "" for one that never resolves
	noPush   map[string]bool // repos CanPush says no to
}

func (g *fakeGitHub) Identity() Identity {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.identity
}
func (g *fakeGitHub) ValidateRepo(repo string) (string, error) { return repo, nil }
func (g *fakeGitHub) GitEnv() ([]string, error)                { return nil, nil }
func (g *fakeGitHub) CloneURL(repo string) string {
	return cmp.Or(g.gitURL, "file:///nonexistent") + "/" + repo + ".git"
}
func (g *fakeGitHub) CanPush(repo string) (bool, error) { return !g.noPush[repo], nil }

// fakeRuntime parks projects without a settings file as needsSetup, like the dev server
// supervisor, and marks the rest ready.
type fakeRuntime struct{ reg *Registry }

func (f fakeRuntime) Start(id string) error {
	p, ok := f.reg.Get(id)
	if !ok {
		return errors.New("no such project")
	}
	status := Ready
	if _, err := os.Stat(filepath.Join(p.Dir, settingsFile(p.Dir))); err != nil {
		status = NeedsSetup
	}
	f.reg.SetDevserver(id, status)
	return nil
}
func (fakeRuntime) Stop(string)                 {}
func (fakeRuntime) SetAutoApprove(string, bool) {}

// openReg is AppState::with_scaffold_install(config, install).
func openReg(t *testing.T, dir string, install bool) *Registry {
	return Open(dir, Options{Install: install, Assets: testAssets(t), Settings: fakeSettings{},
		TemplateRepo: TemplateRepo(gittest.SeedTemplates(t, t.TempDir())), GitURL: "https://github.com"})
}

type testApp struct {
	reg *Registry
	mux *http.ServeMux
}

// app is the router with install skipped.
func app(t *testing.T, dir string) testApp {
	return appFor(openReg(t, dir, false))
}

func appFor(reg *Registry) testApp {
	mux := http.NewServeMux()
	Register(mux, reg, &fakeGitHub{identity: OrsoIdentity()}, fakeRuntime{reg})
	return testApp{reg, mux}
}

// call sends method uri with body (nil for none) and decodes the JSON reply.
func (a testApp) call(method, uri string, body any) (int, map[string]any) {
	var reader *bytes.Reader
	switch b := body.(type) {
	case nil:
		reader = bytes.NewReader(nil)
	case string:
		reader = bytes.NewReader([]byte(b))
	default:
		data, _ := json.Marshal(b)
		reader = bytes.NewReader(data)
	}
	req := httptest.NewRequest(method, uri, reader)
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func (a testApp) create(t *testing.T, name string) map[string]any {
	t.Helper()
	status, body := a.call("POST", "/api/projects", map[string]any{"name": name})
	if status != http.StatusCreated {
		t.Fatalf("create %q: %d %v", name, status, body)
	}
	return body
}

func (a testApp) list(t *testing.T) []any {
	t.Helper()
	status, body := a.call("GET", "/api/projects", nil)
	if status != http.StatusOK {
		t.Fatalf("list: %d %v", status, body)
	}
	return body["projects"].([]any)
}

func gitCLI(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

func errCode(body map[string]any) any {
	if e, ok := body["error"].(map[string]any); ok {
		return e["code"]
	}
	return nil
}

func isFile(p string) bool { st, err := os.Stat(p); return err == nil && st.Mode().IsRegular() }
func isDir(p string) bool  { st, err := os.Stat(p); return err == nil && st.IsDir() }
func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
