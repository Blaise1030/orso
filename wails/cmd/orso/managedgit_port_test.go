package main

// Ports of the whole-daemon managed-git tests (tests/common/managed_git.rs and the end-to-end
// test in tests/settings/managed_git.rs): the real `orso serve` binary with the test seam
// (ORSO_RUNTIME_LOCK, ORSO_RUNTIME_TARGET) downloads a fake git archive served here. The fake
// git logs `pwd -P`, GIT_EXEC_PATH and its arguments, then runs the system git. A trap `git`
// first on the daemon's PATH logs any git started from PATH instead.

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

const (
	managedgitToken   = "abc123"
	managedgitVersion = "2.56.1"
)

// managedgitSystemGit is the system git as an absolute path, so no fake finds itself on PATH.
func managedgitSystemGit(t *testing.T) string {
	t.Helper()
	p, err := exec.LookPath("git")
	if err != nil {
		t.Fatal("a system git on PATH:", err)
	}
	p, err = filepath.Abs(p)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// managedgitRun runs the system git in dir (test setup, never through the daemon).
func managedgitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(managedgitSystemGit(t), append([]string{"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

// managedgitLogging is a git that logs `pwd -P`, GIT_EXEC_PATH and its arguments to log, drops
// the variables the launcher sets (they point into the fake tree), then runs the system git.
func managedgitLogging(t *testing.T, log string) string {
	return fmt.Sprintf("#!/bin/sh\n"+
		"if [ \"$1\" = \"--version\" ]; then echo \"git version %s\"; exit 0; fi\n"+
		"printf '%%s\\t%%s\\t%%s\\n' \"$(pwd -P)\" \"${GIT_EXEC_PATH:-}\" \"$*\" >> '%s'\n"+
		"unset GIT_EXEC_PATH GIT_TEMPLATE_DIR GIT_CONFIG_SYSTEM\n"+
		"exec '%s' \"$@\"\n", managedgitVersion, log, managedgitSystemGit(t))
}

// managedgitArchive is a dugite-native-shaped archive whose bin/git is script.
func managedgitArchive(t *testing.T, script string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range []struct {
		name, data string
		mode       int64
	}{{"./bin/git", script, 0o755}, {"./etc/gitconfig", "", 0o644}} {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: f.mode, Size: int64(len(f.data)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(f.data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// managedgitLock pins only git, at url, for both macOS targets.
func managedgitLock(archive []byte, url string) string {
	sum := sha256.Sum256(archive)
	artifact := map[string]any{"asset": "fake-git.tar.gz", "url": url, "assetSha256": hex.EncodeToString(sum[:]),
		"downloadBytes": len(archive), "installedBytes": len(archive) * 4, "executable": "bin/git",
		"stripComponents": 0, "format": "tar.gz"}
	lock, _ := json.Marshal(map[string]any{"schemaVersion": 1, "runtimes": map[string]any{"git": map[string]any{
		"version": managedgitVersion, "artifacts": map[string]any{"darwin-arm64": artifact, "darwin-x64": artifact}}}})
	return string(lock)
}

// managedgitSeedSite is a git repo for project `site` under root/projects, registered the way the
// registry stores it, cloned from a bare remote.git beside it (so a sync has an origin to fetch).
func managedgitSeedSite(t *testing.T, root string) string {
	t.Helper()
	src := filepath.Join(root, "src")
	must(t, os.MkdirAll(src, 0o755))
	managedgitRun(t, src, "init", "-q", "-b", "main")
	managedgitRun(t, src, "config", "user.name", "Grace")
	managedgitRun(t, src, "config", "user.email", "grace@example.com")
	must(t, os.WriteFile(filepath.Join(src, "index.html"), []byte("<h1>Hello</h1>\n"), 0o644))
	must(t, os.WriteFile(filepath.Join(src, "package.json"),
		[]byte(`{"scripts":{"build":"mkdir -p dist && cp index.html dist/index.html"}}`), 0o644))
	managedgitRun(t, src, "add", "-A")
	managedgitRun(t, src, "commit", "-q", "-m", "first page")
	managedgitRun(t, root, "clone", "-q", "--bare", "src", "remote.git")
	projects := filepath.Join(root, "projects")
	must(t, os.MkdirAll(filepath.Join(projects, ".orso"), 0o755))
	managedgitRun(t, projects, "clone", "-q", "../remote.git", "site")
	site := filepath.Join(projects, "site")
	managedgitRun(t, site, "config", "user.name", "Ada")
	managedgitRun(t, site, "config", "user.email", "ada@example.com")
	must(t, os.WriteFile(filepath.Join(projects, ".orso", "projects.json"), []byte(`[{"id":"site","name":"Site","port":0}]`), 0o644))
	return site
}

// managedgitPushToRemoteMain commits index.html = text on the remote's main, as another person would.
func managedgitPushToRemoteMain(t *testing.T, root, text string) {
	t.Helper()
	other := filepath.Join(root, "other")
	if _, err := os.Stat(other); err != nil {
		managedgitRun(t, root, "clone", "-q", "remote.git", "other")
		managedgitRun(t, other, "config", "user.name", "Grace")
		managedgitRun(t, other, "config", "user.email", "grace@example.com")
	}
	must(t, os.WriteFile(filepath.Join(other, "index.html"), []byte(text), 0o644))
	managedgitRun(t, other, "commit", "-q", "-am", "their page")
	managedgitRun(t, other, "push", "-q", "origin", "main")
}

// managedgitChangeWithPage leaves a change branch content/clash checked out in site, whose
// index.html is text.
func managedgitChangeWithPage(t *testing.T, site, text string) {
	t.Helper()
	managedgitRun(t, site, "checkout", "-q", "-b", "content/clash")
	must(t, os.WriteFile(filepath.Join(site, "index.html"), []byte(text), 0o644))
	managedgitRun(t, site, "commit", "-q", "-am", "my page")
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

type managedgitDaemon struct {
	t       *testing.T
	cmd     *exec.Cmd
	origin  string
	gitLog  string // the fake managed git's log
	trapLog string // the trap git (first on PATH)'s log
	hits    *atomic.Int32
	open    chan struct{} // closed: the archive server answers
	ws      *websocket.Conn
	exited  chan error
}

// managedgitStart starts `orso serve` on root/projects with git missing and the archive server
// holding every response until open is called. script(log) is the managed git's bin/git.
func managedgitStart(t *testing.T, root string, script func(log string) string) *managedgitDaemon {
	t.Helper()
	d := &managedgitDaemon{t: t, gitLog: filepath.Join(root, "managed-git.log"),
		trapLog: filepath.Join(root, "trap-git.log"), hits: &atomic.Int32{}, open: make(chan struct{}), exited: make(chan error, 1)}
	archive := managedgitArchive(t, script(d.gitLog))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d.hits.Add(1)
		select {
		case <-d.open:
		case <-r.Context().Done():
			return
		}
		w.Write(archive)
	}))
	t.Cleanup(srv.Close)
	lock := filepath.Join(root, "agent-runtime.lock.json")
	must(t, os.WriteFile(lock, []byte(managedgitLock(archive, srv.URL+"/fake-git.tar.gz")), 0o644))
	trap := filepath.Join(root, "trap")
	must(t, os.MkdirAll(trap, 0o755))
	must(t, os.WriteFile(filepath.Join(trap, "git"), []byte(managedgitLogging(t, d.trapLog)), 0o755))
	runtimeDir := filepath.Join(root, "runtimes")
	must(t, os.MkdirAll(runtimeDir, 0o755))

	d.cmd = orso("serve", "--port", "0", "--token", managedgitToken, "--projects-dir", filepath.Join(root, "projects"),
		"--agents-config", filepath.Join(root, "agents.json"))
	var env []string
	for _, kv := range d.cmd.Env {
		if !strings.HasPrefix(kv, "PATH=") && !strings.HasPrefix(kv, "ORSO_RUNTIME_BASE=") && !strings.HasPrefix(kv, "HOME=") {
			env = append(env, kv)
		}
	}
	d.cmd.Env = append(env, "ORSO_RUNTIME_DIR="+runtimeDir, "ORSO_RUNTIME_LOCK="+lock, "ORSO_RUNTIME_TARGET=darwin-arm64",
		"PATH="+trap+string(os.PathListSeparator)+os.Getenv("PATH"), "HOME="+root)
	stdout, err := d.cmd.StdoutPipe()
	must(t, err)
	d.cmd.Stderr = os.Stderr
	must(t, d.cmd.Start())
	go func() { d.exited <- d.cmd.Wait() }()
	t.Cleanup(func() { _ = d.cmd.Process.Kill(); <-d.exited })
	lines := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			if rest, ok := strings.CutPrefix(sc.Text(), "orso ready: http://"); ok {
				lines <- rest
			}
		}
		_, _ = io.Copy(io.Discard, stdout)
	}()
	select {
	case rest := <-lines:
		host, _, _ := strings.Cut(rest, "/")
		d.origin = "127.0.0.1:" + host[strings.LastIndex(host, ":")+1:]
	case <-time.After(2 * time.Minute):
		t.Fatal("orso was never ready")
	}
	cfg, err := websocket.NewConfig("ws://"+d.origin+"/ws/events", "http://"+d.origin)
	must(t, err)
	cfg.Header.Set("Authorization", "Bearer "+managedgitToken)
	d.ws, err = websocket.DialConfig(cfg)
	must(t, err)
	t.Cleanup(func() { d.ws.Close() })
	return d
}

// openGateAndWaitForGitReady lets the archive download finish and waits for git.ready (and,
// with alsoRuntime, the setup.runtime event saying git is ready).
func (d *managedgitDaemon) openGateAndWaitForGitReady(alsoRuntime bool) {
	d.t.Helper()
	close(d.open)
	must(d.t, d.ws.SetReadDeadline(time.Now().Add(time.Minute)))
	runtimeReady, gitReady := !alsoRuntime, false
	for !(runtimeReady && gitReady) {
		var text string
		if err := websocket.Message.Receive(d.ws, &text); err != nil {
			d.t.Fatal("waiting for git.ready:", err)
		}
		var e struct{ Type, Runtime, Phase string }
		_ = json.Unmarshal([]byte(text), &e)
		if e.Type == "setup.runtime" && e.Runtime == "git" && e.Phase == "ready" {
			runtimeReady = true
		}
		gitReady = gitReady || e.Type == "git.ready"
	}
}

// call is method uri with body, as the app sends it.
func (d *managedgitDaemon) call(method, uri string, body any) (int, map[string]any) {
	d.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, "http://"+d.origin+uri, r)
	must(d.t, err)
	req.Header.Set("Authorization", "Bearer "+managedgitToken)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	must(d.t, err)
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

// managedCallsIn is the argument lists (each with a space on both ends) the managed git ran
// with repo as its working folder, with the GIT_EXEC_PATH each saw.
func (d *managedgitDaemon) managedCallsIn(repo string) (calls []string, execPaths []string) {
	real, _ := filepath.EvalSymlinks(repo)
	text, _ := os.ReadFile(d.gitLog)
	for _, line := range strings.Split(string(text), "\n") {
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) == 3 && parts[0] == real {
			calls = append(calls, " "+parts[2]+" ")
			execPaths = append(execPaths, parts[1])
		}
	}
	return calls, execPaths
}

// trapCalls is every git the trap saw, in any folder.
func (d *managedgitDaemon) trapCalls() string {
	text, _ := os.ReadFile(d.trapLog)
	return string(text)
}

func managedgitRan(calls []string, name string) bool {
	for _, args := range calls {
		for _, a := range strings.Fields(args) {
			if a == name {
				return true
			}
		}
	}
	return false
}

func managedgitTempRoot(t *testing.T) string {
	root, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	return root
}

// Port of tests/settings/managed_git.rs::daemon_downloads_git_then_runs_it_through_the_launcher.
func TestTheDaemonDownloadsGitThenRunsItThroughTheLauncher(t *testing.T) {
	root := managedgitTempRoot(t)
	projects := filepath.Join(root, "projects")
	repo := filepath.Join(projects, "site")
	must(t, os.MkdirAll(filepath.Join(projects, ".orso"), 0o755))
	must(t, os.MkdirAll(repo, 0o755))
	managedgitRun(t, repo, "init", "-q", "-b", "main")
	managedgitRun(t, repo, "config", "user.name", "Test")
	managedgitRun(t, repo, "config", "user.email", "test@example.com")
	must(t, os.WriteFile(filepath.Join(repo, "index.md"), []byte("hello\n"), 0o644))
	managedgitRun(t, repo, "add", "-A")
	managedgitRun(t, repo, "commit", "-q", "-m", "first page")
	must(t, os.WriteFile(filepath.Join(projects, ".orso", "projects.json"), []byte(`[{"id":"site","name":"Site","port":0}]`), 0o644))

	// 1. Start the daemon with git missing.
	d := managedgitStart(t, root, func(log string) string { return managedgitLogging(t, log) })

	// The download started on its own: the archive server has been asked for it.
	for deadline := time.Now().Add(30 * time.Second); d.hits.Load() == 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the daemon never asked for the git archive")
		}
	}

	// 2. An action that needs git answers git_not_ready, and runs no git.
	status, body := d.call("GET", "/api/checkpoints?project=site", nil)
	calls, _ := d.managedCallsIn(repo)
	errBody, _ := body["error"].(map[string]any)
	if status != 503 || errBody["code"] != "git_not_ready" {
		t.Fatalf("while git downloads: %d %v", status, body)
	}
	if managedgitRan(calls, "log") || managedgitRan(calls, "rev-parse") || d.trapCalls() != "" {
		t.Fatalf("git ran while git downloads: managed %v, PATH %q", calls, d.trapCalls())
	}

	// 3. Wait for the setup.runtime event saying git is ready, and for git.ready.
	d.openGateAndWaitForGitReady(true)

	// 4. The same action succeeds, and the fake git's log shows the launcher ran it.
	status, body = d.call("GET", "/api/checkpoints?project=site", nil)
	list, _ := body["checkpoints"].([]any)
	if status != 200 || len(list) == 0 || list[0].(map[string]any)["summary"] != "first page" {
		t.Fatalf("once git is ready: %d %v", status, body)
	}
	execPath := filepath.Join(root, "runtimes", "git", managedgitVersion, "libexec/git-core")
	calls, execPaths := d.managedCallsIn(repo)
	launched := false
	for i, args := range calls {
		launched = launched || (execPaths[i] == execPath && strings.Contains(args, " log "))
	}
	if !launched {
		t.Fatalf("no launcher-run `git log` (GIT_EXEC_PATH %s) in %v %v", execPath, calls, execPaths)
	}
	if trap := d.trapCalls(); trap != "" {
		t.Fatalf("git ran from PATH: %s", trap)
	}
}

// Port of tests/changes/managed_git.rs::a_sync_and_a_conflict_preview_run_only_managed_git.
func TestASyncAndAConflictPreviewRunOnlyManagedGit(t *testing.T) {
	root := managedgitTempRoot(t)
	site := managedgitSeedSite(t, root)
	managedgitChangeWithPage(t, site, "<h1>Mine</h1>\n")
	managedgitPushToRemoteMain(t, root, "<h1>Theirs</h1>\n")
	d := managedgitStart(t, root, func(log string) string { return managedgitLogging(t, log) })
	d.openGateAndWaitForGitReady(false)

	// A sync: fetch main and merge it into every change; this change conflicts.
	status, update := d.call("POST", "/api/changes/update", map[string]any{"project": "site"})
	sessions, _ := update["conflictSessions"].(map[string]any)
	session, _ := sessions["content/clash"].(string)
	if status != 200 || session == "" {
		t.Fatalf("no conflict session: %d %v", status, update)
	}
	// The conflict preview: the three versions of the conflicting page.
	status, detail := d.call("GET", "/api/changes/conflicts/"+session+"?project=site", nil)
	files, _ := detail["files"].([]any)
	if status != 200 || len(files) == 0 || files[0].(map[string]any)["path"] != "index.html" {
		t.Fatalf("conflict detail: %d %v", status, detail)
	}

	calls, _ := d.managedCallsIn(site)
	// Startup work that waited while git downloaded ran once it was ready: the author check and
	// the listing that finds stale conflict preview worktrees to remove.
	for _, command := range []string{"config --local user.name", "worktree list"} {
		found := false
		for _, args := range calls {
			found = found || strings.Contains(args, " "+command+" ")
		}
		if !found {
			t.Errorf("git %s did not run once git was ready: %v", command, calls)
		}
	}
	for _, command := range []string{"fetch", "merge-tree", "update-ref", "cat-file"} {
		if !managedgitRan(calls, command) {
			t.Errorf("git %s did not run through the managed git: %v", command, calls)
		}
	}
	if trap := d.trapCalls(); trap != "" {
		t.Fatalf("git ran from PATH: %s", trap)
	}
}

// Port of tests/preview/managed_git.rs::a_preview_snapshot_build_runs_only_managed_git.
func TestAPreviewSnapshotBuildRunsOnlyManagedGit(t *testing.T) {
	root := managedgitTempRoot(t)
	site := managedgitSeedSite(t, root)
	managedgitChangeWithPage(t, site, "<h1>Mine</h1>\n")
	managedgitPushToRemoteMain(t, root, "<h1>Theirs</h1>\n")
	d := managedgitStart(t, root, func(log string) string { return managedgitLogging(t, log) })
	d.openGateAndWaitForGitReady(false)
	status, update := d.call("POST", "/api/changes/update", map[string]any{"project": "site"})
	sessions, _ := update["conflictSessions"].(map[string]any)
	session, _ := sessions["content/clash"].(string)
	if status != 200 || session == "" {
		t.Fatalf("no conflict session: %d %v", status, update)
	}

	// Builds "yours" and "latest" each in a throwaway worktree.
	var previews map[string]any
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(100 * time.Millisecond) {
		status, previews = d.call("GET", "/api/changes/conflicts/"+session+"/previews?project=site", nil)
		yours, _ := previews["yours"].(map[string]any)
		latest, _ := previews["latest"].(map[string]any)
		if status == 200 && yours["status"] == "ready" && latest["status"] == "ready" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("previews: %d %v", status, previews)
		}
	}

	calls, _ := d.managedCallsIn(site)
	worktree := func(sub string) (n int) {
		for _, args := range calls {
			if strings.Contains(args, " worktree "+sub+" ") {
				n++
			}
		}
		return n
	}
	// The combine's worktree, then one add and one remove per built side, each remove found by a
	// list (as is the stale worktrees' cleanup at start).
	if worktree("add") != 3 || worktree("remove") != 2 || worktree("list") < 3 {
		t.Fatalf("the snapshot builds' worktrees did not use the managed git (add %d, remove %d, list %d): %v",
			worktree("add"), worktree("remove"), worktree("list"), calls)
	}
	if trap := d.trapCalls(); trap != "" {
		t.Fatalf("git ran from PATH: %s", trap)
	}
}

