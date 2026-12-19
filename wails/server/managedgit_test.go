package server

// composition.rs managed-git tests, plus the setup routes' git field (tests/settings/managed_git.rs).

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/assistant"
	"github.com/Blaise1030/orso/wails/platform"
	"github.com/Blaise1030/orso/wails/platform/gittest"
)

const gitLock = `{"schemaVersion":1,"runtimes":{"git":{"version":"2.56.1",
  "artifacts":{"darwin-arm64":{"asset":"git.tar.gz","url":"https://example.test/git.tar.gz",
  "assetSha256":"aa","downloadBytes":1,"executable":"bin/git","stripComponents":0}}}}}`

// gitDaemon is a daemon whose runtime lock is lock, with target as its managed target.
func gitDaemon(t *testing.T, lock string, target assistant.RuntimeTarget, before func(runtimeDir string)) *Daemon {
	t.Helper()
	path := filepath.Join(t.TempDir(), "agent-runtime.lock.json")
	if err := os.WriteFile(path, []byte(lock), 0o644); err != nil {
		t.Fatal(err)
	}
	return newDaemon(t, func(c *Config) {
		c.RuntimeLock, c.RuntimeTarget = path, target
		if before != nil {
			before(c.RuntimeDir)
		}
	})
}

func installGit(t *testing.T, runtimeDir, version string) {
	t.Helper()
	root := filepath.Join(runtimeDir, "git", version)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := assistant.WriteManifest(root, &assistant.InstallManifest{SchemaVersion: 1, Runtime: assistant.RuntimeGit,
		Version: version, Target: "darwin-arm64", SourceURL: "https://example.test/git.tar.gz", Executable: "bin/git",
		Files: map[string]assistant.InstallFile{}}); err != nil {
		t.Fatal(err)
	}
}

// The launcher is where the download will put it, so the built-in terminal can put its folder
// first while git is still downloading (#325).
func TestOnAMacWithoutManagedGitStartupDownloadsIt(t *testing.T) {
	var runtimeDir string
	d := gitDaemon(t, gitLock, assistant.DarwinArm64, func(dir string) { runtimeDir = dir })

	kind, launcher := d.git.startup()

	if kind != startupDownload || launcher != filepath.Join(runtimeDir, "git/2.56.1/orso-bin/git") {
		t.Fatal(kind, launcher)
	}
}

func TestOnAMacWithManagedGitInstalledStartupRunsItsLauncher(t *testing.T) {
	var runtimeDir string
	d := gitDaemon(t, gitLock, assistant.DarwinArm64, func(dir string) { runtimeDir = dir; installGit(t, dir, "2.56.1") })

	kind, launcher := d.git.startup()

	if kind != startupInstalled || launcher != filepath.Join(runtimeDir, "git/2.56.1/orso-bin/git") {
		t.Fatal(kind, launcher)
	}
}

func TestAnOlderManagedGitStillRunsWhileItsUpdateWaits(t *testing.T) {
	var runtimeDir string
	d := gitDaemon(t, gitLock, assistant.DarwinArm64, func(dir string) { runtimeDir = dir; installGit(t, dir, "2.50.0") })

	kind, launcher := d.git.startup()

	if kind != startupInstalled || launcher != filepath.Join(runtimeDir, "git/2.50.0/orso-bin/git") {
		t.Fatal(kind, launcher)
	}
}

func TestWithoutAManagedTargetStartupKeepsTheSystemGitAndDownloadsNothing(t *testing.T) {
	// The lock's git URL points at a listener that records any download attempt.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	accepted := make(chan struct{}, 1)
	go func() {
		if c, err := ln.Accept(); err == nil {
			accepted <- struct{}{}
			c.Close()
		}
	}()
	lock := strings.Replace(gitLock, "https://example.test/git.tar.gz", "http://"+ln.Addr().String()+"/git.tar.gz", 1)
	d := gitDaemon(t, lock, "", nil)
	// Start from a git that works, as other daemons would.
	gittest.UseFake(t)
	d.git.target = "" // no managed target, whatever this machine is

	d.git.start()

	if bin := platform.CurrentGitBin(); bin.Kind != platform.GitSystem {
		t.Fatalf("%+v", bin)
	}
	select {
	case <-accepted:
		t.Fatal("startup tried to download git")
	case <-time.After(300 * time.Millisecond):
	}
	if phase, _ := d.git.runtimes.Phase(assistant.RuntimeGit); phase.Kind != assistant.PhaseNotDownloaded {
		t.Fatal(phase.Kind)
	}
}

