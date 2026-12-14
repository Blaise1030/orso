package assistant

// Port of src/assistant/runtime/login.rs: provider sign-in. orso never reads or copies
// credential files: it spawns the provider's own login command, shows the URL (and one-time
// code) the CLI prints, forwards a pasted code to the CLI's stdin, and asks the CLI's status
// command whether the account is connected. One pending login per provider; cancelling kills
// the whole process group.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	loginInitialWait  = 3 * time.Second
	loginStatusWait   = 6 * time.Second
	loginFlowTimeout  = 10 * time.Minute
	loginTailLines    = 8
	msgWaitingForPage = "Waiting for the sign-in page…"
	msgFinishBrowser  = "Finish signing in in your browser."
)

// SignInState is the state the setup UI renders.
type SignInState string

const (
	SignInBrowser   SignInState = "browser"
	SignInCode      SignInState = "code"
	SignInConnected SignInState = "connected"
	SignInCancelled SignInState = "cancelled"
	SignInFailed    SignInState = "failed"
)

// SignInReply is the POST /api/setup/providers/{id}/sign-in response.
type SignInReply struct {
	State     SignInState `json:"state"`
	URL       string      `json:"url,omitempty"`
	NeedsCode bool        `json:"needsCode,omitempty"`
	Message   string      `json:"message,omitempty"`
}

func signInFailed(msg string) SignInReply { return SignInReply{State: SignInFailed, Message: msg} }
func signInCancelled(msg string) SignInReply {
	return SignInReply{State: SignInCancelled, Message: msg}
}

// ACPProbe completes an ACP initialize with argv (run in dir with env) and returns its error.
// LoginManager uses it when `claude auth status` cannot answer; nil uses ACPHandshake
// (initialize only), like Rust's AcpClient probe.
type ACPProbe func(ctx context.Context, argv []string, dir string, env []string) error

type pendingLogin struct {
	mu       sync.Mutex
	reply    SignInReply
	tail     []string
	opened   []string
	stdinMu  sync.Mutex
	stdin    io.WriteCloser
	pid      int
	finished atomic.Bool
}

func (p *pendingLogin) current() SignInReply {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.reply
}

// LoginManager runs one sign-in flow per provider. Share it by pointer.
type LoginManager struct {
	resolver    RuntimeResolver
	mu          sync.Mutex
	pending     map[string]*pendingLogin
	opener      func(url string)
	flowTimeout time.Duration
	// Probe is the ACP initialize check for Claude builds without `auth status`.
	Probe ACPProbe
}

func NewLoginManager(resolver RuntimeResolver) *LoginManager {
	return &LoginManager{resolver: resolver, pending: map[string]*pendingLogin{}, opener: openURLDefault, flowTimeout: loginFlowTimeout}
}

// WithOpener replaces the browser opener (tests).
func (m *LoginManager) WithOpener(opener func(url string)) *LoginManager { m.opener = opener; return m }

// WithFlowTimeout sets how long a flow may run before it is stopped (tests).
func (m *LoginManager) WithFlowTimeout(d time.Duration) *LoginManager { m.flowTimeout = d; return m }

// SupportsSignIn reports whether a sign-in flow is known for the provider.
func SupportsSignIn(providerID string) bool { return isBuiltinID(providerID) }

func (m *LoginManager) get(id string) *pendingLogin {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.pending[id]
}

func (m *LoginManager) take(id string) *pendingLogin {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.pending[id]
	delete(m.pending, id)
	return p
}

// Start starts a flow, or returns the pending one. Safe to poll.
func (m *LoginManager) Start(providerID string) SignInReply {
	if !SupportsSignIn(providerID) {
		return signInFailed(providerID + " does not support sign-in")
	}
	if p := m.get(providerID); p != nil {
		reply := p.current()
		if reply.State == SignInBrowser || reply.State == SignInCode {
			return reply
		}
		// A finished flow is replaced so a stale result never blocks signing in again.
		m.take(providerID)
	}
	resolved, err := m.resolver.Resolve(providerID)
	if err != nil {
		return signInFailed(fmt.Sprintf("%s is not installed yet. Set it up first.", loginDisplay(providerID)))
	}
	reply := m.startArgs(providerID, resolved.Executable, loginArgs(providerID))
	// Codex's browser callback can fail on headless Macs; retry once with device auth.
	if providerID == "codex" && reply.State == SignInFailed {
		if p := m.take(providerID); p != nil {
			p.finished.Store(true)
			killGroup(p.pid)
		}
		return m.startArgs(providerID, resolved.Executable, []string{"login", "--device-auth"})
	}
	return reply
}

