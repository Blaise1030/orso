package preview

// Ports of src/preview/devserver.rs unit tests and tests/preview/devserver.rs: supervision
// driven by stand-in shell scripts, no npm or Astro needed.

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestReadyLineDetection(t *testing.T) {
	for line, want := range map[string]int{
		"\x1b[2m ┃ \x1b[22mLocal    \x1b[1mhttp://localhost:4321/\x1b[22m": 4321,
		"  ➜  Local:   http://127.0.0.1:5173/":                             5173,
		// Astro's --json logging keeps the URL in the message.
		`{"message":" astro  v7.3.5 ready in 657 ms\n┃ Local    http://127.0.0.1:4999/","label":"SKIP_FORMAT","level":"info"}`: 4999,
	} {
		if got, ok := ReadyPort(line); !ok || got != want {
			t.Errorf("%q: %d %v", line, got, ok)
		}
	}
	for _, line := range []string{" ┃ Network  use --host to expose", "Network http://192.168.1.4:4321/",
		"astro v7 ready in 300 ms", "see http://example.com:80/ for docs"} {
		if _, ok := ReadyPort(line); ok {
			t.Errorf("%q matched", line)
		}
	}
}

func envMap(env []string) map[string]string {
	m := map[string]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		m[k] = v
	}
	return m
}

func TestDevServerEnvNamesThePreviewOriginAndAppOrigins(t *testing.T) {
	spec := LaunchSpec{ProjectID: "site", Dir: "/tmp/site", Port: 4567, PreviewPort: 4999}
	env := envMap(launchEnv(spec, "tok", []string{"http://127.0.0.1:7800", "http://localhost:5173"}))
	if env["ORSO_CONTENT_TOKEN"] != "tok" || env["ORSO_PREVIEW_PORT"] != "4999" ||
		env["ORSO_APP_ORIGINS"] != "http://127.0.0.1:7800,http://localhost:5173" {
		t.Fatal(env)
	}
	for _, gone := range []string{"PUBLIC_BASE", "ORSO_DEV_PORT", "ORSO_PROXY_PORT"} {
		if _, ok := env[gone]; ok {
			t.Fatal(gone)
		}
	}
	spec.PreviewPort = 0
	bare := envMap(launchEnv(spec, "tok", nil))
	if _, ok := bare["ORSO_PREVIEW_PORT"]; ok {
		t.Fatal(bare)
	}
	if _, ok := bare["ORSO_APP_ORIGINS"]; ok {
		t.Fatal(bare)
	}
}

func TestConfiguredCommandLine(t *testing.T) {
	spec := LaunchSpec{ProjectID: "site", Dir: "/tmp/site", Port: 4567}
	cmd := configuredCommand(DefaultSettings(spec.Dir), spec)
	if cmd.Args[0] != "sh" || !reflect.DeepEqual(cmd.Args[1:], []string{"-c", "npm run dev -- --port 4567 --host 127.0.0.1 --ignore-lock"}) || cmd.Dir != "/tmp/site" {
		t.Fatal(cmd.Args, cmd.Dir)
	}
	s := DefaultSettings(spec.Dir)
	s.SiteDir = "/tmp/site/site" // a configured subfolder root is the working directory
	if cmd := configuredCommand(s, spec); cmd.Dir != "/tmp/site/site" {
		t.Fatal(cmd.Dir)
	}
}

var settings = fakeSettings{}

func TestFingerprintCoversEachLockfile(t *testing.T) {
	dir := t.TempDir()
	if depsStale(settings, dir) {
		t.Fatal("no package.json: nothing to install")
	}
	writeFile(t, filepath.Join(dir, "package.json"), `{"dependencies":{}}`)
	if !depsStale(settings, dir) {
		t.Fatal("never installed")
	}
	RecordDeps(settings, dir)
	if depsStale(settings, dir) {
		t.Fatal("stale after record")
	}
	writeFile(t, filepath.Join(dir, "package.json"), `{"dependencies":{"x":"1"}}`)
	if !depsStale(settings, dir) {
		t.Fatal("manifest changed")
	}
	for _, lock := range lockfiles {
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, "package.json"), `{"name":"site"}`)
		RecordDeps(settings, dir)
		if depsStale(settings, dir) {
			t.Fatal(lock, "stale after record")
		}
		writeFile(t, filepath.Join(dir, lock), "{}")
		if !depsStale(settings, dir) {
			t.Fatal(lock, "writing the lockfile does not make deps stale")
		}
	}
}