func TestAnInstalledGitIsUsedAndGitReadyIsPublished(t *testing.T) {
	var runtimeDir string
	d := gitDaemon(t, gitLock, assistant.DarwinArm64, func(dir string) { runtimeDir = dir })
	gittest.Use(t, platform.NotReadyGit())
	events, cancel := d.events.Subscribe()
	defer cancel()
	refreshed := 0
	d.git.refreshPaths = func() { refreshed++ }
	installGit(t, runtimeDir, "2.56.1")

	d.git.useInstalledGit(assistant.PhaseReadyState("2.56.1", assistant.SourceManagedRuntime))

	want := filepath.Join(runtimeDir, "git/2.56.1/orso-bin/git")
	if bin := platform.CurrentGitBin(); bin != platform.ManagedGit(want) {
		t.Fatalf("%+v", bin)
	}
	if refreshed != 1 {
		t.Fatal("npm and the dev server kept the old PATH")
	}
	select {
	case text := <-events:
		var e struct{ Type, Version string }
		if json.Unmarshal([]byte(text), &e) != nil || e.Type != platform.GitReady || e.Version != "2.56.1" {
			t.Fatal(text)
		}
	default:
		t.Fatal("no git.ready")
	}
}

func TestTheSystemGitIsNeverSwitchedForAnInstall(t *testing.T) {
	d := gitDaemon(t, gitLock, assistant.DarwinArm64, nil)
	gittest.Use(t, platform.SystemGit())

	d.git.useInstalledGit(assistant.PhaseReadyState("2.56.1", assistant.SourceManagedRuntime))

	if bin := platform.CurrentGitBin(); bin.Kind != platform.GitSystem {
		t.Fatalf("%+v", bin)
	}
}

func setupRuntimes(t *testing.T, d *Daemon) map[string]json.RawMessage {
	t.Helper()
	res := do(d, "GET", "/api/setup/runtimes", map[string]string{"Authorization": "Bearer " + token})
	var body map[string]json.RawMessage
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return body
}

func TestSetupRuntimesReportsManagedGit(t *testing.T) {
	d := gitDaemon(t, gitLock, assistant.DarwinArm64, nil)

	var git struct{ Phase string }
	if err := json.Unmarshal(setupRuntimes(t, d)["git"], &git); err != nil || git.Phase != "notDownloaded" {
		t.Fatal(string(setupRuntimes(t, d)["git"]), err)
	}
}

// F4.1: a chat runs the managed git through its launcher, not the first `git` on PATH.
func TestAChatsRealGitIsTheManagedGitLauncher(t *testing.T) {
	gittest.Use(t, platform.ManagedGit("/runtimes/git/2.56.1/orso-bin/git"))
	lock := assistant.RuntimeLockOrDefault("")
	agents := &assistant.Agents{RealGit: realGit, Resolver: assistant.NewResolver(t.TempDir(), lock, assistant.DarwinArm64)}

	found := false
	for _, kv := range agents.Env("site") {
		found = found || kv == "ORSO_REAL_GIT=/runtimes/git/2.56.1/orso-bin/git"
	}
	if !found {
		t.Fatal(agents.Env("site"))
	}
}

func setupStatusGit(t *testing.T, d *Daemon) bool {
	t.Helper()
	res := do(d, "GET", "/api/setup/status", map[string]string{"Authorization": "Bearer " + token})
	var body struct{ Git bool }
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return body.Git
}

func TestSetupStatusGitWaitsForManagedGit(t *testing.T) {
	d := gitDaemon(t, gitLock, assistant.DarwinArm64, nil)
	gittest.Use(t, platform.NotReadyGit())

	if setupStatusGit(t, d) {
		t.Fatal("git can run before managed git is installed")
	}
}

// An older managed git keeps running while its update downloads or after the update fails.
func TestSetupStatusGitStaysTrueWhileAnInstalledGitUpdates(t *testing.T) {
	d := gitDaemon(t, gitLock, assistant.DarwinArm64, func(dir string) { installGit(t, dir, "2.50.0") })
	gittest.Use(t, platform.NotReadyGit())

	if !setupStatusGit(t, d) {
		t.Fatal("an installed git counts")
	}
	var git struct{ Phase string }
	if err := json.Unmarshal(setupRuntimes(t, d)["git"], &git); err != nil || git.Phase != "updateAvailable" {
		t.Fatal(git, err)
	}
}
