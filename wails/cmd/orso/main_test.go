package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/gitshim"
	"github.com/Blaise1030/orso/wails/platform"
)

// The binary tests re-run this test binary as `orso` (Rust: CARGO_BIN_EXE_orso).
func TestMain(m *testing.M) {
	if os.Getenv("ORSO_TEST_AS_CLI") == "1" {
		main()
	}
	os.Exit(m.Run())
}

func orso(args ...string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(os.Environ(), "ORSO_TEST_AS_CLI=1")
	return cmd
}

func output(t *testing.T, cmd *exec.Cmd) (code int, stdout, stderr string) {
	t.Helper()
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), o.String(), e.String()
}

// --- src/lib.rs ready_url_tests ---

func TestReadyURL(t *testing.T) {
	for _, c := range []struct {
		base, token string
		noAuth      bool
		want        string
	}{
		{"http://127.0.0.1:7800", "abc", false, "http://127.0.0.1:7800/?t=abc"},
		{"http://localhost:5173/", "ab12", false, "http://localhost:5173/?t=ab12"},
		{"http://127.0.0.1:7800", "abc", true, "http://127.0.0.1:7800/"},
	} {
		if got := ReadyURL(c.base, c.token, c.noAuth); got != c.want {
			t.Errorf("%v: %s", c, got)
		}
	}
	if AdvertiseBase("orso.localhost", 7800) != "http://orso.localhost:7800" || AdvertiseBase("myapp.localhost", 7810) != "http://myapp.localhost:7810" {
		t.Fatal("AdvertiseBase")
	}
}

// --- tests/health.rs ---

func TestCLIRejectsTokenWithReservedCharacters(t *testing.T) {
	for _, bad := range []string{"bad;token", "a b", "x&t=y", "secret"} {
		code, _, stderr := output(t, orso("serve", "--port", "0", "--token", bad))
		if code == 0 || !strings.Contains(stderr, "hex") {
			t.Errorf("accepted %q: %d %s", bad, code, stderr)
		}
	}
}

func TestServeRejectsInvalidTokenInConfig(t *testing.T) {
	called := false
	NewDaemon = func(Config) (Daemon, error) { called = true; return nil, errors.New("x") }
	defer func() { NewDaemon = nil }()
	err := serve(Config{Token: "a;b", Hostname: DefaultHostname}, io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "hex") || called {
		t.Fatal(err, called)
	}
}

// --- serve wiring (Go-only: Rust covers it through e2e) ---

type fakeDaemon struct{ served chan net.Listener }

func (f fakeDaemon) Serve(ctx context.Context, ln net.Listener) error {
	f.served <- ln
	<-ctx.Done()
	return nil
}

func TestServePrintsTheReadyLineTheE2EFixtureParses(t *testing.T) {
	var got Config
	d := fakeDaemon{make(chan net.Listener, 1)}
	NewDaemon = func(c Config) (Daemon, error) { got = c; return d, nil }
	defer func() { NewDaemon = nil }()
	r, w, _ := os.Pipe()
	done := make(chan error, 1)
	go func() { done <- serve(Config{Token: "ab12", Hostname: DefaultHostname}, w, io.Discard) }()
	ln := <-d.served
	port := ln.Addr().(*net.TCPAddr).Port
	if got.Port != port || port == 0 || ln.Addr().(*net.TCPAddr).IP.String() != "127.0.0.1" {
		t.Fatal(got.Port, ln.Addr())
	}
	w.Close()
	line, _ := io.ReadAll(r)
	want := "orso ready: http://orso.localhost:" + strconv.Itoa(port) + "/?t=ab12\n"
	if string(line) != want {
		t.Fatalf("%q", line)
	}
	ln.Close()
	syscallKill(t)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestReadyLineSaysAuthDisabledAndUsesUIURL(t *testing.T) {
	d := fakeDaemon{make(chan net.Listener, 1)}
	NewDaemon = func(Config) (Daemon, error) { return d, nil }
	defer func() { NewDaemon = nil }()
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- serve(Config{NoAuth: true, Token: "ab", UIURL: "http://localhost:5173/", Hostname: DefaultHostname}, &out, io.Discard)
	}()
	(<-d.served).Close()
	if s := out.String(); s != "orso ready: http://localhost:5173/ (auth disabled)\n" {
		t.Fatalf("%q", s)
	}
	syscallKill(t)
	<-done
}

