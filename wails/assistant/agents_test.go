package assistant

// Go-only checks for agents.go: the ACP handshake against the chat tests' fake agent (as
// src/chat/acp.rs initialize_and_session_new_against_fake_agent does with AcpClient), the
// ACP argv precedence chat and setup share, and the built-in lock.

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

func fakeAgentArgv(t *testing.T) []string {
	return []string{"python3", must(filepath.Abs("testdata/fake_agent.py"))}
}

func TestHandshakeCompletesInitializeAndSessionNew(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := ACPHandshake(ctx, fakeAgentArgv(t), t.TempDir(), nil, true); err != nil {
		t.Fatal(err)
	}
}

// F1.4: the setup handshake's clientInfo carries the build's version. Not parallel: sets it.
func TestHandshakeSendsTheBuildVersionAsClientInfo(t *testing.T) {
	defer func(v string) { platform.Version = v }(platform.Version)
	platform.Version = "9.9.9"
	got := filepath.Join(t.TempDir(), "initialize.json")
	// The stub saves the initialize request, then exits; the handshake's error doesn't matter here.
	_ = ACPHandshake(context.Background(), []string{"/bin/sh", "-c", `head -n 1 > "$0"`, got}, t.TempDir(), nil, false)
	var req struct {
		Params struct{ ClientInfo struct{ Version string } }
	}
	if err := json.Unmarshal(must(os.ReadFile(got)), &req); err != nil || req.Params.ClientInfo.Version != "9.9.9" {
		t.Fatalf("clientInfo.version = %q, want 9.9.9 (%v)", req.Params.ClientInfo.Version, err)
	}
}

func TestHandshakeReportsAnAgentThatExits(t *testing.T) {
	err := ACPHandshake(context.Background(), []string{"/bin/sh", "-c", "exit 0"}, t.TempDir(), nil, false)
	if err == nil || err.Error() != "ACP agent exited" {
		t.Fatal(err)
	}
	err = ACPHandshake(context.Background(), []string{filepath.Join(t.TempDir(), "missing")}, t.TempDir(), nil, false)
	if err == nil || !strings.HasPrefix(err.Error(), "failed to spawn ACP agent") {
		t.Fatal(err)
	}
}

func TestBuiltinLockParses(t *testing.T) {
	lock := RuntimeLockOrDefault("")
	if _, err := lock.Runtime(RuntimeNode); err != nil {
		t.Fatal(err)
	}
	if lock := RuntimeLockOrDefault(filepath.Join(t.TempDir(), "missing.json")); len(lock.Runtimes) == 0 {
		t.Fatal("no fallback to the built-in lock")
	}
}

func TestAgentsACPArgvPrecedence(t *testing.T) {
	store := t.TempDir()
	lock := RuntimeLockOrDefault("")
	a := &Agents{
		Resolver: NewResolver(store, lock, DarwinArm64).WithACPEnv(nil).WithDaemonPath("").WithLoginShellPath(""),
		Runtimes: NewRuntimeManager(store, lock, DarwinArm64),
	}
	// A built-in with no managed copy and no override is not chat-ready, with a reason.
	if argv, err := a.ACPArgv("claude"); err != nil || argv != nil {
		t.Fatal(argv, err)
	}
	if r := a.UnavailableReason("claude"); r == "" {
		t.Fatal("no reason")
	}
	SetTestACPArgv("agents-test", []string{"x", "acp"})
	if argv, _ := a.ACPArgv("agents-test"); strings.Join(argv, " ") != "x acp" || !a.HasExplicitACP("agents-test") || a.UnavailableReason("agents-test") != "" {
		t.Fatal(argv)
	}
	// A user agent comes from agents.json.
	a.AgentsConfig = filepath.Join(t.TempDir(), "agents.json")
	if _, err := UpsertLocal(a.AgentsConfig, "dsh", "DSH", []string{"dsh", "acp"}); err != nil {
		t.Fatal(err)
	}
	if argv, _ := a.ACPArgv("dsh"); strings.Join(argv, " ") != "dsh acp" {
		t.Fatal(argv)
	}
	env := strings.Join(a.Env("site"), "\n")
	if !strings.Contains(env, "ORSO_PROJECT=site") || !strings.Contains(env, "ORSO_URL=http://127.0.0.1:0") {
		t.Fatal(env)
	}
}

// descriptors.rs stages_real_vendor_archives (#[ignore] in Rust): skipped unless
// ORSO_RUNTIME_ARCHIVE_DIR holds the downloaded vendor archives.
func TestStagesRealVendorArchives(t *testing.T) {
	directory := os.Getenv("ORSO_RUNTIME_ARCHIVE_DIR")
	target := CurrentTarget()
	if directory == "" || target == "" {
		t.Skip("needs downloaded vendor archives on macOS; set ORSO_RUNTIME_ARCHIVE_DIR")
	}
	lock := RuntimeLockOrDefault("")
	out := t.TempDir()
	for _, id := range AllRuntimes {
		artifact, err := lock.Artifact(id, target)
		if err != nil {
			t.Fatal(id, err)
		}
		archive := filepath.Join(directory, artifact.Asset)
		if artifact.Asset == "" || !isFile(archive) {
			continue
		}
		spec, err := SpecFor(id, target, lock)
		if err != nil {
			t.Fatal(id, err)
		}
		dest := filepath.Join(out, string(id))
		manifest, err := spec.Stage(archive, dest)
		if err != nil {
			t.Fatal(id, err)
		}
		if err := spec.Verify(dest); err != nil || len(manifest.Files) == 0 {
			t.Fatal(id, err, manifest)
		}
		stdout, err := exec.Command(spec.ExecutablePath(dest), "--version").Output()
		if err != nil {
			t.Fatal(id, err)
		}
		if v, err := spec.ParseVersion(string(stdout)); err != nil || v != spec.Version {
			t.Fatal(id, v, err, string(stdout))
		}
	}
}

func TestEmbeddedLockMatchesTheRepo(t *testing.T) {
	if b, err := os.ReadFile("../../agent-runtime.lock.json"); err != nil || string(b) != builtinLock {
		t.Fatal("wails/assistant/agent-runtime.lock.json is stale; copy the repo's again", err)
	}
}
