package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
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
	stdout, _ := serve.StdoutPipe()
	var stderr bytes.Buffer
	serve.Stderr = &stderr
	if err := serve.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { serve.Process.Kill(); serve.Wait() })
	ready := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(stdout).ReadString('\n')
		ready <- line
	}()
	var base string
	select {
	case line := <-ready:
		m := regexp.MustCompile(`:(\d+)/`).FindStringSubmatch(line)
		if m == nil {
			t.Fatalf("no ready line: %q\n%s", line, stderr.String())
		}
		base = "http://127.0.0.1:" + m[1]
	case <-time.After(30 * time.Second):
		t.Fatalf("serve never got ready\n%s", stderr.String())
	}

	// GET /api/health
	var health struct{ Version string }
	call(t, "GET", base+"/api/health", nil, &health)
	if health.Version != "9.9.9" {
		t.Errorf("/api/health version = %q, want 9.9.9", health.Version)
	}

	// Start a chat; the stub reads the initialize request.
	var chat struct{ ID string }
	call(t, "POST", base+"/api/chat/site", map[string]any{"provider": "claude"}, &chat)
	call(t, "POST", base+"/api/chat/site/"+chat.ID+"/start", nil, nil)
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
}

// call sends a JSON request; a nil out skips decoding. Any status is accepted: the caller checks the body.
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
	if out != nil {
		if err := json.NewDecoder(res.Body).Decode(out); err != nil {
			t.Fatalf("%s %s: %d %v", method, url, res.StatusCode, err)
		}
	}
}