func (m *LoginManager) startArgs(providerID, executable string, args []string) SignInReply {
	p, err := m.spawnFlow(providerID, executable, args)
	if err != nil {
		return signInFailed(err.Error())
	}
	deadline := time.Now().Add(loginInitialWait)
	for {
		reply := p.current()
		if reply.URL != "" || reply.NeedsCode || reply.State == SignInConnected || reply.State == SignInFailed || reply.State == SignInCancelled {
			return reply
		}
		if time.Now().After(deadline) {
			return reply
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Current is the reply for a pending (or last) flow.
func (m *LoginManager) Current(providerID string) (SignInReply, bool) {
	if p := m.get(providerID); p != nil {
		return p.current(), true
	}
	return SignInReply{}, false
}

// SubmitCode writes a pasted code to the login process.
func (m *LoginManager) SubmitCode(providerID, code string) SignInReply {
	code = strings.TrimSpace(code)
	if code == "" {
		return signInFailed("Enter the code from the sign-in page.")
	}
	p := m.get(providerID)
	if p == nil || p.finished.Load() {
		return signInFailed("Sign-in is not waiting for a code.")
	}
	p.stdinMu.Lock()
	if p.stdin == nil {
		p.stdinMu.Unlock()
		return signInFailed("Sign-in is not waiting for a code.")
	}
	_, err := io.WriteString(p.stdin, code+"\n")
	p.stdinMu.Unlock()
	if err != nil {
		return signInFailed(fmt.Sprintf("Could not send the code: %v", err))
	}
	p.mu.Lock()
	p.reply.Message = "Checking the code…"
	p.mu.Unlock()
	time.Sleep(800 * time.Millisecond)
	return p.current()
}

// Cancel stops the flow and kills its process group.
func (m *LoginManager) Cancel(providerID string) SignInReply {
	if p := m.take(providerID); p != nil {
		p.finished.Store(true)
		killGroup(p.pid)
		p.mu.Lock()
		p.reply = signInCancelled("Sign-in cancelled.")
		p.mu.Unlock()
	}
	return signInCancelled("Sign-in cancelled.")
}

// SignOut signs out through the provider's own CLI.
func (m *LoginManager) SignOut(providerID string) SignInReply {
	if !SupportsSignIn(providerID) {
		return signInFailed(providerID + " does not support sign-out")
	}
	if p := m.take(providerID); p != nil {
		p.finished.Store(true)
		killGroup(p.pid)
	}
	resolved, err := m.resolver.Resolve(providerID)
	if err != nil {
		return signInFailed(fmt.Sprintf("%s is not installed yet.", loginDisplay(providerID)))
	}
	out, ok := runStatus(resolved.Executable, logoutArgs(providerID), m.resolver.ChildPath(providerID))
	switch {
	case !ok:
		return signInFailed(fmt.Sprintf("Could not sign out of %s.", loginDisplay(providerID)))
	case out.success:
		return signInCancelled(fmt.Sprintf("Signed out of %s.", loginDisplay(providerID)))
	}
	return signInFailed(fmt.Sprintf("Could not sign out of %s: %s", loginDisplay(providerID), tailText(out.stderr)))
}

// SignedIn asks the provider's status command whether an account is connected. ok=false means
// the CLI could not tell.
func (m *LoginManager) SignedIn(providerID string) (signedIn, ok bool) {
	if !SupportsSignIn(providerID) {
		return false, false
	}
	return signedInWith(m.resolver, m.Probe, providerID)
}

// tri is Option<bool>: 0 none, 1 true, -1 false.
type tri int

func (t tri) split() (bool, bool) { return t == 1, t != 0 }

func signedInWith(r RuntimeResolver, probe ACPProbe, providerID string) (bool, bool) {
	resolved, err := r.Resolve(providerID)
	if err != nil {
		return false, false
	}
	path := r.ChildPath(providerID)
	var args []string
	switch providerID {
	case "opencode":
		args = []string{"auth", "list", "--format", "json"}
	case "codex":
		args = []string{"login", "status"}
	case "cursor":
		args = []string{"status"}
	case "claude":
		args = []string{"auth", "status"}
	default:
		return false, false
	}
	out, ok := runStatus(resolved.Executable, args, path)
	if !ok {
		return false, false
	}
	switch providerID {
	case "opencode":
		return parseOpencodeAuth(out).split()
	case "claude":
		if t := parseClaudeStatus(out); t != 0 {
			return t.split()
		}
		return claudeACPSignedIn(r, probe).split()
	}
	return parseLoginStatus(out).split()
}

func (m *LoginManager) spawnFlow(providerID, executable string, args []string) (*pendingLogin, error) {
	cmd := exec.Command(executable, args...)
	cmd.Env = append(os.Environ(), "PATH="+m.resolver.ChildPath(providerID))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("Could not start the %s sign-in: %v", loginDisplay(providerID), err)
	}
	p := &pendingLogin{reply: SignInReply{State: SignInBrowser, Message: msgWaitingForPage}, stdin: stdin, pid: cmd.Process.Pid}
	m.mu.Lock()
	m.pending[providerID] = p
	m.mu.Unlock()

	var readers sync.WaitGroup
	for _, stream := range []io.Reader{stdout, stderr} {
		readers.Add(1)
		go func(r io.Reader) {
			defer readers.Done()
			sc := bufio.NewScanner(r)
			for sc.Scan() {
				m.absorbLine(providerID, sc.Text(), p)
			}
		}(stream)
	}

	go func() {
		done := make(chan error, 1)
		// Wait must follow the pipe readers (os/exec closes the pipes on Wait).
		go func() { readers.Wait(); done <- cmd.Wait() }()
		var waitErr error
		select {
		case waitErr = <-done:
		case <-time.After(m.flowTimeout):
			if p.finished.Load() {
				return
			}
			killGroup(p.pid)
			<-done
			p.mu.Lock()
			p.reply = SignInReply{State: SignInFailed, Message: fmt.Sprintf("Signing in to %s took too long. Try again.", loginDisplay(providerID))}
			p.mu.Unlock()
			p.finished.Store(true)
			return
		}
		if p.finished.Load() {
			return
		}
		success := waitErr == nil
		// Give the CLI's credential store a moment to settle.
		time.Sleep(400 * time.Millisecond)
		signedIn, known := signedInWith(m.resolver, m.Probe, providerID)
		// Device flows sometimes exit just before the credential store is updated.
		if known && !signedIn && success {
			deadline := time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) {
				time.Sleep(500 * time.Millisecond)
				if signedIn, known = signedInWith(m.resolver, m.Probe, providerID); !known || signedIn {
					break
				}
			}
		}
		p.mu.Lock()
		suffix := ""
		if len(p.tail) > 0 {
			suffix = " (" + p.tail[len(p.tail)-1] + ")"
		}
		name := loginDisplay(providerID)
		switch {
		case known && !signedIn:
			p.reply.State = SignInFailed
			p.reply.Message = name + " did not finish signing in." + suffix
		case success || known && signedIn:
			p.reply = SignInReply{State: SignInConnected, Message: name + " is connected."}
		default:
			p.reply.State = SignInFailed
			p.reply.Message = name + " sign-in stopped before it finished." + suffix
		}
		p.mu.Unlock()
		p.finished.Store(true)
	}()
	return p, nil
}

func (m *LoginManager) absorbLine(providerID, line string, p *pendingLogin) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return
	}
	p.mu.Lock()
	if len(p.tail) == loginTailLines {
		p.tail = p.tail[1:]
	}
	p.tail = append(p.tail, trimmed)
	lower := strings.ToLower(trimmed)
	state := &p.reply
	if strings.Contains(lower, "paste") || strings.Contains(lower, "authorization code") || strings.Contains(lower, "enter the code") {
		state.State, state.NeedsCode, state.Message = SignInCode, true, "Paste the code from the sign-in page."
	}
	var open string
	if url := findURL(trimmed); url != "" {
		// Claude opens its own tab and prints a fallback URL; opening it too gives two tabs.
		cliOpensBrowser := providerID == "claude"
		if !cliOpensBrowser && !contains(p.opened, url) {
			p.opened = append(p.opened, url)
			open = url
		}
		state.URL = url
		if state.State != SignInCode {
			state.State = SignInBrowser
		}
		// Claude's `Paste code here if prompted > ` has no newline, so offer the box up front.
		if cliOpensBrowser {
			state.NeedsCode = true
		}
		state.Message = msgFinishBrowser
	}
	if code := findDeviceCode(trimmed); code != "" {
		if state.Message == "" || state.Message == msgWaitingForPage || state.Message == msgFinishBrowser {
			state.Message = fmt.Sprintf("Enter code %s on the sign-in page.", code)
		}
	}
	p.mu.Unlock()
	if open != "" {
		m.opener(open)
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func loginArgs(providerID string) []string {
	switch providerID {
	case "opencode":
		return []string{"auth", "login", "opencode", "--method", "device"}
	case "claude":
		return []string{"auth", "login"}
	case "codex", "cursor":
		return []string{"login"}
	}
	return nil
}

func logoutArgs(providerID string) []string {
	switch providerID {
	case "opencode", "claude":
		return []string{"auth", "logout"}
	case "codex", "cursor":
		return []string{"logout"}
	}
	return nil
}

func loginDisplay(providerID string) string {
	switch providerID {
	case "opencode":
		return "OpenCode"
	case "claude":
		return "Claude"
	case "codex":
		return "Codex"
	case "cursor":
		return "Cursor"
	}
	return providerID
}

// openURLDefault opens url with the platform opener. ORSO_NO_BROWSER=1 disables it;
// ORSO_BROWSER_OPENER names another executable.
func openURLDefault(url string) {
	if os.Getenv("ORSO_NO_BROWSER") == "1" {
		return
	}
	opener := os.Getenv("ORSO_BROWSER_OPENER")
	if opener == "" {
		opener = "xdg-open"
		if isFile("/usr/bin/open") {
			opener = "open"
		}
	}
	cmd := exec.Command(opener, url)
	if cmd.Start() == nil {
		go func() { _ = cmd.Wait() }()
	}
}

func findURL(line string) string {
	for _, token := range strings.Fields(line) {
		token = strings.Trim(token, "()[]<>,;\"'")
		if strings.HasPrefix(token, "https://") || strings.HasPrefix(token, "http://") {
			return strings.TrimRight(token, ".")
		}
	}
	return ""
}

func findDeviceCode(line string) string {
	lower := strings.ToLower(line)
	marker := -1
	for _, m := range []string{"enter code", "code:", "code is"} {
		if i := strings.Index(lower, m); i >= 0 {
			marker = i
			break
		}
	}
	if marker < 0 {
		return ""
	}
	rest := line[marker:]
	if _, after, ok := strings.Cut(rest, ":"); ok {
		rest = after
	} else if _, after, ok := strings.Cut(rest, "code is "); ok {
		rest = after
	}
	for _, token := range strings.Fields(rest) {
		token = strings.TrimFunc(token, func(c rune) bool {
			return !(c < 128 && (c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') || c == '-')
		})
		if len(token) >= 4 && len(token) <= 16 && !strings.EqualFold(token, "code") && strings.ContainsAny(token, "0123456789") {
			return token
		}
	}
	return ""
}

// statusOutput is std::process::Output.
type statusOutput struct {
	success        bool
	stdout, stderr string
}

func parseClaudeStatus(out statusOutput) tri {
	var value map[string]any
	if json.Unmarshal([]byte(strings.TrimSpace(out.stdout)), &value) == nil && value != nil {
		for _, key := range []string{"loggedIn", "signedIn", "authenticated", "isLoggedIn"} {
			if b, ok := value[key].(bool); ok {
				return boolTri(b)
			}
		}
		if account, ok := value["account"]; ok && account != nil {
			return 1
		}
		if _, ok := value["email"].(string); ok {
			return 1
		}
	}
	lower := strings.ToLower(out.stdout + "\n" + out.stderr)
	if containsAny(lower, "not logged in", "not signed in", "logged out", "expired", "invalid api key", "please run") {
		return -1
	}
	if containsAny(lower, "unknown command", "unrecognized command", "unrecognized option", "usage:") {
		return 0
	}
	return boolTri(out.success)
}

// parseLoginStatus reads Codex/Cursor's plain status line, falling back to the exit code.
func parseLoginStatus(out statusOutput) tri {
	lower := strings.ToLower(out.stdout + "\n" + out.stderr)
	if containsAny(lower, "not logged in", "not signed in", "logged out", "no credentials", "expired") {
		return -1
	}
	if out.success {
		return 1
	}
	if containsAny(lower, "login", "sign in", "auth", "credential") {
		return -1
	}
	return 0
}

func boolTri(b bool) tri {
	if b {
		return 1
	}
	return -1
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// claudeACPSignedIn completes an ACP initialize when `claude auth status` cannot answer.
func claudeACPSignedIn(r RuntimeResolver, probe ACPProbe) tri {
	if probe == nil {
		probe = func(ctx context.Context, argv []string, dir string, env []string) error {
			return ACPHandshake(ctx, argv, dir, env, false)
		}
	}
	acp, ok := r.ACP("claude")
	if !ok {
		return 0
	}
	for _, arg := range acp.Argv {
		if arg == "npx" || arg == "--yes" || strings.Contains(arg, "npx ") {
			return 0 // never trigger an unpinned download just to probe auth
		}
	}
	dir := filepath.Join(os.TempDir(), fmt.Sprintf("orso-claude-auth-%d-%d", os.Getpid(), time.Now().UnixNano()))
	if os.MkdirAll(dir, 0o755) != nil {
		return 0
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	err := probe(ctx, acp.Argv, dir, []string{"PATH=" + r.ChildPath("claude")})
	switch {
	case err == nil:
		return 1
	case errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil:
		return 0
	}
	if containsAny(strings.ToLower(err.Error()), "login", "sign in", "auth", "credential", "unauthorized") {
		return -1
	}
	return 0
}

func parseOpencodeAuth(out statusOutput) tri {
	trimmed := strings.TrimSpace(out.stdout)
	if trimmed == "" {
		if out.success {
			return -1
		}
		return 0
	}
	var value any
	if json.Unmarshal([]byte(trimmed), &value) == nil {
		return boolTri(opencodeHasUsableAuth(value))
	}
	lower := strings.ToLower(trimmed)
	if strings.Contains(lower, "no credentials") || strings.Contains(lower, "not logged in") {
		return -1
	}
	return 0
}

// opencodeHasUsableAuth: free models and ACP need OpenCode Console (id "opencode"), not a stray
// API key; a Console connection marked needs_auth means signed out.
func opencodeHasUsableAuth(value any) bool {
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			p, _ := item.(map[string]any)
			if p == nil {
				continue
			}
			if id, _ := str(p, "id"); id == "opencode" {
				return opencodeConsoleUsable(p)
			}
			if id, _ := str(p, "provider"); id == "opencode" {
				return opencodeConsoleUsable(p)
			}
		}
		return false
	case map[string]any:
		entry, ok := v["opencode"]
		if !ok || entry == nil {
			return false
		}
		if list, isList := entry.([]any); isList && len(list) == 0 {
			return false
		}
		return true
	}
	return false
}

func opencodeConsoleUsable(p map[string]any) bool {
	conns, ok := p["connections"].([]any)
	if !ok {
		_, hasID := p["id"]
		_, hasProvider := p["provider"]
		return hasID || hasProvider
	}
	if len(conns) == 0 {
		return false
	}
	for _, c := range conns {
		cm, _ := c.(map[string]any)
		status, _ := cm["status"].(map[string]any)
		if s, _ := str(status, "status"); s == "needs_auth" {
			return false
		}
	}
	return true
}

func runStatus(executable string, args []string, path string) (statusOutput, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), loginStatusWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Env = append(os.Environ(), "PATH="+path)
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return statusOutput{}, false
	}
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		return statusOutput{}, false
	}
	return statusOutput{success: err == nil, stdout: stdout.String(), stderr: stderr.String()}, true
}

func tailText(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "the command exited with an error"
	}
	lines := strings.Split(s, "\n")
	return lines[len(lines)-1]
}