func siteAndRoot(t *testing.T) string {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "site"), 0o755)
	writeFile(t, filepath.Join(dir, "site/astro.config.mjs"), "export default {};\n")
	writeFile(t, filepath.Join(dir, "orso.json"), `{"root":"site","installDir":"."}`)
	writeFile(t, filepath.Join(dir, "package.json"), `{"name":"root"}`)
	writeFile(t, filepath.Join(dir, "site/package.json"), `{"name":"site"}`)
	return dir
}

func TestFingerprintCoversSiteAndInstallManifests(t *testing.T) {
	dir := siteAndRoot(t)
	RecordDeps(settings, dir)
	steps := []struct{ file, content string }{{"site/package.json", `{"name":"site2"}`}, {"package.json", `{"name":"root2"}`}}
	for _, s := range steps {
		if depsStale(settings, dir) {
			t.Fatal("stale after record")
		}
		writeFile(t, filepath.Join(dir, s.file), s.content)
		if !depsStale(settings, dir) {
			t.Fatal(s.file, "changed but not stale")
		}
		RecordDeps(settings, dir)
	}
}

func TestFingerprintCoversSettingsFile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "package.json"), `{"name":"site"}`)
	RecordDeps(settings, dir)
	for _, step := range []func(){
		func() { writeFile(t, filepath.Join(dir, "orso.json"), `{"install":"true"}`) },
		func() { writeFile(t, filepath.Join(dir, "orso.json"), `{"install":"echo hi"}`) },
		func() { os.Remove(filepath.Join(dir, "orso.json")) },
	} {
		if depsStale(settings, dir) {
			t.Fatal("stale after record")
		}
		step()
		if !depsStale(settings, dir) {
			t.Fatal("settings changed but not stale")
		}
		RecordDeps(settings, dir)
	}
}

func TestMarkerLivesInInstallDir(t *testing.T) {
	dir := siteAndRoot(t)
	RecordDeps(settings, dir)
	if _, err := os.Stat(filepath.Join(dir, "node_modules/.orso-deps")); err != nil {
		t.Fatal(err)
	}
	dir = t.TempDir()
	os.MkdirAll(filepath.Join(dir, "vendor"), 0o755)
	writeFile(t, filepath.Join(dir, "orso.json"), `{"installDir":"vendor"}`)
	writeFile(t, filepath.Join(dir, "vendor/package.json"), `{"name":"v"}`)
	RecordDeps(settings, dir)
	if _, err := os.Stat(filepath.Join(dir, "vendor/node_modules/.orso-deps")); err != nil || depsStale(settings, dir) {
		t.Fatal(err)
	}
}

func TestInvalidSettingsStillFingerprint(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "orso.json"), `{"dev":"x"}`)
	writeFile(t, filepath.Join(dir, "package.json"), `{"name":"site"}`)
	if depsFingerprint(settings, dir) == "" {
		t.Fatal("no fingerprint")
	}
	RecordDeps(settings, dir)
	if _, err := os.Stat(filepath.Join(dir, "node_modules/.orso-deps")); err != nil || depsStale(settings, dir) {
		t.Fatal("default installDir is the project dir", err)
	}
}

func TestNoManifestMeansNeverStale(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "package-lock.json"), "{}")
	if depsFingerprint(settings, dir) != "" || depsStale(settings, dir) {
		t.Fatal("non-Node repos never reinstall")
	}
}

func TestTailIsBoundedAndClean(t *testing.T) {
	var tb tailBuf
	for i := range 100 {
		tb.push(fmt.Sprintf("\x1b[31mline %d\x1b[0m", i))
	}
	d := tb.describe("exited with 1")
	if !strings.HasPrefix(d, "exited with 1: ") || !strings.Contains(d, "line 99") || strings.Contains(d, "line 10\n") || strings.Contains(d, "\x1b") {
		t.Fatal(d)
	}
	if (tailBuf{}).describe("x") != "x" {
		t.Fatal("empty tail")
	}
}

