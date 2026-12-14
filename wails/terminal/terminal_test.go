package terminal

// Ports of the src/terminal mod.rs and pty.rs unit tests, plus a Go-only WS round trip.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

func TestOnlyTheGuidesCommandsAreAllowed(t *testing.T) {
	if !IsAllowed("opencode auth login") || !IsAllowed("claude auth login") || !IsAllowed("gh auth login --web") ||
		IsAllowed("claude auth login; rm -rf ~") || IsAllowed("rm -rf ~") || IsAllowed("") {
		t.Fatal()
	}
}

func TestScriptDeletesItselfAndRunsTheCommandInALoginShell(t *testing.T) {
	s := Script("curl -fsSL https://claude.ai/install.sh | bash")
	if !strings.HasPrefix(s, "#!/bin/sh\nrm -f -- \"$0\"\n") || !strings.Contains(s, "-lic 'if curl -fsSL https://claude.ai/install.sh | bash; then") ||
		!strings.Contains(s, "All done.") {
		t.Fatal(s)
	}
}

func TestScriptQuotesSingleQuotes(t *testing.T) {
	if got := quote("it's"); got != `'it'\''s'` {
		t.Fatal(got)
	}
}

// runScript runs the generated script with /bin/sh standing in for the login shell.
func runScript(t *testing.T, command string) (string, bool) {
	dir := t.TempDir()
	path, err := writeScript(dir, command)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", path)
	cmd.Env = append(os.Environ(), "SHELL=/bin/sh", "HOME="+dir, "TERM=dumb")
	out, _ := cmd.Output()
	_, err = os.Stat(path)
	return string(out), err == nil
}

func TestScriptRunsTheCommandAndSaysItWorked(t *testing.T) {
	out, left := runScript(t, "echo hi")
	if !strings.Contains(out, "hi") || !strings.Contains(out, done) || left {
		t.Fatal(out, left)
	}
}

func TestScriptSaysWhenTheCommandFailed(t *testing.T) {
	out, _ := runScript(t, "false")
	if !strings.Contains(out, failed) || strings.Contains(out, done) {
		t.Fatal(out)
	}
}

func TestLauncherRefusesCommandsOffTheList(t *testing.T) {
	if err := (Launcher{t.TempDir()}).Run("rm -rf ~"); err == nil || !strings.Contains(err.Error(), "can't run") {
		t.Fatal(err)
	}
}

// --- pty ---

func sh(script string) *exec.Cmd { return exec.Command("/bin/sh", "-c", script) }

func drain(s *Session) string {
	var out []byte
	for chunk := range s.Output {
		out = append(out, chunk...)
	}
	return string(out)
}

func TestOnlyAllowedCommandsStart(t *testing.T) {
	if _, err := Start("rm -rf ~", 80, 24); err == nil {
		t.Fatal()
	}
}

func TestStreamsOutputAndReportsTheExitCode(t *testing.T) {
	s, err := spawn(sh("echo hello; exit 3"), 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	out := drain(s)
	code := <-s.Exit
	if !strings.Contains(out, "hello") || code == nil || *code != 3 {
		t.Fatal(out, code)
	}
}

func TestTheCommandReadsWhatTheUserTypes(t *testing.T) {
	s, err := spawn(sh(`read line; echo "got $line"`), 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Input([]byte("yes\r")); err != nil {
		t.Fatal(err)
	}
	if out := drain(s); !strings.Contains(out, "got yes") {
		t.Fatal(out)
	}
}

func TestDroppingTheSessionKillsTheCommand(t *testing.T) {
	s, err := spawn(sh("sleep 30"), 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	select {
	case code := <-s.Exit:
		if code != nil && *code == 0 {
			t.Fatal("exited cleanly")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("not killed promptly")
	}
}

// Go-only: the route refuses before upgrading, and an allowed command's output and exit code
// arrive over the socket (SHELL=/bin/sh stands in for the login shell).
func TestWSRoute(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux, "")
	srv := httptest.NewServer(mux)
	defer srv.Close()

	res, _ := http.Get(srv.URL + "/ws/terminal?command=rm%20-rf%20~")
	if res.StatusCode != 400 {
		t.Fatal(res.StatusCode)
	}
	req, _ := http.NewRequest("GET", srv.URL+"/ws/terminal?command=codex%20login", nil)
	req.Header.Set("Origin", "https://evil.example")
	if res, _ := http.DefaultClient.Do(req); res.StatusCode != 403 {
		t.Fatal(res.StatusCode)
	}

	t.Setenv("SHELL", "/bin/sh")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir()) // "codex" is not found: the shell says so and exits 127
	ws, err := websocket.Dial(strings.Replace(srv.URL, "http", "ws", 1)+"/ws/terminal?command=codex%20login&cols=100", "", "http://localhost")
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	var out []byte
	for {
		var f frame
		if err := frames.Receive(ws, &f); err != nil {
			t.Fatal(err, string(out))
		}
		if !f.text {
			out = append(out, f.data...)
			continue
		}
		var m map[string]any
		json.Unmarshal(f.data, &m)
		if m["type"] != "exit" || m["code"] != 127.0 {
			t.Fatal(string(f.data), string(out))
		}
		return
	}
}