func TestNewDaemonErrorRefusesBeforeTheReadyLine(t *testing.T) {
	NewDaemon = func(Config) (Daemon, error) { return nil, errors.New("projects dir is not writable") }
	defer func() { NewDaemon = nil }()
	var out bytes.Buffer
	if err := serve(Config{Hostname: DefaultHostname}, &out, io.Discard); err == nil || out.Len() != 0 {
		t.Fatal(err, out.String())
	}
	// The wired daemon refuses a projects dir it cannot create, before the ready line.
	tmp := t.TempDir()
	notDir := filepath.Join(tmp, "file")
	if err := os.WriteFile(notDir, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := orso("serve", "--port", "0", "--projects-dir", filepath.Join(notDir, "projects"))
	cmd.Env = append(cmd.Env, "HOME="+tmp, "ORSO_RUNTIME_DIR="+filepath.Join(tmp, "rt"))
	code, stdout, stderr := output(t, cmd)
	if code != 1 || stdout != "" || !strings.HasPrefix(stderr, "orso: ") {
		t.Fatal(code, stdout, stderr)
	}
}

// --- serve flags and env (src/main.rs) ---

func clearEnv(t *testing.T) {
	for _, k := range append([]string{"ORSO_RUNTIME_BASE", "ORSO_RUNTIME_LOCK", "ORSO_RUNTIME_TARGET"}, values(envFlags)...) {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
}

func values(m map[string]string) (out []string) {
	for _, v := range m {
		out = append(out, v)
	}
	return
}

func TestServeDefaults(t *testing.T) {
	clearEnv(t)
	t.Setenv("HOME", "/home/u")
	cfg, err := parseServe(nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 7800 || cfg.Hostname != "orso.localhost" || cfg.ProjectsDir != "/home/u/orso-projects" ||
		cfg.AgentsConfig != "/home/u/.config/orso/agents.json" || cfg.NoAuth || len(cfg.Token) != 64 ||
		cfg.Github.APIURL != "https://api.github.com" || cfg.Github.WebURL != "https://github.com" ||
		cfg.Github.GitURL != "https://github.com" || cfg.Github.GetCacheTTL != 15*time.Second ||
		cfg.Github.ClientID != "Iv23li4VaFpvRceC7Baa" || cfg.RuntimeBaseURL != nil || cfg.RuntimeDir == "" || cfg.OpenBrowser {
		t.Fatalf("%+v", cfg)
	}
	// A custom API host gets no default client ID: orso's github.com app can't sign in there.
	if cfg, _ := parseServe([]string{"--github-api-url", "https://ghe.example/api/v3"}, io.Discard); cfg.Github.ClientID != "" {
		t.Fatalf("%+v", cfg.Github)
	}
	if cfg, _ := parseServe([]string{"--no-auth"}, io.Discard); cfg.Token != "" {
		t.Fatal("--no-auth must not generate a token")
	}
}

// F1.4, F1.6 and F3 wiring: `orso serve` runs orso's own app and its slug together by default, and
// takes another slug from its flag or the environment; a custom API host or client ID gets no slug.
func TestServeReadsTheAppSlug(t *testing.T) {
	clearEnv(t)
	if cfg, _ := parseServe(nil, io.Discard); cfg.Github.ClientID != "Iv23li4VaFpvRceC7Baa" || cfg.Github.AppSlug != "orso-integration" || serverConfig(cfg).Github.AppSlug != "orso-integration" {
		t.Fatalf("%+v", cfg.Github)
	}
	if cfg, _ := parseServe([]string{"--github-api-url", "https://ghe.example/api/v3"}, io.Discard); cfg.Github.ClientID != "" || cfg.Github.AppSlug != "" {
		t.Fatalf("%+v", cfg.Github)
	}
	if cfg, _ := parseServe([]string{"--github-client-id", "cid"}, io.Discard); cfg.Github.ClientID != "cid" || cfg.Github.AppSlug != "" {
		t.Fatalf("%+v", cfg.Github)
	}
	cfg, err := parseServe([]string{"--github-app-slug", "flagslug"}, io.Discard)
	if err != nil || cfg.Github.AppSlug != "flagslug" || serverConfig(cfg).Github.AppSlug != "flagslug" {
		t.Fatalf("%v %+v", err, cfg.Github)
	}
	t.Setenv("ORSO_GITHUB_APP_SLUG", "envslug")
	if cfg, _ := parseServe(nil, io.Discard); cfg.Github.AppSlug != "envslug" {
		t.Fatalf("%+v", cfg.Github)
	}
}

func TestServeFlagsAndEnv(t *testing.T) {
	clearEnv(t)
	t.Setenv("ORSO_GITHUB_CLIENT_ID", "cid")
	t.Setenv("ORSO_GITHUB_API_URL", "http://stub")
	t.Setenv("ORSO_GITHUB_CACHE_TTL_MS", "0")
	t.Setenv("ORSO_GITHUB_GIT_URL", "file:///git")
	t.Setenv("ORSO_RUNTIME_DIR", "/rt")
	t.Setenv("ORSO_UI_URL", "") // empty is unset
	t.Setenv("ORSO_RUNTIME_BASE", "http://mirror")
	cfg, err := parseServe([]string{"--port", "0", "--projects-dir", "/p", "--token", "ABC123", "--agents-config", "/a.json",
		"--github-api-url", "http://flag", "--open", "--hostname", "x.localhost", "--origin", "https://app.example"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	gh := cfg.Github
	if cfg.Port != 0 || cfg.ProjectsDir != "/p" || cfg.Token != "ABC123" || cfg.AgentsConfig != "/a.json" ||
		gh.ClientID != "cid" || gh.APIURL != "http://flag" || gh.WebURL != "http://flag" || gh.GitURL != "file:///git" ||
		gh.GetCacheTTL != 0 || cfg.RuntimeDir != "/rt" || cfg.UIURL != "" || *cfg.RuntimeBaseURL != "http://mirror" ||
		!cfg.OpenBrowser || cfg.Hostname != "x.localhost" || cfg.Origin != "https://app.example" {
		t.Fatalf("%+v", cfg)
	}
	t.Setenv("ORSO_GITHUB_CACHE_TTL_MS", "soon")
	if _, err := parseServe(nil, io.Discard); err == nil {
		t.Fatal("bad env ttl accepted")
	}
	clearEnv(t)
	for _, bad := range [][]string{{"--port", "70000"}, {"--port", "x"}, {"--nope"}, {"extra"}} {
		if _, err := parseServe(bad, io.Discard); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestUsageErrorsExitTwo(t *testing.T) {
	for _, args := range [][]string{{}, {"nope"}, {"ctl"}, {"ctl", "nope"}, {"ctl", "screenshot", "x"}, {"init", "a", "b"}} {
		if code := run(args, io.Discard, io.Discard); code != 2 {
			t.Errorf("%v: %d", args, code)
		}
	}
	// Not parallel: sets the build-time version.
	defer func(v string) { platform.Version = v }(platform.Version)
	platform.Version = "9.9.9"
	var out bytes.Buffer
	if run([]string{"--version"}, &out, io.Discard) != 0 || out.String() != "orso 9.9.9\n" {
		t.Fatalf("%q", out.String())
	}
}

func TestInitParsesDirAndForceInAnyOrder(t *testing.T) {
	type call struct {
		dir   string
		force bool
	}
	var calls []call
	Init = func(dir string, force bool) (string, error) {
		calls = append(calls, call{dir, force})
		return "ok\n", nil
	}
	defer func() { Init = nil }()
	var out bytes.Buffer
	for _, args := range [][]string{{"init"}, {"init", "site", "--force"}, {"init", "--force", "site"}} {
		if code := run(args, &out, io.Discard); code != 0 {
			t.Fatal(args, code)
		}
	}
	if !reflect.DeepEqual(calls, []call{{".", false}, {"site", true}, {"site", true}}) || out.String() != "ok\nok\nok\n" {
		t.Fatal(calls, out.String())
	}
	Init = func(string, bool) (string, error) { return "", errors.New("not a site") }
	var errOut bytes.Buffer
	if code := run([]string{"init"}, io.Discard, &errOut); code != 1 || errOut.String() != "orso: not a site\n" {
		t.Fatal(code, errOut.String())
	}
}

// --- tests/ctl.rs (the CLI side) ---

func TestScreenshotOutsideAnAgentSessionPrintsOneSentenceAndFails(t *testing.T) {
	cmd := orso("ctl", "screenshot")
	cmd.Env = without(cmd.Env, "ORSO_URL", "ORSO_PROJECT", "ORSO_HOOK_TOKEN")
	code, stdout, stderr := output(t, cmd)
	if code == 0 || stdout != "" || strings.TrimSpace(stderr) != "orso ctl: run this inside a orso agent session" {
		t.Fatal(code, stdout, stderr)
	}
}

// The real binary against a stub daemon (Rust uses the real daemon and a fake window; the
// /api/ctl routes are another package's port).
func TestScreenshotPrintsOnePrettyJSONObjectAndExitsZero(t *testing.T) {
	png := filepath.Join(t.TempDir(), "a.png")
	os.WriteFile(png, []byte("\x89PNG"), 0o644)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		if r.URL.Path != "/api/ctl/screenshot" || body["project"] != "p1" || body["token"] != "tok" {
			w.WriteHeader(403)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"path": png, "width": 1440, "height": 900})
	}))
	defer srv.Close()
	cmd := orso("ctl", "screenshot")
	cmd.Env = append(cmd.Env, "ORSO_URL="+srv.URL, "ORSO_PROJECT=p1", "ORSO_HOOK_TOKEN=tok")
	code, stdout, stderr := output(t, cmd)
	if code != 0 || !strings.HasPrefix(stdout, "{\n  \"") {
		t.Fatal(code, stdout, stderr)
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(stdout), &v); err != nil {
		t.Fatal(err)
	}
	if len(v) != 4 || v["width"] != 1440.0 || v["height"] != 900.0 || v["note"] != "approximate: backgrounds, fonts and pseudo-elements may be missing" {
		t.Fatal(v)
	}
	if fi, err := os.Stat(v["path"].(string)); err != nil || !fi.Mode().IsRegular() {
		t.Fatal(err)
	}
}

// F2.1, F2.2 through the real binary: the chosen page and size are sent; a bad size or a page
// off the preview is refused in one line and nothing is sent.
func TestScreenshotSendsThePageAndSizeAndRefusesBadOnesBeforeAnyRequest(t *testing.T) {
	bodies := make(chan map[string]string, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		bodies <- body
		json.NewEncoder(w).Encode(map[string]any{"path": "/s/a.png", "width": 390, "height": 844})
	}))
	defer srv.Close()
	session := []string{"ORSO_URL=" + srv.URL, "ORSO_PROJECT=p1", "ORSO_HOOK_TOKEN=tok"}
	cmd := orso("ctl", "screenshot", "--path", "/about", "--device", "mobile")
	cmd.Env = append(cmd.Env, session...)
	if code, stdout, stderr := output(t, cmd); code != 0 || len(bodies) != 1 {
		t.Fatal(code, stdout, stderr)
	}
	if body := <-bodies; body["path"] != "/about" || body["device"] != "mobile" {
		t.Fatal(body)
	}
	path := "orso ctl: --path must be a path on the project's preview, like /about (no scheme or host)\n"
	for bad, want := range map[string]string{
		"--device tv":                 "orso ctl: --device must be desktop, tablet or mobile, not \"tv\"\n",
		"--path https://example.com/": path,
		"--path //example.com":        path,
	} {
		cmd := orso(append([]string{"ctl", "screenshot"}, strings.Fields(bad)...)...)
		cmd.Env = append(cmd.Env, session...)
		code, stdout, stderr := output(t, cmd)
		if code != 2 || stdout != "" || stderr != want {
			t.Fatal(bad, code, stdout, stderr)
		}
	}
	if len(bodies) != 0 {
		t.Fatal(<-bodies)
	}
}

func without(env []string, keys ...string) []string {
	var out []string
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		if !contains(keys, k) {
			out = append(out, kv)
		}
	}
	return out
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// --- tests/git_shim.rs ---

const blockedMsg = "orso: switching drafts is only allowed from the app\n"

func fakeGit(t *testing.T) string {
	p, err := filepath.Abs("testdata/fake_git.sh")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// runShim runs `orso git-shim -- <args>` with ORSO_REAL_GIT pointed at the fake git.
func runShim(t *testing.T, log string, args []string, allow bool, extra ...string) (int, string, string) {
	cmd := orso(append([]string{"git-shim", "--"}, args...)...)
	cmd.Env = append(without(cmd.Env, "ORSO_ALLOW_CHECKOUT", "FAKE_GIT_EXIT"), "ORSO_REAL_GIT="+fakeGit(t), "FAKE_GIT_LOG="+log)
	if allow {
		cmd.Env = append(cmd.Env, "ORSO_ALLOW_CHECKOUT=1")
	}
	cmd.Env = append(cmd.Env, extra...)
	return output(t, cmd)
}

func logged(log string) []string {
	b, err := os.ReadFile(log)
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

func TestCheckoutIsBlockedWithoutTheAllowEnv(t *testing.T) {
	log := filepath.Join(t.TempDir(), "git.log")
	code, stdout, stderr := runShim(t, log, []string{"checkout", "content/other"}, false)
	if code != 1 || stderr != blockedMsg || stdout != "" {
		t.Fatal(code, stdout, stderr)
	}
	if _, err := os.Stat(log); err == nil {
		t.Fatal("the real git must not run")
	}
}

func TestHeadMovingFormsAreBlocked(t *testing.T) {
	log := filepath.Join(t.TempDir(), "git.log")
	for _, args := range [][]string{
		{"checkout", "content/other"}, {"checkout", "-"}, {"checkout", "-b", "content/x"},
		{"checkout", "-B", "content/x"}, {"checkout", "--orphan", "content/x"}, {"checkout", "--detach"},
		{"checkout", "--detach", "main"}, {"switch", "content/x"}, {"switch", "-c", "content/x"},
		{"switch", "--detach"}, {"switch", "-"},
	} {
		if code, _, stderr := runShim(t, log, args, false); code != 1 || stderr != blockedMsg {
			t.Errorf("%v should be blocked: %d %q", args, code, stderr)
		}
	}
	if _, err := os.Stat(log); err == nil {
		t.Fatal("no blocked form may run the real git")
	}
}

func TestNonCheckoutCommandsPassThrough(t *testing.T) {
	log := filepath.Join(t.TempDir(), "git.log")
	// `push` is not here: the shim denies it (the app shares changes, the agent doesn't).
	for _, args := range [][]string{{"status"}, {"add", "-A"}, {"commit", "-m", "hi"}, {"fetch", "origin", "main"}, {"merge", "origin/main"}} {
		os.Remove(log)
		code, stdout, stderr := runShim(t, log, args, false)
		if code != 0 || stderr != "" || !reflect.DeepEqual(logged(log), args) || stdout != strings.Join(args, "\n")+"\n" {
			t.Errorf("%v: %d %q %q %v", args, code, stdout, stderr, logged(log))
		}
	}
}

func TestPathOnlyCheckoutDoesNotMoveHeadAndPassesThrough(t *testing.T) {
	log := filepath.Join(t.TempDir(), "git.log")
	for _, args := range [][]string{
		{"checkout", "--", "content/file.md"}, {"checkout", "main", "--", "file.md"},
		{"checkout", "origin/main", "--", "file.md"}, {"checkout", "-p", "--", "content/file.md"},
		{"checkout", "--ours", "--", "content/file.md"},
	} {
		os.Remove(log)
		if code, _, stderr := runShim(t, log, args, false); code != 0 || !reflect.DeepEqual(logged(log), args) {
			t.Errorf("%v must be allowed: %d %q %v", args, code, stderr, logged(log))
		}
	}
}

func TestCheckoutIsAllowedWithTheAllowEnv(t *testing.T) {
	log := filepath.Join(t.TempDir(), "git.log")
	if code, _, _ := runShim(t, log, []string{"checkout", "content/other"}, true); code != 0 || !reflect.DeepEqual(logged(log), []string{"checkout", "content/other"}) {
		t.Fatal(code, logged(log))
	}
}

func TestExitCodeAndStdoutPassThroughFaithfully(t *testing.T) {
	log := filepath.Join(t.TempDir(), "git.log")
	code, stdout, _ := runShim(t, log, []string{"status"}, false, "FAKE_GIT_EXIT=3")
	if code != 3 || stdout != "status\n" || !reflect.DeepEqual(logged(log), []string{"status"}) {
		t.Fatal(code, stdout, logged(log))
	}
}

func TestSwitchWithoutArgumentsIsNotHeadMoving(t *testing.T) {
	// A bare `git switch` errors without moving HEAD; it must not be blocked.
	log := filepath.Join(t.TempDir(), "git.log")
	if code, _, _ := runShim(t, log, []string{"switch"}, false); code != 0 || !reflect.DeepEqual(logged(log), []string{"switch"}) {
		t.Fatal(code, logged(log))
	}
}

// Go-only: denied commands never reach git through the binary either.
func TestDeniedCommandsNeverRunGit(t *testing.T) {
	log := filepath.Join(t.TempDir(), "git.log")
	for args, want := range map[string]string{"push": gitshim.ConnectMsg, "-c alias.x=!touch /tmp/x x": gitshim.DeniedMsg, "reset --hard": gitshim.DeniedMsg} {
		if code, _, stderr := runShim(t, log, strings.Fields(args), true); code != 1 || stderr != want+"\n" {
			t.Errorf("%v: %d %q", args, code, stderr)
		}
	}
	if _, err := os.Stat(log); err == nil {
		t.Fatal("a denied command ran git")
	}
}

// syscallKill sends SIGTERM to this process; serve's signal context turns it into shutdown.
func syscallKill(t *testing.T) {
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
}

// The managed-runtime test seam: a lock file and a target to use instead of the built-in ones.
func TestServeReadsTheRuntimeSeam(t *testing.T) {
	clearEnv(t)
	t.Setenv("ORSO_RUNTIME_LOCK", "/tmp/lock.json")
	t.Setenv("ORSO_RUNTIME_TARGET", "darwin-x64")
	cfg, err := parseServe(nil, io.Discard)
	if err != nil || cfg.RuntimeLock != "/tmp/lock.json" || cfg.RuntimeTarget != "darwin-x64" {
		t.Fatalf("%+v %v", cfg, err)
	}
	t.Setenv("ORSO_RUNTIME_LOCK", "")
	t.Setenv("ORSO_RUNTIME_TARGET", "linux-x64")
	cfg, err = parseServe(nil, io.Discard)
	if err != nil || cfg.RuntimeLock != "" || cfg.RuntimeTarget != "" {
		t.Fatalf("%+v %v", cfg, err)
	}
}
