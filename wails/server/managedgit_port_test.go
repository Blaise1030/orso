package server

// Ports of tests/settings/managed_git.rs and the managed-git halves of tests/git_shim.rs, run
// against the real composition: a fake git (and Node) archive served here is downloaded by the
// daemon's runtime manager, and the site tools are real child processes that write down the
// PATH they were given.

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/assistant"
	"github.com/Blaise1030/orso/wails/checkpoints"
	"github.com/Blaise1030/orso/wails/content"
	"github.com/Blaise1030/orso/wails/platform"
	"github.com/Blaise1030/orso/wails/platform/gittest"
	"github.com/Blaise1030/orso/wails/projects"
	"github.com/Blaise1030/orso/wails/review"
)

const (
	managedgitGitVersion  = "2.56.1"
	managedgitNodeVersion = "26.13.0"
	managedgitNodeRoot    = "node-v26.13.0-darwin-arm64"
)

type managedgitEntry struct {
	name, data string
	mode       int64
}

func managedgitTarGz(t *testing.T, entries ...managedgitEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		if err := tw.WriteHeader(&tar.Header{Name: e.name, Mode: e.mode, Size: int64(len(e.data)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(e.data)); err != nil {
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

func managedgitSystemGit(t *testing.T) string {
	t.Helper()
	p, err := exec.LookPath("git")
	if err != nil {
		t.Fatal("a system git on PATH:", err)
	}
	if p, err = filepath.Abs(p); err != nil {
		t.Fatal(err)
	}
	return p
}

// managedgitGitArchive is a dugite-native-shaped archive whose bin/git logs its working folder
// and arguments to log, then runs the system git without the launcher's variables.
func managedgitGitArchive(t *testing.T, log string) []byte {
	script := fmt.Sprintf("#!/bin/sh\n"+
		"if [ \"$1\" = \"--version\" ]; then echo \"git version %s\"; exit 0; fi\n"+
		"printf '%%s\\t%%s\\n' \"$(pwd -P)\" \"$*\" >> '%s'\n"+
		"unset GIT_EXEC_PATH GIT_TEMPLATE_DIR GIT_CONFIG_SYSTEM\n"+
		"exec '%s' \"$@\"\n", managedgitGitVersion, log, managedgitSystemGit(t))
	return managedgitTarGz(t, managedgitEntry{"./bin/git", script, 0o755}, managedgitEntry{"./etc/gitconfig", "", 0o644})
}

// managedgitNodeArchive is a Node-shaped archive (one node-v… folder, as nodejs.org ships it)
// whose bin/node only answers --version.
func managedgitNodeArchive(t *testing.T) []byte {
	return managedgitTarGz(t, managedgitEntry{managedgitNodeRoot + "/bin/node", "#!/bin/sh\necho v" + managedgitNodeVersion + "\n", 0o755})
}

// managedgitServe serves archive at any path; with gate, every answer waits until gate closes.
func managedgitServe(t *testing.T, archive []byte, gate chan struct{}) string {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if gate != nil {
			select {
			case <-gate:
			case <-r.Context().Done():
				return
			}
		}
		w.Write(archive)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func managedgitSHA(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

// managedgitLock is a runtime lock pinning git (when gitArchive is set) and Node (when
// nodeArchive is set) for both macOS targets.
func managedgitLock(t *testing.T, gitArchive []byte, gitURL string, nodeArchive []byte, nodeURL string) string {
	runtimes := map[string]any{}
	if gitArchive != nil {
		a := map[string]any{"asset": "fake-git.tar.gz", "url": gitURL, "assetSha256": managedgitSHA(gitArchive),
			"downloadBytes": len(gitArchive), "installedBytes": len(gitArchive) * 4, "executable": "bin/git",
			"stripComponents": 0, "format": "tar.gz"}
		runtimes["git"] = map[string]any{"version": managedgitGitVersion, "artifacts": map[string]any{"darwin-arm64": a, "darwin-x64": a}}
	}
	if nodeArchive != nil {
		a := map[string]any{"asset": "fake-node.tar.gz", "url": nodeURL, "assetSha256": managedgitSHA(nodeArchive),
			"downloadBytes": len(nodeArchive), "installedBytes": len(nodeArchive) * 4, "executable": "bin/node",
			"root": managedgitNodeRoot, "stripComponents": 1, "format": "tar.gz"}
		runtimes["node"] = map[string]any{"version": managedgitNodeVersion, "artifacts": map[string]any{"darwin-arm64": a, "darwin-x64": a}}
	}
	b, err := json.Marshal(map[string]any{"schemaVersion": 1, "runtimes": runtimes})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func managedgitGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command(managedgitSystemGit(t), append([]string{"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null",
		"-c", "user.name=Test", "-c", "user.email=test@example.com"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
}

func managedgitWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// managedgitSeedProject is a committed repo registered as project `site` under projectsDir,
// the way the registry stores it, with files written before the commit.
func managedgitSeedProject(t *testing.T, projectsDir string, files map[string]string) string {
	t.Helper()
	repo := filepath.Join(projectsDir, "site")
	managedgitWrite(t, filepath.Join(repo, "index.md"), "hello\n")
	for name, text := range files {
		managedgitWrite(t, filepath.Join(repo, name), text)
	}
	managedgitGit(t, repo, "init", "-q", "-b", "main")
	managedgitGit(t, repo, "config", "user.name", "Test")
	managedgitGit(t, repo, "config", "user.email", "test@example.com")
	managedgitGit(t, repo, "add", "-A")
	managedgitGit(t, repo, "commit", "-q", "-m", "first page")
	managedgitWrite(t, filepath.Join(projectsDir, ".orso", "projects.json"), `[{"id":"site","name":"Site","port":0}]`)
	return repo
}

// managedgitDevCommand is a dev command that writes the PATH it was given to seen.
func managedgitDevCommand(seen string) string {
	b, _ := json.Marshal(map[string]string{"dev": "printf %s \"$PATH\" > '" + seen + "'; : {port}; exec sleep 30"})
	return string(b)
}

// managedgitDevServerPath starts project site's dev server, returns the PATH it got and stops it.
func managedgitDevServerPath(t *testing.T, d *Daemon, seen string) string {
	t.Helper()
	os.Remove(seen)
	if err := d.devservers.Start("site"); err != nil {
		t.Fatal(err)
	}
	defer d.devservers.Stop("site")
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if b, err := os.ReadFile(seen); err == nil && len(b) > 0 {
			return string(b)
		}
		if time.Now().After(deadline) {
			t.Fatal("the dev server never started")
		}
	}
}

// managedgitDevServerPathWith is the dev server's PATH once it holds dir, or the last one seen
// after 10 seconds: the refresh may land just after a download returns.
func managedgitDevServerPathWith(t *testing.T, d *Daemon, seen, dir string) string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		path := managedgitDevServerPath(t, d, seen)
		if managedgitPosition(path, dir) >= 0 || time.Now().After(deadline) {
			return path
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// managedgitPosition is dir's index in the PATH-style path, -1 when absent.
func managedgitPosition(path, dir string) int {
	for i, d := range filepath.SplitList(path) {
		if d == dir {
			return i
		}
	}
	return -1
}

func managedgitWaitForGitReady(t *testing.T, events <-chan string) map[string]any {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case text := <-events:
			var e map[string]any
			if json.Unmarshal([]byte(text), &e) == nil && e["type"] == platform.GitReady {
				return e
			}
		case <-deadline:
			t.Fatal("no git.ready event")
		}
	}
}

// managedgitCall is method target with a JSON body through the daemon's router.
func managedgitCall(t *testing.T, d *Daemon, method, target string, body any) (int, map[string]any) {
	t.Helper()
	var b []byte
	if body != nil {
		b, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, target, bytes.NewReader(b))
	req.Host = "127.0.0.1"
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	d.Handler.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

// managedgitDaemon is a daemon on a Mac (darwin-arm64) whose runtime lock is lock, running real
// site tools (NoDevServers off). seed runs before the daemon is built.
func managedgitDaemon(t *testing.T, lock string, seed func(c *Config)) *Daemon {
	t.Helper()
	path := filepath.Join(t.TempDir(), "agent-runtime.lock.json")
	managedgitWrite(t, path, lock)
	return newDaemon(t, func(c *Config) {
		c.RuntimeLock, c.RuntimeTarget, c.NoDevServers = path, assistant.DarwinArm64, false
		if seed != nil {
			seed(c)
		}
	})
}

// Port of tests/settings/managed_git.rs::while_git_downloads_every_git_helper_answers_git_not_ready.
// Rust's twelve git.rs helpers live in several Go packages; commit_paths has no exported Go
// counterpart (content commits through platform.CheckpointPaths, checked here).
func TestWhileGitDownloadsEveryGitHelperAnswersGitNotReady(t *testing.T) {
	repo := managedgitSeedProject(t, t.TempDir(), nil)
	managedgitWrite(t, filepath.Join(repo, "index.md"), "edited\n")
	gittest.Use(t, platform.NotReadyGit())

	errs := map[string]error{"set_identity": projects.SetIdentity(repo, projects.OrsoIdentity())}
	_, errs["changed_paths"] = checkpoints.ChangedPaths(repo)
	_, errs["checkpoint"] = platform.Checkpoint(repo, "x")
	errs["checkpoint_paths"] = platform.CheckpointPaths(repo, "x", []string{"index.md"})
	_, errs["log"] = checkpoints.Log(repo, "")
	_, errs["diff"] = checkpoints.Diff(repo, "abcd", "")
	_, errs["range_diff"] = review.Diff(repo, "HEAD", "")
	_, errs["branch_diff"] = platform.GetBranchDiff(repo)
	_, errs["file_log"] = content.FileLog(repo, "index.md")
	_, errs["file_at"] = content.FileAt(repo, "abcd", "index.md")
	_, errs["restore"] = checkpoints.Restore(repo, "abcd")
	gittest.Use(t, platform.SystemGit())

	for name, err := range errs {
		if !platform.IsGitNotReady(err) {
			t.Errorf("%s: %v, want git_not_ready", name, err)
		}
	}
	// Nothing ran: the edit is still uncommitted.
	if b, _ := os.ReadFile(filepath.Join(repo, "index.md")); string(b) != "edited\n" {
		t.Fatalf("index.md is %q", b)
	}
}

// Port of tests/settings/managed_git.rs::when_git_is_ready_orso_runs_the_launcher_and_site_tools_find_it_first.
func TestWhenGitIsReadyOrsoRunsTheLauncherAndSiteToolsFindItFirst(t *testing.T) {
	tmp := t.TempDir()
	archive := managedgitGitArchive(t, filepath.Join(tmp, "fake-git.log"))
	lock := managedgitLock(t, archive, managedgitServe(t, archive, nil)+"/fake-git.tar.gz", nil, "")
	seen := filepath.Join(tmp, "devserver-path")
	var runtimeDir string
	d := managedgitDaemon(t, lock, func(c *Config) {
		runtimeDir = c.RuntimeDir
		managedgitSeedProject(t, c.ProjectsDir, map[string]string{"orso.json": managedgitDevCommand(seen)})
	})
	gittest.Use(t, platform.NotReadyGit())
	events, cancel := d.events.Subscribe()
	defer cancel()
	d.stopFollow = d.git.follow()

	if _, err := d.runtimes.Download(assistant.RuntimeGit); err != nil {
		t.Fatal(err)
	}

	if ready := managedgitWaitForGitReady(t, events); ready["version"] != "2.56.1" {
		t.Fatal(ready)
	}
	launcher := filepath.Join(runtimeDir, "git/2.56.1/orso-bin/git")
	if bin := platform.CurrentGitBin(); bin != platform.ManagedGit(launcher) {
		t.Fatalf("%+v", bin)
	}
	if path := managedgitDevServerPath(t, d, seen); managedgitPosition(path, filepath.Dir(launcher)) < 0 {
		t.Fatalf("the dev server's PATH has no managed git: %s", path)
	}
}

// managedgitStarter is a bare repo with a Node site whose install step writes the PATH it was
// given to seen.
func managedgitStarter(t *testing.T, root, settingsFile, settings string) string {
	t.Helper()
	src := filepath.Join(root, "starter-src")
	managedgitWrite(t, filepath.Join(src, "package.json"), "{}\n")
	managedgitWrite(t, filepath.Join(src, settingsFile), settings)
	managedgitGit(t, src, "init", "-q", "-b", "main")
	managedgitGit(t, src, "add", "-A")
	managedgitGit(t, src, "commit", "-q", "-m", "starter")
	managedgitGit(t, root, "clone", "-q", "--bare", "starter-src", "starter.git")
	return filepath.Join(root, "starter.git")
}

// Port of tests/settings/managed_git.rs::when_node_installs_after_git_is_ready_site_tools_find_managed_node.
// #318: on a Mac with no developer tools, git finishes downloading before Node; Node installs
// here through the runtime manager, not the setup HTTP handler.
func TestWhenNodeInstallsAfterGitIsReadySiteToolsFindManagedNode(t *testing.T) {
	tmp := t.TempDir()
	gitArchive := managedgitGitArchive(t, filepath.Join(tmp, "fake-git.log"))
	nodeArchive := managedgitNodeArchive(t)
	lock := managedgitLock(t, gitArchive, managedgitServe(t, gitArchive, nil)+"/fake-git.tar.gz",
		nodeArchive, managedgitServe(t, nodeArchive, nil)+"/fake-node.tar.gz")
	seen := filepath.Join(tmp, "devserver-path")
	installSeen := filepath.Join(tmp, "install-path")
	b, _ := json.Marshal(map[string]string{"install": "printf %s \"$PATH\" > '" + installSeen + "'"})
	starter := managedgitStarter(t, tmp, "orso.json", string(b))
	var runtimeDir string
	d := managedgitDaemon(t, lock, func(c *Config) {
		runtimeDir = c.RuntimeDir
		managedgitSeedProject(t, c.ProjectsDir, map[string]string{"orso.json": managedgitDevCommand(seen)})
	})
	gittest.Use(t, platform.NotReadyGit())
	events, cancel := d.events.Subscribe()
	defer cancel()
	d.stopFollow = d.git.follow()

	// Git first: its ready subscriber sets the site tools' PATH while Node is still missing.
	if _, err := d.runtimes.Download(assistant.RuntimeGit); err != nil {
		t.Fatal(err)
	}
	managedgitWaitForGitReady(t, events)
	launcherDir := filepath.Join(runtimeDir, "git/2.56.1/orso-bin")
	nodeBin := filepath.Join(runtimeDir, "node/26.13.0/bin")
	if before := managedgitDevServerPathWith(t, d, seen, launcherDir); managedgitPosition(before, launcherDir) < 0 ||
		managedgitPosition(before, nodeBin) >= 0 {
		t.Fatalf("after git.ready the dev server should have managed git and no Node yet: %s", before)
	}

	// Then Node, through the runtime manager rather than POST /api/setup/runtimes/node/download.
	if _, err := d.runtimes.Download(assistant.RuntimeNode); err != nil {
		t.Fatal(err)
	}

	if after := managedgitDevServerPathWith(t, d, seen, nodeBin); managedgitPosition(after, nodeBin) < 0 {
		t.Fatalf("the dev server's PATH has no managed Node after Node installed: %s", after)
	}
	// The same refresh gives npm install its PATH: create a project that installs.
	if _, err := d.registry.CreateFrom("Starter", projects.Source{Repo: "starter", URL: starter}, projects.OrsoIdentity()); err != nil {
		t.Fatal(err)
	}
	installed, err := os.ReadFile(installSeen)
	if err != nil {
		t.Fatal("the install never ran:", err)
	}
	if managedgitPosition(string(installed), nodeBin) < 0 {
		t.Fatalf("npm install's PATH has no managed Node after Node installed: %s", installed)
	}
}

// managedgitInstallOldNode is an installed managed Node version, as an earlier orso left it;
// returns its bin folder.
func managedgitInstallOldNode(t *testing.T, runtimeDir, version string) string {
	t.Helper()
	root := filepath.Join(runtimeDir, "node", version)
	script := "#!/bin/sh\necho v" + version + "\n"
	managedgitWrite(t, filepath.Join(root, "bin/node"), script)
	if err := os.Chmod(filepath.Join(root, "bin/node"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := assistant.WriteManifest(root, &assistant.InstallManifest{SchemaVersion: 1, Runtime: assistant.RuntimeNode,
		Version: version, Target: "darwin-arm64", SourceURL: "https://example.test/node", Executable: "bin/node",
		Files: map[string]assistant.InstallFile{"bin/node": {SHA256: managedgitSHA([]byte(script)), Size: uint64(len(script)), Mode: 0o755}}}); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(root, "bin")
}

// Port of tests/settings/managed_git.rs::when_node_updates_site_tools_move_to_the_new_node.
// #318: a Node update downloaded outside the setup HTTP handler moves the site tools from the
// old Node's bin to the new one without a restart.
func TestWhenNodeUpdatesSiteToolsMoveToTheNewNode(t *testing.T) {
	tmp := t.TempDir()
	nodeArchive := managedgitNodeArchive(t)
	lock := managedgitLock(t, nil, "", nodeArchive, managedgitServe(t, nodeArchive, nil)+"/fake-node.tar.gz")
	seen := filepath.Join(tmp, "devserver-path")
	var runtimeDir, oldBin string
	d := managedgitDaemon(t, lock, func(c *Config) {
		runtimeDir = c.RuntimeDir
		managedgitSeedProject(t, c.ProjectsDir, map[string]string{"orso.json": managedgitDevCommand(seen)})
		oldBin = managedgitInstallOldNode(t, c.RuntimeDir, "26.12.0")
	})
	d.stopFollow = d.git.follow()
	if before := managedgitDevServerPath(t, d, seen); managedgitPosition(before, oldBin) < 0 {
		t.Fatalf("the old Node isn't in use: %s", before)
	}

	if _, err := d.runtimes.Download(assistant.RuntimeNode); err != nil {
		t.Fatal(err)
	}

	newBin := filepath.Join(runtimeDir, "node/26.13.0/bin")
	if after := managedgitDevServerPathWith(t, d, seen, newBin); managedgitPosition(after, newBin) < 0 ||
		managedgitPosition(after, oldBin) >= 0 {
		t.Fatalf("the dev server should run the new Node only: %s", after)
	}
}

// Port of tests/settings/managed_git.rs::the_node_download_request_answers_after_site_tools_have_managed_node.
// #318: when the app downloads Node through POST /api/setup/runtimes/node/download, the site
// tools have managed Node by the time the request answers. No subscriber runs here.
func TestTheNodeDownloadRequestAnswersAfterSiteToolsHaveManagedNode(t *testing.T) {
	tmp := t.TempDir()
	nodeArchive := managedgitNodeArchive(t)
	lock := managedgitLock(t, nil, "", nodeArchive, managedgitServe(t, nodeArchive, nil)+"/fake-node.tar.gz")
	seen := filepath.Join(tmp, "devserver-path")
	var runtimeDir string
	d := managedgitDaemon(t, lock, func(c *Config) {
		runtimeDir = c.RuntimeDir
		managedgitSeedProject(t, c.ProjectsDir, map[string]string{"orso.json": managedgitDevCommand(seen)})
	})

	if status, body := managedgitCall(t, d, "POST", "/api/setup/runtimes/node/download", nil); status != 200 {
		t.Fatal(status, body)
	}

	nodeBin := filepath.Join(runtimeDir, "node/26.13.0/bin")
	if path := managedgitDevServerPath(t, d, seen); managedgitPosition(path, nodeBin) < 0 {
		t.Fatalf("the dev server's PATH has no managed Node when the download request answers: %s", path)
	}
}

// --- Contract: git in GET /api/setup/runtimes and SetupStatus.git ------------------------------

// managedgitSearchPathWithGit is a folder holding an executable git, as the system git check
// looks for.
func managedgitSearchPathWithGit(t *testing.T) *string {
	bin := filepath.Join(t.TempDir(), "bin")
	managedgitWrite(t, filepath.Join(bin, "git"), "#!/bin/sh\nexit 0\n")
	if err := os.Chmod(filepath.Join(bin, "git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return &bin
}

// managedgitContractDaemon is a daemon on a Mac with lock ("" = the built-in one) and a system
// git on its search path; before runs on the runtime folder before the daemon is built.
func managedgitContractDaemon(t *testing.T, lock string, before func(runtimeDir string)) *Daemon {
	search := managedgitSearchPathWithGit(t)
	path := ""
	if lock != "" {
		path = filepath.Join(t.TempDir(), "agent-runtime.lock.json")
		managedgitWrite(t, path, lock)
	}
	return newDaemon(t, func(c *Config) {
		c.RuntimeLock, c.RuntimeTarget, c.SearchPath = path, assistant.DarwinArm64, search
		if before != nil {
			before(c.RuntimeDir)
		}
	})
}

func managedgitGetJSON(t *testing.T, d *Daemon, uri string) map[string]any {
	t.Helper()
	status, body := managedgitCall(t, d, "GET", uri, nil)
	if status != 200 {
		t.Fatal(uri, status, body)
	}
	return body
}

// The contract lock: git pinned at a fake URL, its archive 99 bytes.
const managedgitContractLock = `{"schemaVersion":1,"runtimes":{"git":{"version":"2.56.1","artifacts":{
  "darwin-arm64":{"asset":"fake-git.tar.gz","url":"https://example.test/fake-git.tar.gz","assetSha256":"aa",
    "downloadBytes":99,"installedBytes":396,"executable":"bin/git","stripComponents":0,"format":"tar.gz"},
  "darwin-x64":{"asset":"fake-git.tar.gz","url":"https://example.test/fake-git.tar.gz","assetSha256":"aa",
    "downloadBytes":99,"installedBytes":396,"executable":"bin/git","stripComponents":0,"format":"tar.gz"}}}}}`

// Port of tests/settings/managed_git.rs::runtimes_snapshot_reports_managed_git_and_its_download_size.
func TestRuntimesSnapshotReportsManagedGitAndItsDownloadSize(t *testing.T) {
	d := managedgitContractDaemon(t, managedgitContractLock, nil)

	body := managedgitGetJSON(t, d, "/api/setup/runtimes")

	git, _ := body["git"].(map[string]any)
	if git["phase"] != "notDownloaded" || git["downloadBytes"] != float64(99) {
		t.Fatal(body["git"])
	}
	// git is not an assistant.
	providers, ok := body["providers"].([]any)
	if !ok {
		t.Fatal(body)
	}
	for _, p := range providers {
		if p.(map[string]any)["id"] == "git" {
			t.Fatal("git is listed as an assistant:", providers)
		}
	}
}

// Port of tests/settings/managed_git.rs::setup_status_git_waits_for_managed_git_even_with_a_system_git.
func TestSetupStatusGitWaitsForManagedGitEvenWithASystemGit(t *testing.T) {
	gittest.Use(t, platform.SystemGit()) // what the daemon ran before managed git was set up
	if missing := managedgitGetJSON(t, managedgitContractDaemon(t, managedgitContractLock, nil), "/api/setup/status"); missing["git"] != false {
		t.Fatal(missing)
	}

	d := managedgitContractDaemon(t, managedgitContractLock, func(dir string) { installGit(t, dir, "2.56.1") })
	if installed := managedgitGetJSON(t, d, "/api/setup/status"); installed["git"] != true {
		t.Fatal(installed)
	}
	runtimes := managedgitGetJSON(t, d, "/api/setup/runtimes")
	if git, _ := runtimes["git"].(map[string]any); git["phase"] != "ready" || git["version"] != "2.56.1" {
		t.Fatal(runtimes["git"])
	}
}

// Port of tests/settings/managed_git.rs::setup_status_git_stays_true_while_an_older_git_runs_during_an_update.
func TestSetupStatusGitStaysTrueWhileAnOlderGitRunsDuringAnUpdate(t *testing.T) {
	archive := managedgitTarGz(t, managedgitEntry{"./bin/git", "#!/bin/sh\n", 0o755})
	gate := make(chan struct{})
	lock := managedgitLock(t, archive, managedgitServe(t, archive, gate)+"/fake-git.tar.gz", nil, "")
	// The update's archive fails its checksum, so the update ends in a download error.
	lock = strings.ReplaceAll(lock, managedgitSHA(archive), strings.Repeat("00", 32))
	d := managedgitContractDaemon(t, lock, func(dir string) { installGit(t, dir, "2.50.0") })
	gittest.Use(t, platform.SystemGit())
	d.git.start()

	update := make(chan error, 1)
	go func() { _, err := d.runtimes.Download(assistant.RuntimeGit); update <- err }()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if phase, _ := d.runtimes.Phase(assistant.RuntimeGit); phase.Kind == assistant.PhaseDownloading {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the update never started")
		}
	}
	downloading := managedgitGetJSON(t, d, "/api/setup/status")["git"]
	close(gate)
	if err := <-update; err == nil {
		t.Fatal("the bad archive was accepted")
	}
	failed := managedgitGetJSON(t, d, "/api/setup/status")["git"]

	if downloading != true || failed != true {
		t.Fatal(downloading, failed)
	}
}

// Port of tests/settings/managed_git.rs::with_a_lock_that_pins_no_git_status_finds_the_system_one.
func TestWithALockThatPinsNoGitStatusFindsTheSystemOne(t *testing.T) {
	d := managedgitContractDaemon(t, `{"schemaVersion":1,"runtimes":{}}`, nil)

	if runtimes := managedgitGetJSON(t, d, "/api/setup/runtimes"); runtimes["git"] != nil {
		t.Fatal(runtimes)
	}
	if status := managedgitGetJSON(t, d, "/api/setup/status"); status["git"] != true {
		t.Fatal(status)
	}
}

// --- tests/git_shim.rs ------------------------------------------------------------------------

// Port of tests/git_shim.rs::chat_agent_env_sets_real_git_and_prepends_the_shim: a real chat
// start through the routes spawns an agent that writes down its environment.
func TestAChatAgentsEnvSetsRealGitAndPrependsTheShim(t *testing.T) {
	tmp := t.TempDir()
	// The system git the agent's shim execs: the first git on the daemon's PATH.
	sysBin := filepath.Join(tmp, "sysbin")
	managedgitWrite(t, filepath.Join(sysBin, "git"), "#!/bin/sh\nexit 0\n")
	if err := os.Chmod(filepath.Join(sysBin, "git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", sysBin+string(os.PathListSeparator)+os.Getenv("PATH"))
	gittest.Use(t, platform.SystemGit())
	envFile := filepath.Join(tmp, "agent-env")
	agent, err := filepath.Abs("../chat/testdata/fake_agent.py")
	if err != nil {
		t.Fatal(err)
	}
	assistant.SetTestACPArgv("envdump", []string{"/bin/sh", "-c", "env > '" + envFile + "'; exec python3 '" + agent + "'"})
	var projectsDir string
	d := newDaemon(t, func(c *Config) {
		projectsDir, c.HookExe = c.ProjectsDir, "/opt/orso/bin/orso"
		managedgitSeedProject(t, c.ProjectsDir, nil)
	})

	status, chat := managedgitCall(t, d, "POST", "/api/chat/site", map[string]any{"provider": "envdump"})
	if status != 201 {
		t.Fatal(status, chat)
	}
	if status, body := managedgitCall(t, d, "POST", "/api/chat/site/"+chat["id"].(string)+"/start", nil); status != 202 {
		t.Fatal(status, body)
	}

	// The start route answers before the agent runs; wait for its env dump.
	var text []byte
	for deadline := time.Now().Add(10 * time.Second); !strings.Contains("\n"+string(text), "\nPATH="); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the agent never started")
		}
		text, _ = os.ReadFile(envFile)
	}
	env := map[string]string{}
	for _, line := range strings.Split(string(text), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			env[k] = v
		}
	}
	if env["ORSO_REAL_GIT"] != filepath.Join(sysBin, "git") {
		t.Errorf("ORSO_REAL_GIT = %q", env["ORSO_REAL_GIT"])
	}
	shimDir := filepath.Join(projectsDir, ".orso", "bin")
	if !strings.HasPrefix(env["PATH"], shimDir+":") {
		t.Errorf("the shim dir should lead PATH: %s", env["PATH"])
	}
	if st, err := os.Stat(filepath.Join(shimDir, "git")); err != nil || st.Mode()&0o111 == 0 {
		t.Errorf("the shim is missing or not executable: %v", err)
	}
	if env["ORSO_PROJECT"] != "site" {
		t.Errorf("ORSO_PROJECT = %q", env["ORSO_PROJECT"])
	}
}

// Port of tests/git_shim.rs::npm_install_and_the_dev_server_find_managed_git_before_usr_bin
// (F4.2): with managed git installed before the daemon starts, npm install and the dev server
// find its launcher folder before /usr/bin. The test's own PATH has no managed git, so
// inheriting it can't pass.
func TestNpmInstallAndTheDevServerFindManagedGitBeforeUsrBin(t *testing.T) {
	tmp := t.TempDir()
	archive := managedgitGitArchive(t, filepath.Join(tmp, "fake-git.log"))
	lockJSON := managedgitLock(t, archive, managedgitServe(t, archive, nil)+"/fake-git.tar.gz", nil, "")
	seen := filepath.Join(tmp, "devserver-path")
	installSeen := filepath.Join(tmp, "install-path")
	b, _ := json.Marshal(map[string]string{"install": "printf %s \"$PATH\" > '" + installSeen + "'",
		"dev": "printf %s \"$PATH\" > '" + seen + "'; : {port}; exec sleep 30"})
	source := managedgitStarter(t, tmp, "orso.json", string(b))
	var runtimeDir string
	d := managedgitDaemon(t, lockJSON, func(c *Config) {
		runtimeDir = c.RuntimeDir
		// Install before the daemon under test starts, as when git is already on the Mac.
		installer := assistant.NewRuntimeManager(c.RuntimeDir, assistant.RuntimeLockOrDefault(c.RuntimeLock), assistant.DarwinArm64)
		if _, err := installer.Download(assistant.RuntimeGit); err != nil {
			t.Fatal(err)
		}
	})
	gittest.Use(t, platform.SystemGit())
	d.git.start()
	launcher := filepath.Join(runtimeDir, "git/2.56.1/orso-bin/git")
	if bin := platform.CurrentGitBin(); bin != platform.ManagedGit(launcher) {
		t.Fatalf("startup must pick the installed launcher: %+v", bin)
	}

	info, err := d.registry.CreateFrom("Site", projects.Source{Repo: "test/site", URL: source}, projects.OrsoIdentity())
	if err != nil {
		t.Fatal(err)
	}
	os.Remove(seen)
	if err := d.devservers.Start(info.ID); err != nil {
		t.Fatal(err)
	}
	var devPath string
	for deadline := time.Now().Add(10 * time.Second); devPath == ""; time.Sleep(20 * time.Millisecond) {
		b, _ := os.ReadFile(seen)
		devPath = string(b)
		if devPath == "" && time.Now().After(deadline) {
			t.Fatal("the dev server never started")
		}
	}
	d.devservers.Stop(info.ID)
	installPath, err := os.ReadFile(installSeen)
	if err != nil {
		t.Fatal("install never ran:", err)
	}

	for what, path := range map[string]string{"npm install": string(installPath), "dev server": devPath} {
		managed, system := managedgitPosition(path, filepath.Dir(launcher)), managedgitPosition(path, "/usr/bin")
		if managed < 0 || system < 0 || managed > system {
			t.Errorf("%s: managed git (at %d) must come before /usr/bin (at %d): %s", what, managed, system, path)
		}
	}
}