// --- supervision (tests/preview/devserver.rs) ---

// script: a stand-in dev server, `sh -c body` in the project dir with $PORT set. Backoff is
// shrunk so crash loops finish quickly.
func script(body string) Options {
	o := CustomOptions(func(spec LaunchSpec) *exec.Cmd {
		cmd := exec.Command("sh", "-c", body)
		cmd.Env = append(os.Environ(), "PORT="+strconv.Itoa(spec.Port))
		return cmd
	})
	o.BackoffBase = 10 * time.Millisecond
	return o
}

func configured() Options {
	o := NewOptions(Configured)
	o.BackoffBase = 50 * time.Millisecond
	return o
}

const (
	scriptReady = `
echo $$ >> spawns.log
echo "${PUBLIC_BASE:-no-base} $ORSO_PREVIEW_PORT $PORT" > env.txt
echo "  ➜  Local:   http://127.0.0.1:$PORT/"
exec sleep 300
`
	scriptCrash = `
echo x >> spawns.log
echo "boom-output"
exit 1
`
	scriptFlaky = `
echo x >> spawns.log
if [ -f ok ]; then
  echo "  Local  http://127.0.0.1:$PORT/"
  exec sleep 300
fi
echo "not yet"
exit 1
`
	scriptTree = `
echo $$ > pid
sleep 300 &
echo $! > childpid
echo "  Local  http://127.0.0.1:$PORT/"
wait
`
	scriptShortLived = `
echo x >> spawns.log
echo "  Local  http://127.0.0.1:$PORT/"
sleep 0.4
exit 1
`
	scriptWrongPort = `
echo x >> spawns.log
echo "  Local  http://127.0.0.1:$((PORT + 1))/"
exec sleep 300
`
)

type devEnv struct {
	t       *testing.T
	root    string
	reg     *fakeRegistry
	events  *fakeEvents
	origins *Origins
	d       *DevServers
	mux     *http.ServeMux
}

func newDevEnv(t *testing.T, opts Options) *devEnv {
	e := &devEnv{t: t, root: t.TempDir(), reg: newRegistry(), events: &fakeEvents{}}
	e.start(opts)
	return e
}

// start is a (new) daemon over the env's registry.
func (e *devEnv) start(opts Options) {
	cfg := Config{NoAuth: true, StateDir: filepath.Join(e.root, ".orso")}
	e.origins = NewOrigins(cfg, e.reg)
	e.d = NewDevServers(e.reg, e.events, settings, opts, e.origins)
	e.t.Cleanup(e.d.Shutdown)
	e.mux = http.NewServeMux()
	Register(e.mux, &Service{Config: cfg, Projects: e.reg, Origins: e.origins, DevServers: e.d})
}

func (e *devEnv) file(id, name string) string { return filepath.Join(e.root, id, name) }

// create: a project with a settings file, started through the restart route.
func (e *devEnv) create(id string) map[string]any {
	e.reg.add(e.t, e.root, id)
	must(0, e.d.Start(id)) // project create starts supervision; with no settings file it needs setup
	writeFile(e.t, e.file(id, "orso.json"), "{}\n")
	s, v := call(e.mux, "POST", "/api/projects/"+id+"/devserver/restart", nil)
	if s != 200 {
		e.t.Fatal(s, v)
	}
	return v
}

type watcher struct {
	t    *testing.T
	ch   chan map[string]any
	seen []map[string]any
}

func (e *devEnv) watch() *watcher { return &watcher{t: e.t, ch: e.events.subscribe()} }

// status waits for a devserver.status of state for id, skipping earlier events.
func (w *watcher) status(id, state string) map[string]any {
	w.t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case ev := <-w.ch:
			if ev["type"] == "devserver.status" && ev["projectId"] == id {
				w.seen = append(w.seen, ev)
				if ev["state"] == state {
					return ev
				}
			}
		case <-deadline:
			w.t.Fatalf("no %s status for %s; saw %v", state, id, w.seen)
		}
	}
}

