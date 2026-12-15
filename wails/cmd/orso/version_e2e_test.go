package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/static"
)

// F1.4: one -ldflags -X value sets the version the CLI, /api/health and the agents' clientInfo report.
func TestOneLdflagsValueSetsEveryReportedVersion(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "orso")
	build := exec.Command("go", "build", "-o", bin,
		"-ldflags", "-X github.com/Blaise1030/orso/wails/platform.Version=9.9.9", ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	// orso --version
	if out, err := exec.Command(bin, "--version").Output(); err != nil || string(out) != "orso 9.9.9\n" {
		t.Errorf("orso --version = %q, %v; want \"orso 9.9.9\\n\"", out, err)
	}

	// One project, and an agent stub that saves the initialize request it is sent.
	projects := filepath.Join(dir, "projects")
	site := filepath.Join(projects, "site")
	if err := os.MkdirAll(filepath.Join(projects, ".orso"), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "init", "-q", site).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	registry := `[{"id":"site","name":"site","port":4399}]`
	if err := os.WriteFile(filepath.Join(projects, ".orso", "projects.json"), []byte(registry), 0o644); err != nil {
		t.Fatal(err)
	}
	// A runtime lock that pins no git, so chats use the system git instead of waiting on a download.
	lock := filepath.Join(dir, "lock.json")
	if err := os.WriteFile(lock, []byte(`{"schemaVersion":1,"runtimes":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	initReq := filepath.Join(dir, "initialize.json")
	argv, _ := json.Marshal([]string{"sh", "-c", `head -n 1 > "$0"`, initReq})

	serve := exec.Command(bin, "serve", "--port", "0", "--no-auth", "--projects-dir", projects,
		"--agents-config", filepath.Join(dir, "agents.json"))
	serve.Env = append(os.Environ(), "HOME="+dir, "ORSO_RUNTIME_DIR="+filepath.Join(dir, "runtime"),
		"ORSO_RUNTIME_LOCK="+lock,
		"ORSO_ACP_ARGV="+string(argv))
	base, stderr := startReady(t, serve)

	// GET /api/health
	if v := healthVersion(t, base); v != "9.9.9" {
		t.Errorf("orso serve /api/health version = %q, want 9.9.9", v)
	}

	// Start a chat; the stub reads the initialize request.
	var chat struct{ ID string }
	call(t, "POST", base+"/api/chat/site", map[string]any{"provider": "claude"}, &chat)
	// Not call: the stub exits without answering, so the start itself fails.
	if res, err := http.Post(base+"/api/chat/site/"+chat.ID+"/start", "application/json", nil); err == nil {
		res.Body.Close()
	}
	var raw []byte
	for deadline := time.Now().Add(10 * time.Second); len(raw) == 0 && time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		raw, _ = os.ReadFile(initReq)
	}
	var req struct {
		Method string
		Params struct {
			ClientInfo struct{ Name, Version string }
		}
	}
	if err := json.Unmarshal(raw, &req); err != nil || req.Method != "initialize" {
		t.Fatalf("no initialize request from the chat: %q %v\n%s", raw, err, stderr.String())
	}
	if req.Params.ClientInfo.Version != "9.9.9" {
		t.Errorf("clientInfo.version = %q, want 9.9.9", req.Params.ClientInfo.Version)
	}

	// The Mac app (wails/, the desktop shell) built with the same flag.
	t.Run("mac app", func(t *testing.T) {
		if runtime.GOOS != "darwin" {
			t.Skip("the Mac app builds on macOS only")
		}
		if _, err := static.WebApp.Open("index.html"); err != nil {
			t.Skip("the Mac app needs the web app: pnpm -C web build && go generate ./static")
		}
		app := filepath.Join(dir, "orso-app")
		build := exec.Command("go", "build", "-tags", "desktop,production", "-o", app,
			"-ldflags", "-X github.com/Blaise1030/orso/wails/platform.Version=9.9.9", "../..")
		build.Env = append(os.Environ(), "CGO_LDFLAGS=-framework UniformTypeIdentifiers")
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("go build: %v\n%s", err, out)
		}
		cmd := exec.Command(app, "-headless", "-addr", "127.0.0.1:0", "-projects-dir", projects)
		cmd.Env = serve.Env
		base, _ := startReady(t, cmd)
		if v := healthVersion(t, base); v != "9.9.9" {
			t.Errorf("Mac app /api/health version = %q, want 9.9.9", v)
		}
	})
}

// startReady starts cmd and waits for its "orso ready: <url>" line; base is that port on 127.0.0.1.
func startReady(t *testing.T, cmd *exec.Cmd) (base string, stderr *bytes.Buffer) {
	t.Helper()
	stdout, _ := cmd.StdoutPipe()
	stderr = &bytes.Buffer{}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	ready := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(stdout).ReadString('\n')
		ready <- line
	}()
	select {
	case line := <-ready:
		m := regexp.MustCompile(`:(\d+)/`).FindStringSubmatch(line)
		if m == nil {
			t.Fatalf("no ready line: %q\n%s", line, stderr.String())
		}
		return "http://127.0.0.1:" + m[1], stderr
	case <-time.After(30 * time.Second):
		t.Fatalf("never got ready\n%s", stderr.String())
	}
	return "", nil
}

func healthVersion(t *testing.T, base string) string {
	var health struct{ Version string }
	call(t, "GET", base+"/api/health", nil, &health)
	return health.Version
}

// call sends a JSON request and decodes the reply into out; a status of 400 or more fails the test.
func call(t *testing.T, method, url string, body any, out any) {
	t.Helper()
	var rd *strings.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = strings.NewReader(string(b))
	} else {
		rd = strings.NewReader("")
	}
	req, _ := http.NewRequest(method, url, rd)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 400 {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("%s %s: %d %s", method, url, res.StatusCode, b)
	}
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		t.Fatalf("%s %s: %d %v", method, url, res.StatusCode, err)
	}
}
