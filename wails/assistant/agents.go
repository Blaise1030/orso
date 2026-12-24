package assistant

// What the chat and setup routes need from the assistant: the ACP argv lookup, the reason a
// provider can't chat, the agent environment (src/chat/http.rs acp_argv_for, has_explicit_acp,
// acp_unavailable_reason, agent_env), the built-in runtime lock and the event bridge (state.rs
// runtime_lock, bridge_runtime_events).

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"

	"github.com/Blaise1030/orso/wails/platform"
)

//go:embed agent-runtime.lock.json
var builtinLock string // shortcut: a copy of the repo-root agent-runtime.lock.json; re-copy when it changes

// CurrentTarget is the target this process runs on, "" when it is not one of ours
// (RuntimeTarget::current).
func CurrentTarget() RuntimeTarget {
	if runtime.GOOS != "darwin" {
		return ""
	}
	switch runtime.GOARCH {
	case "arm64":
		return DarwinArm64
	case "amd64":
		return DarwinX64
	}
	return ""
}

// RuntimeLockOrDefault loads path ("" for none), falling back to the built-in lock, then to an
// empty one (state.rs runtime_lock). Problems are printed like the Rust daemon does.
func RuntimeLockOrDefault(path string) *LockFile {
	if path != "" {
		lock, err := LoadLock(path)
		if err == nil {
			return lock
		}
		fmt.Fprintf(os.Stderr, "orso: %v; using the built-in runtime list\n", err)
	}
	lock, err := ParseLock(builtinLock)
	if err != nil {
		fmt.Fprintf(os.Stderr, "orso: %v; managed assistants are unavailable\n", err)
		return &LockFile{SchemaVersion: 1, Runtimes: map[string]RuntimeLock{}, ACP: map[string]ACPPackage{}}
	}
	return lock
}

// BridgeRuntimeEvents forwards m's events to emit as "setup.runtime" with the flat event fields
// (state.rs bridge_runtime_events). stop ends the forwarding.
func BridgeRuntimeEvents(m *RuntimeManager, emit func(kind string, fields map[string]any)) (stop func()) {
	events, cancel := m.Subscribe()
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			case e := <-events:
				var fields map[string]any
				if json.Unmarshal([]byte(jsonText(e)), &fields) == nil {
					emit(RuntimeEventType, fields)
				}
			}
		}
	}()
	return func() { cancel(); close(done) }
}

// RuntimeEventType is manager.rs RUNTIME_EVENT.
const RuntimeEventType = "setup.runtime"

// Agents answers chat's and setup's questions about one daemon's providers.
type Agents struct {
	Resolver     RuntimeResolver
	Runtimes     *RuntimeManager
	AgentsConfig string // agents.json; "" when not configured
	Port         int    // the daemon's port, for ORSO_URL
	HookExe      string // config.hook_exe_path()
	// RealGit is the git the shim execs (ORSO_REAL_GIT), read at each spawn: the managed git
	// launcher when orso runs its own git, the system git otherwise (chat/http.rs real_git).
	// nil means git_shim::resolve_system_git().
	RealGit func() string
}

// Providers is providers::load(agents_config).
func (a *Agents) Providers() ([]Provider, error) { return Load(a.AgentsConfig) }

// ACPArgv is the ACP argv for providerID: the test/env override first, then explicit
// agents.json entries, then the managed runtime, then a system CLI. Claude and Codex never fall
// back to an unpinned system adapter. nil when the provider is not chat-ready.
func (a *Agents) ACPArgv(providerID string) ([]string, error) {
	if argv, ok := ACPArgv(providerID); ok {
		return argv, nil
	}
	if acp, ok := a.Resolver.ACP(providerID); ok {
		unpinned := (providerID == "claude" || providerID == "codex") && acp.Source == ACPFromSystem
		if !unpinned {
			return acp.Argv, nil
		}
	}
	if _, ok := RuntimeFromProvider(providerID); ok {
		return nil, nil
	}
	providers, err := a.Providers()
	if err != nil {
		return nil, err
	}
	for _, p := range providers {
		if p.ID == providerID {
			if len(p.ACP) == 0 {
				return nil, nil
			}
			return p.ACP, nil
		}
	}
	return nil, nil
}

// HasExplicitACP reports whether an agents.json or environment override supplies the argv.
func (a *Agents) HasExplicitACP(providerID string) bool {
	if _, ok := ACPArgv(providerID); ok {
		return true
	}
	acp, ok := a.Resolver.ACP(providerID)
	return ok && (acp.Source == ACPFromEnv || acp.Source == ACPFromAgentsConfig)
}

