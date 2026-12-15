package settings

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/Blaise1030/orso/wails/assistant"
)

// Port of tests/settings/managed_git.rs::on_linux_the_snapshot_has_no_git_and_status_finds_the_system_one.
// The daemon takes its target from this machine, so Linux (no managed-runtime target) is
// reached here: the setup routes with the built-in lock (it pins git for macOS) and Target "".
// Only Setup.Target decides whether git is managed; the resolver and runtime manager keep a Mac
// target so the lock's git artifact exists and the test shows Target "" alone turns it off.
func TestOnLinuxTheSnapshotHasNoGitAndStatusFindsTheSystemOne(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	store, lock := t.TempDir(), assistant.RuntimeLockOrDefault("")
	if _, err := lock.Runtime(assistant.RuntimeGit); err != nil {
		t.Fatal("the built-in lock should pin git:", err)
	}
	e := &setupEnv{t: t, mux: http.NewServeMux(), setup: &Setup{PrefsDir: t.TempDir(), ProjectsDir: t.TempDir(), SearchPath: &bin,
		Agents: &assistant.Agents{Resolver: assistant.NewResolver(store, lock, assistant.DarwinArm64),
			Runtimes: assistant.NewRuntimeManager(store, lock, assistant.DarwinArm64)}}}
	e.setup.Register(e.mux)

	status, runtimes := e.raw("GET", "/api/setup/runtimes", nil)
	if git, ok := runtimes.(obj)["git"]; status != 200 || !ok || git != nil {
		t.Fatal(status, runtimes)
	}
	status, setup := e.raw("GET", "/api/setup/status", nil)
	if status != 200 || setup.(obj)["git"] != true {
		t.Fatal(status, setup)
	}
}