// Port of tests/projects/managed_git.rs::on_sigterm_the_daemon_waits_for_the_identity_scan_git_it_started.
func TestOnSigtermTheDaemonWaitsForTheIdentityScanGitItStarted(t *testing.T) {
	root := managedgitTempRoot(t)
	site := managedgitSeedSite(t, root)
	// No author in the project: the identity scan at start sets one, once git is ready.
	managedgitRun(t, site, "config", "--unset", "user.name")
	managedgitRun(t, site, "config", "--unset", "user.email")
	// A managed git that takes 2 s (longer than a normal stop, well inside the 5 s shutdown
	// grace, gitWorkGrace) to set an author email (the identity scan's write: `… config --local
	// user.email <email>`, after orso's -c options), logging started and finished around it.
	slow := func(log string) string {
		return fmt.Sprintf("#!/bin/sh\n"+
			"if [ \"$1\" = \"--version\" ]; then echo \"git version %s\"; exit 0; fi\n"+
			"unset GIT_EXEC_PATH GIT_TEMPLATE_DIR GIT_CONFIG_SYSTEM\n"+
			"case \"$*\" in\n"+
			"*\" config --local user.email \"?*)\n"+
			"  printf 'started\\n' >> '%[2]s'\n"+
			"  sleep 2\n"+
			"  '%[3]s' \"$@\"; status=$?\n"+
			"  printf 'finished\\n' >> '%[2]s'\n"+
			"  exit $status;;\n"+
			"esac\n"+
			"exec '%[3]s' \"$@\"\n", managedgitVersion, log, managedgitSystemGit(t))
	}
	d := managedgitStart(t, root, slow)
	d.openGateAndWaitForGitReady(false)
	lines := func() string { text, _ := os.ReadFile(d.gitLog); return string(text) }
	for deadline := time.Now().Add(30 * time.Second); !strings.Contains(lines(), "started"); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the identity scan never set an author email (did orso's git arguments change? see the case in slow): %q", lines())
		}
	}

	must(t, d.cmd.Process.Signal(syscall.SIGTERM))
	var exit error
	select {
	case exit = <-d.exited:
		d.exited <- exit // for the cleanup
	case <-time.After(30 * time.Second):
		t.Fatal("orso did not exit within 30s of SIGTERM")
	}

	// Read at once: a git still running after the daemon exited would log finished later.
	if got := lines(); got != "started\nfinished\n" {
		t.Fatalf("the daemon exited while the git it started was still running: %q", got)
	}
	if exit != nil {
		t.Fatalf("orso exited with %v on SIGTERM", exit)
	}
}
