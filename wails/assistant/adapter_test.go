package assistant

// Port of the #[cfg(test)] block in src/assistant/runtime/adapter.rs. npm is a shell stub that
// writes a plausible package tree; nothing is downloaded.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	adapterVersion = "0.100.0"
	adapterPackage = "@agentclientprotocol/claude-agent-acp"
)

func adapterLock(version string) *LockFile {
	a := artifactFor("@anthropic-ai/claude-agent-sdk-darwin-arm64", "claude.tar.gz", "bin/claude")
	n := a
	n.Executable = "bin/node"
	return &LockFile{SchemaVersion: 1,
		Runtimes: map[string]RuntimeLock{
			"node":   {Version: "26.13.0", Artifacts: map[string]RuntimeArtifact{"darwin-arm64": n}},
			"claude": {Version: "2.1.318", Artifacts: map[string]RuntimeArtifact{"darwin-arm64": a}},
		},
		ACP: map[string]ACPPackage{"claude": {Package: adapterPackage, Version: version}},
	}
}

func fakeNpm(t *testing.T, store, version, failMarker, calls string) {
	script := fmt.Sprintf(`#!/bin/sh
echo run >> "%s"
if [ -f "%s" ]; then
  echo "npm ERR! simulated network failure" >&2
  exit 1
fi
prefix=""
pkg=""
while [ $# -gt 0 ]; do
  case "$1" in
    --prefix) prefix="$2"; shift 2 ;;
    *) pkg="$1"; shift ;;
  esac
done
base=${pkg%%@*}
mkdir -p "$prefix/node_modules/$base/dist"
cat > "$prefix/node_modules/$base/package.json" <<EOF
{"name":"$base","version":"%s","bin":{"claude-agent-acp":"dist/index.js"}}
EOF
printf '#!/usr/bin/env node\n' > "$prefix/node_modules/$base/dist/index.js"
`, calls, failMarker, version)
	bin := filepath.Join(store, "node", "26.13.0", "bin")
	must(0, os.MkdirAll(bin, 0o755))
	must(0, os.WriteFile(filepath.Join(bin, "npm"), []byte(script), 0o755))
}

func adapterSetup(t *testing.T, version, failMarker string) (dir, store string, lock *LockFile, calls string) {
	dir = t.TempDir()
	store = filepath.Join(dir, "runtimes")
	install(t, store, "node", "26.13.0", "bin/node")
	install(t, store, "claude", "2.1.318", "bin/claude")
	calls = filepath.Join(dir, "calls")
	fakeNpm(t, store, version, failMarker, calls)
	return dir, store, adapterLock(adapterVersion), calls
}

func TestInstallsThePinnedAdapterAndResolvesArgv(t *testing.T) {
	dir, store, lock, calls := adapterSetup(t, adapterVersion, "/nonexistent/fail")
	inst := newAdapterInstaller(store, lock)
	m := must(inst.Ensure(RuntimeClaude))
	eq(t, m.Version, adapterVersion)
	eq(t, m.Package, adapterPackage)
	if !strings.HasSuffix(m.Bin, "dist/index.js") {
		t.Fatal(m.Bin)
	}
	eq(t, inst.State(RuntimeClaude), AdapterState{Kind: AdapterReady, Version: adapterVersion})
	argv, _ := AdapterArgv(store, RuntimeClaude, lock)
	eq(t, argv, []string{filepath.Join(store, "node/26.13.0/bin/node"), filepath.Join(store, "acp/claude", m.Bin)})
	// Idempotent: a second call does not run npm again.
	must(inst.Ensure(RuntimeClaude))
	eq(t, strings.Count(string(must(os.ReadFile(calls))), "\n"), 1)
	if !isFile(filepath.Join(dir, "runtimes/acp/claude/orso-adapter.json")) {
		t.Fatal("manifest missing")
	}
}

func noStaging(t *testing.T, store string) {
	for _, e := range must(os.ReadDir(store)) {
		if strings.HasPrefix(e.Name(), ".staging-acp-") {
			t.Fatal("staging left behind")
		}
	}
}

