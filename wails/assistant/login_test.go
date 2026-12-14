package assistant

// Port of the #[cfg(test)] block in src/assistant/runtime/login.rs. Each "CLI" is a shell
// script in a temp dir; no real provider CLI runs.

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func loginManager(t *testing.T, dir, name, script string) *LoginManager {
	must(0, os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755))
	r := NewResolver(filepath.Join(dir, "store"), &LockFile{SchemaVersion: 1}, DarwinArm64).
		WithLoginShellPath(dir).WithDaemonPath("/usr/bin:/bin")
	return NewLoginManager(r).WithOpener(func(string) {}).WithFlowTimeout(3 * time.Second)
}

func waitFor(t *testing.T, m *LoginManager, provider string, state SignInState) SignInReply {
	t.Helper()
	deadline := time.Now().Add(6 * time.Second)
	for {
		if r, ok := m.Current(provider); ok && r.State == state {
			return r
		}
		if time.Now().After(deadline) {
			r, _ := m.Current(provider)
			t.Fatalf("timed out waiting for %s: %+v", state, r)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestOpencodeParsesTheURLCodeAndConnectsAfterSubmission(t *testing.T) {
	script := `#!/bin/sh
if [ "$1" = "auth" ] && [ "$2" = "list" ]; then echo '[{"provider":"opencode"}]'; exit 0; fi
if [ "$1" = "auth" ] && [ "$2" = "login" ]; then
  echo "Open https://example.test/device"
  echo "Enter code: ABCD-1234"
  read code
  [ "$code" = "ABCD-1234" ] || exit 1
  exit 0
fi
exit 1
`
	m := loginManager(t, t.TempDir(), "opencode", script)
	r := m.Start("opencode")
	eq(t, r.State, SignInBrowser)
	eq(t, r.URL, "https://example.test/device")
	if !strings.Contains(r.Message, "ABCD-1234") {
		t.Fatal(r.Message)
	}
	r = m.SubmitCode("opencode", "ABCD-1234")
	if r.State != SignInBrowser && r.State != SignInConnected {
		t.Fatalf("%+v", r)
	}
	eq(t, waitFor(t, m, "opencode", SignInConnected).Message, "OpenCode is connected.")
}

func TestClaudeParsesTheURLAndUsesAuthStatus(t *testing.T) {
	script := `#!/bin/sh
if [ "$1" = "auth" ] && [ "$2" = "status" ]; then echo '{"loggedIn":true}'; exit 0; fi
if [ "$1" = "auth" ] && [ "$2" = "login" ]; then echo "If the browser didn't open, visit:"; echo "https://claude.test/login"; printf 'Paste code here if prompted > '; sleep 1; exit 0; fi
exit 1
`
	var mu sync.Mutex
	var opened []string
	m := loginManager(t, t.TempDir(), "claude", script).WithOpener(func(u string) { mu.Lock(); opened = append(opened, u); mu.Unlock() })
	r := m.Start("claude")
	eq(t, r.State, SignInBrowser)
	eq(t, r.URL, "https://claude.test/login")
	// The un-terminated paste prompt never arrives as a line; the box is offered anyway.
	eq(t, r.NeedsCode, true)
	waitFor(t, m, "claude", SignInConnected)
	// Claude opened its own tab; orso must not open the fallback URL as a second one.
	mu.Lock()
	defer mu.Unlock()
	eq(t, len(opened), 0)
}

func TestCancelledSignInForgetsTheFlow(t *testing.T) {
	script := `#!/bin/sh
if [ "$1" = "auth" ] && [ "$2" = "login" ]; then
  echo "Open https://example.test/device"
  sleep 5
fi
exit 1
`
	m := loginManager(t, t.TempDir(), "opencode", script)
	eq(t, m.Start("opencode").State, SignInBrowser)
	eq(t, m.Cancel("opencode").State, SignInCancelled)
	if _, ok := m.Current("opencode"); ok {
		t.Fatal("flow kept")
	}
}

func TestExpiredLoginReportsAPlainFailure(t *testing.T) {
	script := `#!/bin/sh
if [ "$1" = "auth" ] && [ "$2" = "list" ]; then echo '[]'; exit 0; fi
if [ "$1" = "auth" ] && [ "$2" = "login" ]; then
  echo "This sign-in link has expired."
  exit 1
fi
exit 1
`
	r := loginManager(t, t.TempDir(), "opencode", script).Start("opencode")
	eq(t, r.State, SignInFailed)
	if !strings.Contains(r.Message, "did not finish") {
		t.Fatal(r.Message)
	}
}

func TestSilentLoginNeverStaysConnectingForever(t *testing.T) {
	script := `#!/bin/sh
if [ "$1" = "auth" ] && [ "$2" = "login" ]; then
  echo "Open https://example.test/device"
  sleep 30
fi
exit 1
`
	m := loginManager(t, t.TempDir(), "opencode", script).WithFlowTimeout(1500 * time.Millisecond)
	eq(t, m.Start("opencode").State, SignInBrowser)
	if r := waitFor(t, m, "opencode", SignInFailed); !strings.Contains(r.Message, "took too long") {
		t.Fatal(r.Message)
	}
}

func TestParsesDeviceCodesAndURLs(t *testing.T) {
	eq(t, findURL("Open https://example.test/device?code=1."), "https://example.test/device?code=1")
	eq(t, findDeviceCode("Enter code: ABCD-1234"), "ABCD-1234")
	eq(t, findDeviceCode("Waiting for you"), "")
	eq(t, findURL("no link here"), "")
}

func TestClaudeStatusFixtures(t *testing.T) {
	out := func(stdout, stderr string, code int) statusOutput { return statusOutput{code == 0, stdout, stderr} }
	eq(t, parseClaudeStatus(out(`{"loggedIn":true}`, "", 0)), tri(1))
	eq(t, parseClaudeStatus(out(`{"loggedIn":false}`, "", 0)), tri(-1))
	eq(t, parseClaudeStatus(out("", "error: unknown command 'auth'", 1)), tri(0))
	eq(t, parseClaudeStatus(out("Not logged in", "", 1)), tri(-1))
	eq(t, parseOpencodeAuth(out("[]", "", 0)), tri(-1))
	// Go/DeepSeek keys alone do not count — Console is required.
	eq(t, parseOpencodeAuth(out(`[{"id":"opencode-go","connections":[{"type":"credential","method":"key"}]},{"id":"deepseek","connections":[{"type":"credential","method":"key"}]}]`, "", 0)), tri(-1))
	eq(t, parseOpencodeAuth(out(`[{"id":"opencode","connections":[{"type":"credential","method":"oauth"},{"type":"credential","status":{"status":"needs_auth"}}]}]`, "", 0)), tri(-1))
	eq(t, parseOpencodeAuth(out(`[{"id":"opencode","connections":[{"type":"credential","method":"oauth"}]},{"id":"deepseek","connections":[{"type":"credential","method":"key"}]}]`, "", 0)), tri(1))
	eq(t, parseLoginStatus(out("Logged in as a@b.test", "", 0)), tri(1))
	eq(t, parseLoginStatus(out("Not logged in", "", 1)), tri(-1))
}