func lines(path string) []string {
	b, _ := os.ReadFile(path)
	return strings.Fields(string(b))
}

func alive(pid int) bool { return syscall.Kill(pid, 0) == nil }

func readPid(t *testing.T, path string) int {
	n, err := strconv.Atoi(strings.TrimSpace(strings.Split(string(must(os.ReadFile(path))), "\n")[0]))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCreateSupervisesDevServerWithAPreviewOriginAndReportsReady(t *testing.T) {
	e := newDevEnv(t, script(scriptReady))
	w := e.watch()
	info := e.create("site")
	if info["id"] != "site" || info["devserver"] != "starting" {
		t.Fatal(info)
	}
	port := int(info["port"].(float64))
	if ready := w.status("site", "ready"); ready["port"] != port {
		t.Fatal(ready)
	}
	if e.reg.state("site") != Ready {
		t.Fatal(e.reg.state("site"))
	}
	previewPort := e.origins.Port("site")
	if got := lines(e.file("site", "env.txt")); !reflect.DeepEqual(got, []string{"no-base", strconv.Itoa(previewPort), strconv.Itoa(port)}) {
		t.Fatal(got)
	}
	s, v := call(e.mux, "GET", "/api/projects/site/preview", nil)
	if s != 200 || v["port"] != float64(previewPort) || v["token"] != nil {
		t.Fatal(s, v)
	}
	must(0, e.d.Start("site"))
	if e.origins.Port("site") != previewPort {
		t.Fatal("restart moved the origin")
	}
	e.d.Shutdown()
	if e.origins.Port("site") != 0 {
		t.Fatal("origin still open")
	}
}

func TestStoppingADevServerForGoodFreesItsPreviewPort(t *testing.T) {
	e := newDevEnv(t, script(scriptReady))
	w := e.watch()
	e.create("site")
	w.status("site", "ready")
	addr := fmt.Sprintf("127.0.0.1:%d", e.origins.Port("site"))
	must(net.Dial("tcp", addr)).Close()
	e.d.Stop("site")
	if e.origins.Port("site") != 0 {
		t.Fatal("still open")
	}
	must(net.Listen("tcp", addr)).Close()
}

func TestCrashesRestartAtMostThreeTimesThenParkAsCrashedUntilManualRestart(t *testing.T) {
	e := newDevEnv(t, script(scriptFlaky))
	w := e.watch()
	e.create("site")
	crashed := w.status("site", "crashed")
	msg := crashed["message"].(string)
	if !strings.Contains(msg, "exited with") || !strings.Contains(msg, "not yet") {
		t.Fatal(msg)
	}
	if _, ok := crashed["port"].(int); !ok {
		t.Fatal(crashed)
	}
	spawns := e.file("site", "spawns.log")
	if n := len(lines(spawns)); n != 1+MaxRestarts {
		t.Fatal(n)
	}
	time.Sleep(300 * time.Millisecond)
	if n := len(lines(spawns)); n != 1+MaxRestarts || e.reg.state("site") != Crashed {
		t.Fatal(n, e.reg.state("site"))
	}
	writeFile(t, e.file("site", "ok"), "")
	s, v := call(e.mux, "POST", "/api/projects/site/devserver/restart", nil)
	if s != 200 || v["id"] != "site" || v["devserver"] != "starting" {
		t.Fatal(s, v)
	}
	w.status("site", "ready")
}

func TestRestartBudgetResetsAfterAStableRun(t *testing.T) {
	o := script(scriptShortLived)
	o.StableAfter = 100 * time.Millisecond
	e := newDevEnv(t, o)
	w := e.watch()
	e.create("site")
	w.status("site", "ready")
	w.status("site", "starting")
	w.status("site", "ready")
	spawns := e.file("site", "spawns.log")
	eventually(t, "more restarts than the crash budget allows", func() bool { return len(lines(spawns)) > 2*(1+MaxRestarts) })
	if e.reg.state("site") == Crashed {
		t.Fatal("crashed")
	}
}

func TestStartupCrashesOnlyPublishTheTerminalStateWithTheOutputTail(t *testing.T) {
	e := newDevEnv(t, script(scriptCrash))
	w := e.watch()
	if info := e.create("site"); info["devserver"] != "starting" {
		t.Fatal(info)
	}
	crashed := w.status("site", "crashed")
	var after []map[string]any
	for _, ev := range w.seen {
		if len(after) > 0 || ev["state"] != NeedsSetup {
			after = append(after, ev)
		}
	}
	if len(after) != 2 || after[0]["state"] != Starting || after[1]["state"] != Crashed {
		t.Fatal(after)
	}
	if !strings.Contains(crashed["message"].(string), "boom-output") {
		t.Fatal(crashed)
	}
}

// ctl's preview-status reads CrashMessage; the route itself is the ctl port's.
func TestCtlPreviewStatusCarriesTheCrashOutputUntilARestart(t *testing.T) {
	e := newDevEnv(t, script(scriptFlaky))
	w := e.watch()
	e.create("site")
	w.status("site", "crashed")
	if m, ok := e.d.CrashMessage("site"); !ok || !strings.Contains(m, "not yet") || e.reg.state("site") != Crashed {
		t.Fatal(m)
	}
	writeFile(t, e.file("site", "ok"), "")
	must(0, e.d.Start("site"))
	w.status("site", "ready")
	if m, ok := e.d.CrashMessage("site"); ok {
		t.Fatal(m)
	}
}

func TestUnrecordableReportedPortIsNeverAnnouncedReady(t *testing.T) {
	e := newDevEnv(t, script(scriptWrongPort))
	info := e.reg.add(t, e.root, "site")
	writeFile(t, e.file("site", "orso.json"), "{}\n")
	w := e.watch()
	e.reg.failWrites = true
	must(0, e.d.Start("site"))
	crashed := w.status("site", "crashed")
	if !strings.Contains(crashed["message"].(string), "could not be recorded") {
		t.Fatal(crashed)
	}
	for _, ev := range w.seen {
		if ev["state"] == Ready {
			t.Fatal(w.seen)
		}
	}
	if p, _ := e.reg.Get("site"); p.Port != info.Port {
		t.Fatal("port moved")
	}
	if n := len(lines(e.file("site", "spawns.log"))); n != 1+MaxRestarts {
		t.Fatal(n)
	}
}

func TestStartFailureMarksProjectCrashedAndRestartRecovers(t *testing.T) {
	e := newDevEnv(t, script(scriptReady))
	info := e.reg.add(t, e.root, "site")
	writeFile(t, e.file("site", "orso.json"), "{}\n")
	w := e.watch()
	squatter := must(net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", info.Port)))
	defer squatter.Close()
	e.reg.failWrites = true
	if err := e.d.Start("site"); status(err) != 500 || !strings.Contains(err.Error(), "projects.json") {
		t.Fatal(err)
	}
	if c := w.status("site", "crashed"); !strings.Contains(c["message"].(string), "cannot start") {
		t.Fatal(c)
	}
	e.reg.failWrites = false
	s, v := call(e.mux, "POST", "/api/projects/site/devserver/restart", nil)
	if s != 200 || v["devserver"] != "starting" || v["port"] == float64(info.Port) {
		t.Fatal(s, v)
	}
	w.status("site", "ready")
}

func TestManualRestartReplacesTheRunningProcess(t *testing.T) {
	e := newDevEnv(t, script(scriptReady))
	w := e.watch()
	e.create("site")
	w.status("site", "ready")
	first := readPid(t, e.file("site", "spawns.log"))
	if s, v := call(e.mux, "POST", "/api/projects/site/devserver/restart", nil); s != 200 || v["devserver"] != "starting" {
		t.Fatal(s, v)
	}
	w.status("site", "ready")
	if n := len(lines(e.file("site", "spawns.log"))); n != 2 || alive(first) {
		t.Fatal(n, "old process must be gone")
	}
}

func TestRestartUnknownProjectIs404(t *testing.T) {
	e := newDevEnv(t, script(scriptReady))
	s, v := call(e.mux, "POST", "/api/projects/ghost/devserver/restart", nil)
	if s != 404 || v["error"].(map[string]any)["code"] != "ENOENT" {
		t.Fatal(s, v)
	}
}

// Deleting a project stops its supervision for good (projects' delete calls Stop).
func TestDeleteStopsTheWholeProcessTree(t *testing.T) {
	e := newDevEnv(t, script(scriptTree))
	w := e.watch()
	e.create("site")
	w.status("site", "ready")
	pid, child := readPid(t, e.file("site", "pid")), readPid(t, e.file("site", "childpid"))
	if !alive(pid) || !alive(child) {
		t.Fatal("not running")
	}
	e.d.Stop("site")
	eventually(t, "dev server process gone", func() bool { return !alive(pid) })
	eventually(t, "dev server child gone", func() bool { return !alive(child) })
}

func TestDaemonShutdownStopsDevServers(t *testing.T) {
	e := newDevEnv(t, script(scriptTree))
	w := e.watch()
	e.create("site")
	w.status("site", "ready")
	pid, child := readPid(t, e.file("site", "pid")), readPid(t, e.file("site", "childpid"))
	e.d.Shutdown()
	eventually(t, "dev server process gone", func() bool { return !alive(pid) })
	eventually(t, "dev server child gone", func() bool { return !alive(child) })
}

func TestDaemonRestartResumesProjectsAndReallocatesABusyPort(t *testing.T) {
	e := newDevEnv(t, script(scriptReady))
	a, b := e.reg.add(t, e.root, "alpha"), e.reg.add(t, e.root, "beta")
	for _, id := range []string{"alpha", "beta"} {
		writeFile(t, e.file(id, "orso.json"), "{}\n")
	}
	squatter := must(net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", a.Port)))
	defer squatter.Close()
	e.start(script(scriptReady)) // the daemon comes back
	ch := e.events.subscribe()
	e.d.ResumeAll()
	ready := map[string]int{}
	deadline := time.After(timeout)
	for len(ready) < 2 {
		select {
		case ev := <-ch:
			if ev["type"] == "devserver.status" && ev["state"] == Ready {
				ready[ev["projectId"].(string)] = ev["port"].(int)
			}
		case <-deadline:
			t.Fatal(ready)
		}
	}
	if ready["alpha"] == a.Port || ready["beta"] != b.Port {
		t.Fatal(ready, a.Port, b.Port)
	}
	want := []string{"no-base", strconv.Itoa(e.origins.Port("alpha")), strconv.Itoa(ready["alpha"])}
	if got := lines(e.file("alpha", "env.txt")); !reflect.DeepEqual(got, want) {
		t.Fatal(got, want)
	}
	if p, _ := e.reg.Get("alpha"); p.Port != ready["alpha"] {
		t.Fatal("not persisted")
	}
}

func TestConfiguredDevCommandReachesReady(t *testing.T) {
	e := newDevEnv(t, configured())
	info := e.reg.add(t, e.root, "site")
	dir := e.file("site", "")
	os.MkdirAll(filepath.Join(dir, "site"), 0o755)
	writeFile(t, filepath.Join(dir, "site/astro.config.mjs"), "export default {};\n")
	writeFile(t, filepath.Join(dir, "orso.json"), `{"root":"site","install":"true","dev":"pwd > ../cwd.txt; echo Local http://127.0.0.1:{port}/; sleep 30"}`)
	w := e.watch()
	must(0, e.d.Start("site"))
	if ready := w.status("site", "ready"); ready["port"] != info.Port {
		t.Fatal(ready)
	}
	if cwd := strings.TrimSpace(string(must(os.ReadFile(filepath.Join(dir, "cwd.txt"))))); !strings.HasSuffix(cwd, "/site") {
		t.Fatal(cwd)
	}
}

func TestInvalidSettingsCrashWithoutRetry(t *testing.T) {
	e := newDevEnv(t, configured())
	e.reg.add(t, e.root, "site")
	writeFile(t, e.file("site", "orso.json"), `{"dev":"pnpm dev"}`)
	w := e.watch()
	must(0, e.d.Start("site"))
	if c := w.status("site", "crashed"); !strings.Contains(c["message"].(string), "orso.json: dev must contain {port}") {
		t.Fatal(c)
	}
	time.Sleep(300 * time.Millisecond)
	if e.reg.state("site") != Crashed {
		t.Fatal(e.reg.state("site"))
	}
	for len(w.ch) > 0 {
		if ev := <-w.ch; ev["type"] == "devserver.status" && ev["projectId"] == "site" {
			t.Fatal("restarted:", ev)
		}
	}
}

func TestInvalidSettingsAtResume(t *testing.T) {
	e := newDevEnv(t, configured())
	e.reg.add(t, e.root, "site")
	writeFile(t, e.file("site", "orso.json"), `{"dev":"pnpm dev"}`)
	w := e.watch()
	e.d.ResumeAll()
	if c := w.status("site", "crashed"); !strings.Contains(c["message"].(string), "orso.json: dev must contain {port}") || e.reg.state("site") != Crashed {
		t.Fatal(c)
	}
}

func TestFixingInvalidSettingsRestarts(t *testing.T) {
	e := newDevEnv(t, configured())
	e.reg.add(t, e.root, "site")
	writeFile(t, e.file("site", "package.json"), `{"name":"site"}`)
	writeFile(t, e.file("site", "orso.json"), `{"dev":"pnpm dev"}`)
	w := e.watch()
	must(0, e.d.Start("site"))
	w.status("site", "crashed")
	writeFile(t, e.file("site", "orso.json"), `{"install":"true","dev":"echo Local http://127.0.0.1:{port}/; sleep 30"}`)
	w.status("site", "starting")
	w.status("site", "ready")
}

func TestCrashedServerReinstallsOnceItsPackagesChange(t *testing.T) {
	e := newDevEnv(t, configured())
	e.reg.add(t, e.root, "site")
	writeFile(t, e.file("site", "package.json"), `{"name":"site"}`)
	writeFile(t, e.file("site", "orso.json"), `{"install":"echo x >> installs.log","dev":"echo x >> spawns.log; [ -f ok ] && echo Local http://127.0.0.1:{port}/ && exec sleep 30; exit 1"}`)
	w := e.watch()
	must(0, e.d.Start("site"))
	w.status("site", "crashed")
	installs, spawns := e.file("site", "installs.log"), e.file("site", "spawns.log")
	if len(lines(installs)) != 1 || len(lines(spawns)) != 1+MaxRestarts {
		t.Fatal(lines(installs), lines(spawns))
	}
	time.Sleep(3500 * time.Millisecond) // unchanged packages: still parked after a deps poll
	if e.reg.state("site") != Crashed || len(lines(spawns)) != 1+MaxRestarts {
		t.Fatal("restarted without a package change")
	}
	writeFile(t, e.file("site", "ok"), "")
	writeFile(t, e.file("site", "package.json"), `{"name":"site","version":"2"}`)
	w.status("site", "ready")
	if len(lines(installs)) != 2 {
		t.Fatal(lines(installs))
	}
}

func TestSettingsChangeRestarts(t *testing.T) {
	e := newDevEnv(t, configured())
	e.reg.add(t, e.root, "site")
	writeFile(t, e.file("site", "package.json"), `{"name":"site"}`)
	writeFile(t, e.file("site", "orso.json"), `{"install":"true","dev":"echo Local http://127.0.0.1:{port}/; sleep 30"}`)
	w := e.watch()
	must(0, e.d.Start("site"))
	w.status("site", "ready")
	writeFile(t, e.file("site", "orso.json"), `{"install":"true","dev":"echo Local http://127.0.0.1:{port}/; sleep 31"}`)
	w.status("site", "starting")
	w.status("site", "ready")
}

func TestDisabledSupervisionLeavesProjectsStartingAndRestartIsANoop(t *testing.T) {
	e := newDevEnv(t, NewOptions(Disabled))
	info := e.reg.add(t, e.root, "site")
	writeFile(t, e.file("site", "orso.json"), "{}\n")
	if e.d.Enabled() {
		t.Fatal("enabled")
	}
	s, v := call(e.mux, "POST", "/api/projects/site/devserver/restart", nil)
	if s != 200 || v["devserver"] != "starting" || v["port"] != float64(info.Port) {
		t.Fatal(s, v)
	}
}

// tests/preview/devserver_token.rs. AppState.content_endpoint (http://127.0.0.1:{port}/__orso
// plus this token) is daemon wiring; the token half is here.
func TestEachStartInjectsAFreshTokenAndResolvesTheEndpoint(t *testing.T) {
	e := newDevEnv(t, CustomOptions(func(spec LaunchSpec) *exec.Cmd {
		return exec.Command("sh", "-c", fmt.Sprintf("printf %%s \"$ORSO_CONTENT_TOKEN\" > token.txt\necho \"  Local http://127.0.0.1:%d/\"\nexec sleep 300", spec.Port))
	}))
	e.reg.add(t, e.root, "site")
	writeFile(t, e.file("site", "orso.yml"), "{}\n")
	if _, ok := e.d.ContentToken("site"); ok {
		t.Fatal("token before start")
	}
	start := func() string {
		w := e.watch()
		os.Remove(e.file("site", "token.txt"))
		must(0, e.d.Start("site"))
		w.status("site", "ready")
		tok := string(must(os.ReadFile(e.file("site", "token.txt"))))
		if len(tok) != 64 || strings.Trim(tok, "0123456789abcdef") != "" {
			t.Fatalf("%q", tok)
		}
		if got, _ := e.d.ContentToken("site"); got != tok {
			t.Fatal(got, tok)
		}
		return tok
	}
	first := start()
	e.d.Stop("site")
	if _, ok := e.d.ContentToken("site"); ok {
		t.Fatal("token after stop")
	}
	if start() == first {
		t.Fatal("each start generates a new token")
	}
	e.d.Shutdown()
	if _, ok := e.d.ContentToken("site"); ok {
		t.Fatal("token after shutdown")
	}
}

// --- tests/projects/project_init.rs (the supervisor half) ---

func TestMissingSettingsSkipsDevServerUntilInit(t *testing.T) {
	e := newDevEnv(t, script(scriptReady))
	e.reg.add(t, e.root, "bare")
	must(0, e.d.Start("bare"))
	if e.reg.state("bare") != NeedsSetup {
		t.Fatal(e.reg.state("bare"))
	}
	w := e.watch()
	writeFile(t, e.file("bare", "orso.json"), "{}\n") // what init writes
	must(0, e.d.Start("bare"))
	w.status("bare", "ready")
}

func TestResumeAllSkipsProjectsWithoutSettings(t *testing.T) {
	e := newDevEnv(t, script(scriptReady))
	e.reg.add(t, e.root, "bare")
	ch := e.events.subscribe()
	e.d.ResumeAll()
	if e.reg.state("bare") != NeedsSetup {
		t.Fatal(e.reg.state("bare"))
	}
	deadline := time.After(400 * time.Millisecond)
	for {
		select {
		case ev := <-ch:
			if ev["type"] == "devserver.status" && ev["state"] == "ready" {
				t.Fatal("ready without a settings file", ev)
			}
		case <-deadline:
			return
		}
	}
}

// switching_a_change_restarts_the_dev_server, supervisor half: the changes port calls
// DevServers.Start after `git switch`; that respawns the dev server and ends the old one.
func TestSwitchingAChangeRestartsTheDevServer(t *testing.T) {
	e := newDevEnv(t, script(scriptReady))
	w := e.watch()
	e.create("site")
	w.status("site", "ready")
	first := readPid(t, e.file("site", "spawns.log"))
	before := len(lines(e.file("site", "spawns.log")))
	cmd := exec.Command("git", "switch", "-q", "-c", "content/alpha")
	cmd.Dir = filepath.Join(e.root, "site")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	must(0, e.d.Start("site"))
	w.status("site", "ready")
	if len(lines(e.file("site", "spawns.log"))) <= before || alive(first) {
		t.Fatal("switch must respawn the preview process")
	}
}