// UnavailableReason is a plain reason for a missing ACP command, "" when one was found.
func (a *Agents) UnavailableReason(providerID string) string {
	if argv, err := a.ACPArgv(providerID); err == nil && argv != nil {
		return ""
	}
	name := DisplayName(providerID)
	notSetUp := fmt.Sprintf("Chat isn't set up for %s yet.", name)
	runtimeID, ok := RuntimeFromProvider(providerID)
	if !ok || a.HasExplicitACP(providerID) || (runtimeID != RuntimeClaude && runtimeID != RuntimeCodex) {
		return notSetUp
	}
	// The adapter runs on the managed Node and drives a managed or user-installed CLI.
	if _, err := a.Resolver.Resolve(providerID); err != nil {
		return fmt.Sprintf("Download %s to finish setting up chat.", name)
	}
	switch state := a.Runtimes.AdapterState(runtimeID); state.Kind {
	case AdapterInstalling:
		return fmt.Sprintf("Getting chat with %s ready…", name)
	case AdapterFailed:
		return state.Message
	case AdapterMissing:
		if a.Runtimes.AdapterNeedsNode(runtimeID) {
			return fmt.Sprintf("Set up the site builder to finish chat with %s.", name)
		}
		return fmt.Sprintf("Getting chat with %s ready…", name)
	}
	return fmt.Sprintf("Chat with %s is not ready yet.", name)
}

// Env is the agent-facing environment as "K=V": ORSO_URL, ORSO_PROJECT, ORSO_HOOK_EXE,
// ORSO_REAL_GIT, PATH (git shim and managed bins first), and the adapters' CLI paths.
func (a *Agents) Env(project string) []string {
	env := []string{
		"ORSO_URL=http://127.0.0.1:" + strconv.Itoa(a.Port),
		"ORSO_PROJECT=" + project,
		"ORSO_HOOK_EXE=" + a.HookExe,
		"ORSO_REAL_GIT=" + a.realGit(),
	}
	if path := a.Resolver.ChildPath(""); path != "" {
		env = append(env, "PATH="+path)
	}
	for _, pair := range [][2]string{{"claude", "CLAUDE_CODE_EXECUTABLE"}, {"codex", "CODEX_PATH"}} {
		if resolved, err := a.Resolver.Resolve(pair[0]); err == nil {
			env = append(env, pair[1]+"="+resolved.Executable)
		}
	}
	return env
}

func (a *Agents) realGit() string {
	if a.RealGit != nil {
		return a.RealGit()
	}
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		if c := filepath.Join(d, "git"); isExecutable(c) {
			return c
		}
	}
	return "git"
}

// ACPHandshake starts argv in dir (env "K=V" added to the daemon's), completes ACP initialize
// and, with session, session/new in dir, then kills the agent. Errors read like the chat
// module's AcpClient ("ACP error: …", "ACP agent exited").
func ACPHandshake(ctx context.Context, argv []string, dir string, env []string, session bool) error {
	if len(argv) == 0 {
		return errors.New("empty ACP command")
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to spawn ACP agent `%s`: %v", argv[0], err)
	}
	done := make(chan struct{})
	defer func() { close(done); _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	lines := make(chan map[string]json.RawMessage)
	go func() {
		defer close(lines)
		r := bufio.NewReader(stdout)
		for {
			line, err := r.ReadBytes('\n')
			var msg map[string]json.RawMessage
			if len(line) > 0 && json.Unmarshal(line, &msg) == nil {
				select {
				case lines <- msg:
				case <-done:
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	call := func(id int, method string, params any) (json.RawMessage, error) {
		if _, err := io.WriteString(stdin, jsonText(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})+"\n"); err != nil {
			if errors.Is(err, syscall.EPIPE) { // it exited before reading the request
				return nil, errors.New("ACP agent exited")
			}
			return nil, fmt.Errorf("ACP agent stdin: %w", err)
		}
		for {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case msg, ok := <-lines:
				if !ok {
					return nil, errors.New("ACP agent exited")
				}
				if _, isCall := msg["method"]; isCall {
					if raw, hasID := msg["id"]; hasID && string(raw) != "null" {
						_, _ = io.WriteString(stdin, jsonText(map[string]any{"jsonrpc": "2.0", "id": raw,
							"error": map[string]any{"code": -32601, "message": "method not found"}})+"\n")
					}
					continue
				}
				if string(msg["id"]) != strconv.Itoa(id) {
					continue
				}
				if e, failed := msg["error"]; failed {
					var v any
					_ = json.Unmarshal(e, &v)
					return nil, fmt.Errorf("ACP error: %s", jsonText(v))
				}
				return msg["result"], nil
			}
		}
	}
	res, err := call(1, "initialize", map[string]any{"protocolVersion": 1, "clientCapabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "orso", "version": platform.Version}})
	if err != nil {
		return err
	}
	var init map[string]json.RawMessage
	if json.Unmarshal(res, &init) != nil || init["protocolVersion"] == nil {
		return errors.New("invalid initialize result: missing field `protocolVersion`")
	}
	if !session {
		return nil
	}
	res, err = call(2, "session/new", map[string]any{"cwd": dir, "mcpServers": []any{}})
	if err != nil {
		return err
	}
	var created struct {
		SessionID *string `json:"sessionId"`
	}
	if json.Unmarshal(res, &created) != nil || created.SessionID == nil {
		return errors.New("ACP session/new gave no sessionId")
	}
	return nil
}
