package settings

// Port of tests/settings/setup.rs (runtime download/cancel/retry, events, OpenCode readiness
// while signed out, verify, sign-in, Claude's ACP adapter) and the assistant unit tests in
// src/settings/http/setup.rs. Runs on every OS: the target is pinned to darwin-arm64 rather than
// RuntimeTarget::current(), so the suite isn't macOS-only like the Rust one.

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
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/assistant"
)

const (
	ocVersion            = "2.2.5"
	nodeVersion          = "26.13.0"
	claudeVersion        = "2.1.318"
	claudeAdapterVersion = "0.100.0"
	claudeAdapterPackage = "@agentclientprotocol/claude-agent-acp"
	fakeAgentPath        = "../assistant/testdata/fake_agent.py"
)

func shaHex(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func archiveScript(version string) string {
	return fmt.Sprintf(`#!/bin/sh
if [ "$1" = "--version" ]; then echo "%[1]s"; exit 0; fi
if [ "$1" = "auth" ] && [ "$2" = "list" ]; then echo "[]"; exit 0; fi
if [ "$1" = "auth" ] && [ "$2" = "login" ]; then
  echo "Open https://example.test/device"
  echo "Enter code: ABCD-1234"
  sleep 2
  exit 0
fi
if [ "$1" = "auth" ]; then echo "[{\"provider\":\"opencode\"}]"; exit 0; fi
echo "%[1]s"
`, version)
}

func runtimeArchive(version string) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range []struct {
		name, data string
		mode       int64
	}{{"package/bin/opencode", archiveScript(version), 0o755}, {"package/package.json", `{"name":"test"}`, 0o644}} {
		tw.WriteHeader(&tar.Header{Name: e.name, Size: int64(len(e.data)), Mode: e.mode, Typeflag: tar.TypeReg})
		tw.Write([]byte(e.data))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func testLock(archive []byte) *assistant.LockFile {
	n := uint64(len(archive))
	strip := 1
	artifact := assistant.RuntimeArtifact{
		Package: "@opencode/cli-darwin-arm64", Asset: "opencode-" + ocVersion + ".tar.gz",
		URL: "https://example.test/opencode-" + ocVersion + ".tar.gz", AssetSHA256: shaHex(archive),
		DownloadBytes: &n, InstalledBytes: &n, Executable: "bin/opencode", Executables: []string{"bin/opencode"},
		Root: "package", StripComponents: &strip, Format: "tar.gz",
	}
	return &assistant.LockFile{SchemaVersion: 1, Runtimes: map[string]assistant.RuntimeLock{
		"opencode": {Version: ocVersion, Registry: "https://registry.npmjs.org",
			Artifacts: map[string]assistant.RuntimeArtifact{"darwin-arm64": artifact, "darwin-x64": artifact}},
	}, ACP: map[string]assistant.ACPPackage{}}
}

func writeLock(t *testing.T, lock *assistant.LockFile) string {
	path := filepath.Join(t.TempDir(), "agent-runtime.lock.json")
	b, _ := json.MarshalIndent(lock, "", "  ")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// withAgents wires a real assistant over store and the lock at lockPath ("" for the built-in
// one), downloads from baseURL when given, and registers every setup route on a fresh mux.
func (e *setupEnv) withAgents(store, lockPath string, baseURL ...string) *setupEnv {
	lock := assistant.RuntimeLockOrDefault(lockPath)
	runtimes := assistant.NewRuntimeManager(store, lock, assistant.DarwinArm64).WithHeadroom(0)
	if len(baseURL) > 0 {
		runtimes.WithBaseURL(baseURL[0])
	}
	resolver := assistant.NewResolver(store, lock, assistant.DarwinArm64).WithACPEnv(nil).WithDaemonPath(os.Getenv("PATH"))
	if e.setup.SearchPath == nil {
		empty := ""
		e.setup.SearchPath = &empty
	}
	e.setup.Agents = &assistant.Agents{Resolver: resolver, Runtimes: runtimes}
	e.setup.Logins = assistant.NewLoginManager(resolver).WithOpener(func(string) {}) // no browser in tests
	e.setup.RuntimeDir = store
	e.setup.Target = assistant.DarwinArm64
	e.mux = http.NewServeMux()
	e.setup.Register(e.mux)
	return e
}

func (e *setupEnv) post(uri string) (int, obj) {
	s, v := e.raw("POST", uri, []byte("{}"))
	m, _ := v.(obj)
	return s, m
}

func (e *setupEnv) get(uri string) obj {
	s, v := e.raw("GET", uri, nil)
	if s != 200 {
		e.t.Fatal(uri, s, v)
	}
	return v.(obj)
}

func providerOf(t *testing.T, body obj, id string) obj {
	for _, p := range body["providers"].([]any) {
		if p.(obj)["id"] == id {
			return p.(obj)
		}
	}
	t.Fatalf("no provider %s in %v", id, body)
	return nil
}

func installRuntime(t *testing.T, store string, id assistant.RuntimeID, version string, files [][2]string) string {
	root := filepath.Join(store, string(id), version)
	recorded := map[string]assistant.InstallFile{}
	for _, f := range files {
		path := filepath.Join(root, f[0])
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(f[1]), 0o755); err != nil {
			t.Fatal(err)
		}
		recorded[f[0]] = assistant.InstallFile{SHA256: shaHex([]byte(f[1])), Size: uint64(len(f[1])), Mode: 0o755}
	}
	m := &assistant.InstallManifest{SchemaVersion: 1, Runtime: id, Version: version, Target: "darwin-arm64",
		SourceURL: "https://example.test", Executable: files[0][0], Files: recorded}
	if err := assistant.WriteManifest(root, m); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestStatusReportsRuntimeAndOpenCodeNeedsSignInForFreeModels(t *testing.T) {
	store := filepath.Join(t.TempDir(), "runtimes")
	lock := writeLock(t, testLock(runtimeArchive(ocVersion)))
	installRuntime(t, store, assistant.RuntimeOpenCode, ocVersion, [][2]string{{"bin/opencode", fmt.Sprintf(`#!/bin/sh
if [ "$1" = "--version" ]; then echo "%[1]s"; exit 0; fi
if [ "$1" = "auth" ]; then echo "[]"; exit 0; fi
echo "%[1]s"
`, ocVersion)}})
	e := newSetup(t).withAgents(store, lock)
	body := e.get("/api/setup/status")
	if body["node"].(obj)["phase"] != "notDownloaded" {
		t.Fatal(body["node"])
	}
	oc := providerOf(t, body, "opencode")
	rt := oc["runtime"].(obj)
	if rt["phase"] != "ready" || rt["version"] != ocVersion || rt["source"] != "managed" ||
		oc["installed"] != true || oc["signedIn"] != false || oc["freeModels"] != true || oc["chatReady"] != false {
		t.Fatal(oc)
	}
	if r, _ := oc["reason"].(string); !strings.HasPrefix(r, "Sign in to") || !strings.HasSuffix(r, "to use free models.") {
		t.Fatal(oc)
	}
	claude := providerOf(t, body, "claude")
	if claude["chatReady"] != false || claude["freeModels"] != false || !strings.Contains(claude["reason"].(string), "Claude") {
		t.Fatal(claude)
	}
}

func TestRuntimesSnapshotHasNodeAndProviders(t *testing.T) {
	e := newSetup(t).withAgents(filepath.Join(t.TempDir(), "runtimes"), "")
	body := e.get("/api/setup/runtimes")
	if _, ok := body["node"].(obj)["phase"].(string); !ok || len(body["providers"].([]any)) != 4 {
		t.Fatal(body)
	}
	// The built-in lock pins managed git (macOS); nothing is installed in this runtime folder.
	if git, _ := body["git"].(obj); git == nil || git["phase"] != "notDownloaded" {
		t.Fatal(body)
	}
}

// serveArchive answers every path with body; slow streams 1 KB every 5 ms.
func serveArchive(t *testing.T, body []byte, slow bool) string {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprint(len(body)))
		if !slow {
			w.Write(body)
			return
		}
		for rest := body; len(rest) > 0; {
			time.Sleep(5 * time.Millisecond)
			n := min(1024, len(rest))
			if _, err := w.Write(rest[:n]); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			rest = rest[n:]
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestDownloadReturnsReadyStatusAndEmitsEvents(t *testing.T) {
	store := filepath.Join(t.TempDir(), "runtimes")
	archive := runtimeArchive(ocVersion)
	e := newSetup(t).withAgents(store, writeLock(t, testLock(archive)), serveArchive(t, archive, false))
	var mu sync.Mutex
	var phases []string
	stop := assistant.BridgeRuntimeEvents(e.setup.Agents.Runtimes, func(kind string, fields map[string]any) {
		if kind == "setup.runtime" && fields["runtime"] == "opencode" {
			mu.Lock()
			phases = append(phases, fields["phase"].(string))
			mu.Unlock()
		}
	})
	defer stop()
	s, body := e.post("/api/setup/runtimes/opencode/download")
	if s != 200 || body["phase"] != "ready" || body["version"] != ocVersion || body["source"] != "managed" {
		t.Fatal(s, body)
	}
	if !isFile(filepath.Join(store, "opencode", ocVersion, "bin/opencode")) {
		t.Fatal("not installed")
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		mu.Lock()
		got := append([]string{}, phases...)
		mu.Unlock()
		if len(got) > 0 && got[len(got)-1] == "ready" {
			if !strings.Contains(strings.Join(got, ","), "downloading") {
				t.Fatal(got)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(got)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestCancelAndRetryReturnRuntimeStatus(t *testing.T) {
	store := filepath.Join(t.TempDir(), "runtimes")
	archive := runtimeArchive(ocVersion)
	archive = append(archive, make([]byte, 100_000-len(archive))...) // slow enough that cancel lands mid-transfer
	e := newSetup(t).withAgents(store, writeLock(t, testLock(archive)), serveArchive(t, archive, true))
	type result struct {
		status int
		body   obj
	}
	done := make(chan result)
	go func() {
		s, b := e.post("/api/setup/runtimes/opencode/download")
		done <- result{s, b}
	}()
	time.Sleep(100 * time.Millisecond)
	if s, body := e.post("/api/setup/runtimes/opencode/cancel"); s != 200 {
		t.Fatal(s, body)
	} else if _, ok := body["phase"].(string); !ok {
		t.Fatal(body)
	}
	if d := <-done; d.status != 200 || d.body["phase"] != "notDownloaded" {
		t.Fatal(d)
	}
	if s, body := e.post("/api/setup/runtimes/opencode/retry"); s != 200 || body["phase"] != "ready" {
		t.Fatal(s, body)
	}
}

func fakeAgent(t *testing.T) []string {
	path, err := filepath.Abs(fakeAgentPath)
	if err != nil {
		t.Fatal(err)
	}
	return []string{"python3", path}
}

func TestVerifyRunsTheResolvedACPCommand(t *testing.T) {
	e := newSetup(t).withAgents(filepath.Join(t.TempDir(), "runtimes"), "")
	assistant.SetTestACPArgv("fake-verify", fakeAgent(t))
	if s, body := e.post("/api/setup/providers/fake-verify/verify"); s != 200 || body["chatReady"] != true {
		t.Fatal(s, body)
	}
}

func TestSignInReadsTheURLAndCancelsTheProcess(t *testing.T) {
	store := filepath.Join(t.TempDir(), "runtimes")
	lock := writeLock(t, testLock(runtimeArchive(ocVersion)))
	installRuntime(t, store, assistant.RuntimeOpenCode, ocVersion, [][2]string{{"bin/opencode", archiveScript(ocVersion)}})
	e := newSetup(t).withAgents(store, lock)
	s, body := e.post("/api/setup/providers/opencode/sign-in")
	if s != 200 || body["state"] != "browser" || body["url"] != "https://example.test/device" ||
		!strings.Contains(body["message"].(string), "ABCD-1234") {
		t.Fatal(s, body)
	}
	if s, body := e.post("/api/setup/providers/opencode/cancel"); s != 200 || body["state"] != "cancelled" {
		t.Fatal(s, body)
	}
}

// Claude/Codex ACP adapters.

func adapterArtifact(executable, version string) assistant.RuntimeArtifact {
	one, zero := uint64(1), 0
	return assistant.RuntimeArtifact{Asset: fmt.Sprintf("%s-%s.tar.gz", executable, version),
		URL: fmt.Sprintf("https://example.test/%s-%s.tar.gz", executable, version), AssetSHA256: "00",
		DownloadBytes: &one, InstalledBytes: &one, Executable: executable, Executables: []string{executable},
		StripComponents: &zero, Format: "tar.gz"}
}

func lockWithClaudeAdapter(archive []byte) *assistant.LockFile {
	lock := testLock(archive)
	for id, v := range map[string][2]string{"node": {"bin/node", nodeVersion}, "claude": {"bin/claude", claudeVersion}} {
		a := adapterArtifact(v[0], v[1])
		lock.Runtimes[id] = assistant.RuntimeLock{Version: v[1], Artifacts: map[string]assistant.RuntimeArtifact{"darwin-arm64": a, "darwin-x64": a}}
	}
	lock.ACP["claude"] = assistant.ACPPackage{Package: claudeAdapterPackage, Version: claudeAdapterVersion}
	return lock
}

// writeFakeNpm installs an npm that writes a plausible adapter package; fail simulates an npm
// failure.
func writeFakeNpm(t *testing.T, store, adapterBin string, fail bool) {
	failLine := ""
	if fail {
		failLine = "echo \"npm ERR! simulated network failure\" >&2\nexit 1"
	}
	script := fmt.Sprintf(`#!/bin/sh
%s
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
cat > "$prefix/node_modules/$base/dist/index.js" <<'ADAPTER'
%s
ADAPTER
chmod 755 "$prefix/node_modules/$base/dist/index.js"
`, failLine, claudeAdapterVersion, adapterBin)
	npm := filepath.Join(store, "node", nodeVersion, "bin", "npm")
	os.MkdirAll(filepath.Dir(npm), 0o755)
	if err := os.WriteFile(npm, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

func adapterStore(t *testing.T) string {
	store := filepath.Join(t.TempDir(), "runtimes")
	installRuntime(t, store, assistant.RuntimeNode, nodeVersion, [][2]string{
		{"bin/node", "#!/bin/sh\nexec \"$@\"\n"}, {"bin/npm", "#!/bin/sh\nexit 1\n"}})
	installRuntime(t, store, assistant.RuntimeClaude, claudeVersion, [][2]string{{"bin/claude", fmt.Sprintf(`#!/bin/sh
if [ "$1" = "--version" ]; then echo "%s"; exit 0; fi
if [ "$1" = "auth" ] && [ "$2" = "status" ]; then echo '{"loggedIn":true}'; exit 0; fi
exit 1
`, claudeVersion)}})
	return store
}

func (e *setupEnv) waitForClaude(pred func(obj) bool) obj {
	deadline := time.Now().Add(8 * time.Second)
	for {
		claude := providerOf(e.t, e.get("/api/setup/status"), "claude")
		if pred(claude) {
			return claude
		}
		if time.Now().After(deadline) {
			e.t.Fatalf("timed out waiting for Claude status: %v", claude)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestClaudeChatReadyAfterTheAdapterIsInstalled(t *testing.T) {
	store := adapterStore(t)
	writeFakeNpm(t, store, "#!/bin/sh\nexit 1\n", false)
	e := newSetup(t).withAgents(store, writeLock(t, lockWithClaudeAdapter(runtimeArchive(ocVersion))))
	claude := e.waitForClaude(func(c obj) bool { return c["chatReady"] == true })
	rt := claude["runtime"].(obj)
	if rt["phase"] != "ready" || rt["source"] != "managed" || claude["signedIn"] != true || claude["reason"] != nil {
		t.Fatal(claude)
	}
	var manifest obj
	if err := json.Unmarshal([]byte(read(filepath.Join(store, "acp/claude/orso-adapter.json"))), &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest["version"] != claudeAdapterVersion || !strings.HasSuffix(manifest["bin"].(string), "dist/index.js") {
		t.Fatal(manifest)
	}
}

func TestFailedAdapterInstallKeepsClaudeUnreadyWithAPlainReason(t *testing.T) {
	store := adapterStore(t)
	writeFakeNpm(t, store, "#!/bin/sh\nexit 1\n", true)
	e := newSetup(t).withAgents(store, writeLock(t, lockWithClaudeAdapter(runtimeArchive(ocVersion))))
	claude := e.waitForClaude(func(c obj) bool {
		r, _ := c["reason"].(string)
		return strings.Contains(r, "Couldn't finish setting up chat with Claude")
	})
	reason := claude["reason"].(string)
	if claude["chatReady"] != false || strings.Contains(reason, "npm") || strings.Contains(reason, "ERR!") {
		t.Fatal(claude)
	}
}

func TestVerifyInstallsTheAdapterBeforeTheHandshake(t *testing.T) {
	store := adapterStore(t)
	argv := fakeAgent(t)
	writeFakeNpm(t, store, fmt.Sprintf("#!/bin/sh\nexec %s '%s'\n", argv[0], argv[1]), false)
	e := newSetup(t).withAgents(store, writeLock(t, lockWithClaudeAdapter(runtimeArchive(ocVersion))))
	if s, body := e.post("/api/setup/providers/claude/verify"); s != 200 || body["chatReady"] != true {
		t.Fatal(s, body)
	}
	if !isFile(filepath.Join(store, "acp/claude/orso-adapter.json")) {
		t.Fatal("adapter not installed")
	}
}

// src/settings/http/setup.rs unit tests on the assistant routes.

func TestLocalAddRejectsEmptyACP(t *testing.T) {
	_, err := assistant.UpsertLocal(filepath.Join(t.TempDir(), "agents.json"), "dsh", "DSH", nil)
	if err == nil || !strings.Contains(err.Error(), "acp") {
		t.Fatal(err)
	}
}

func TestDeleteBuiltinIsRejected(t *testing.T) {
	err := assistant.RemoveUser(filepath.Join(t.TempDir(), "agents.json"), "claude")
	if err == nil || !strings.Contains(err.Error(), "built-in") {
		t.Fatal(err)
	}
}

func TestRegistryAddWithoutLicenseAckFails(t *testing.T) {
	fixture, err := os.ReadFile("../../src/assistant/runtime/testdata/acp-registry-fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	_, err = assistant.ACPRegistryFromIndexJSON(t.TempDir(), string(fixture)).Install("npx-agent", false)
	if err == nil || !strings.Contains(err.Error(), "acceptLicense") {
		t.Fatal(err)
	}
}

func TestUserAddedLocalAgentIsRecognized(t *testing.T) {
	local := assistant.Provider{ID: "dsh", Command: []string{"dsh"}, ACP: []string{"dsh", "acp"}, DisplayName: "DSH", Source: assistant.SourceLocal}
	if !userAddedAgent(local) || userAddedAgent(assistant.DefaultProviders()[0]) {
		t.Fatal()
	}
}

// Go-only: the agent routes round-trip through agents.json.
func TestLocalAgentAddAndRemoveRoutes(t *testing.T) {
	e := newSetup(t).withAgents(filepath.Join(t.TempDir(), "runtimes"), "")
	if s, v := e.raw("POST", "/api/setup/agents/local", []byte(`{"id":"dsh","displayName":"DSH","acp":["dsh","acp"]}`)); s != 502 || code(v) != "AGENT_ERR" {
		t.Fatal(s, v) // no agents.json configured
	}
	e.setup.Agents.AgentsConfig = filepath.Join(t.TempDir(), "agents.json")
	if s, v := e.raw("POST", "/api/setup/agents/local", []byte(`{"id":"dsh","displayName":"DSH"}`)); s != 400 || code(v) != "BADREQ" {
		t.Fatal(s, v)
	}
	s, v := e.raw("POST", "/api/setup/agents/local", []byte(`{"id":"dsh","displayName":"DSH","acp":["dsh","acp"]}`))
	if p, _ := v.(obj); s != 200 || p["id"] != "dsh" || p["name"] != "DSH" || p["source"] != "local" || p["installed"] != true {
		t.Fatal(s, v)
	}
	if ids := providerOf(t, e.get("/api/setup/runtimes"), "dsh"); ids["runtime"].(obj)["phase"] != "ready" {
		t.Fatal(ids)
	}
	if s, v := e.raw("DELETE", "/api/setup/agents/dsh", nil); s != 200 || !same(v, obj{"deleted": "dsh"}) {
		t.Fatal(s, v)
	}
	if s, v := e.raw("POST", "/api/setup/runtimes/nope/download", nil); s != 404 || code(v) != "ENOENT" {
		t.Fatal(s, v)
	}
}