func TestVersionMismatchFailsWithoutInstalling(t *testing.T) {
	_, store, lock, _ := adapterSetup(t, "9.9.9", "/nonexistent/fail")
	inst := newAdapterInstaller(store, lock)
	_, err := inst.Ensure(RuntimeClaude)
	eq(t, KindOf(err), ErrAdapter)
	eq(t, inst.State(RuntimeClaude).Kind, AdapterFailed)
	if exists(filepath.Join(store, "acp/claude")) {
		t.Fatal("installed a mismatched adapter")
	}
	noStaging(t, store)
}

func TestFailedUpdateKeepsThePreviousAdapter(t *testing.T) {
	fail := filepath.Join(t.TempDir(), "fail-now")
	_, store, lock, _ := adapterSetup(t, adapterVersion, fail)
	previous := must(newAdapterInstaller(store, lock).Ensure(RuntimeClaude))
	// A newer pin with a failing npm: the old install must survive.
	must(0, os.WriteFile(fail, []byte("1"), 0o644))
	next := newAdapterInstaller(store, adapterLock("0.101.0"))
	_, err := next.Ensure(RuntimeClaude)
	eq(t, KindOf(err), ErrAdapter)
	if !isFile(filepath.Join(store, "acp/claude", previous.Bin)) {
		t.Fatal("previous adapter removed")
	}
	eq(t, next.State(RuntimeClaude).Kind, AdapterFailed)
	if _, ok := AdapterArgv(store, RuntimeClaude, lock); !ok {
		t.Fatal("previous adapter unusable")
	}
}

func TestResolvesTheCodexBinEntry(t *testing.T) {
	prefix := filepath.Join(t.TempDir(), "acp/codex")
	pkg := filepath.Join(prefix, "node_modules/@agentclientprotocol/codex-acp")
	must(0, os.MkdirAll(filepath.Join(pkg, "bin"), 0o755))
	must(0, os.WriteFile(filepath.Join(pkg, "package.json"), []byte(`{"name":"@agentclientprotocol/codex-acp","version":"2.5.0","bin":{"codex-acp":"bin/codex-acp.js"}}`), 0o644))
	must(0, os.WriteFile(filepath.Join(pkg, "bin/codex-acp.js"), []byte("#!/usr/bin/env node\n"), 0o644))
	eq(t, must(packageBin(prefix, pkg, RuntimeCodex)), "node_modules/@agentclientprotocol/codex-acp/bin/codex-acp.js")
	lock := adapterLock(adapterVersion)
	lock.ACP["codex"] = ACPPackage{Package: "@agentclientprotocol/codex-acp", Version: "2.5.0"}
	eq(t, must(AdapterSpecFor(RuntimeCodex, lock)).PackageTarget(), "@agentclientprotocol/codex-acp@2.5.0")
}

func TestMissingNodeGivesAPlainReason(t *testing.T) {
	inst := newAdapterInstaller(filepath.Join(t.TempDir(), "runtimes"), adapterLock(adapterVersion))
	_, err := inst.Ensure(RuntimeClaude)
	errContains(t, err, "site builder")
	if strings.Contains(err.Error(), "npm") {
		t.Fatal(err)
	}
}

func TestCancelStopsTheInstallAndKeepsThePreviousInstall(t *testing.T) {
	_, store, lock, _ := adapterSetup(t, adapterVersion, filepath.Join(t.TempDir(), "never"))
	npm := filepath.Join(store, "node/26.13.0/bin/npm")
	script := strings.Replace(string(must(os.ReadFile(npm))), "echo run >>", "sleep 5\necho run >>", 1)
	must(0, os.WriteFile(npm, []byte(script), 0o755))
	inst := newAdapterInstaller(store, lock)
	done := make(chan error, 1)
	go func() { _, err := inst.Ensure(RuntimeClaude); done <- err }()
	time.Sleep(150 * time.Millisecond)
	inst.Cancel(RuntimeClaude)
	select {
	case err := <-done:
		eq(t, KindOf(err), ErrCanceled)
	case <-time.After(5 * time.Second):
		t.Fatal("cancel did not stop the install")
	}
	eq(t, inst.State(RuntimeClaude).Kind, AdapterFailed)
	if exists(filepath.Join(store, "acp/claude")) {
		t.Fatal("cancelled install landed")
	}
}
