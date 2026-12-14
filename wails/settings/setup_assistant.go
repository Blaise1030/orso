package settings

// The assistant half of src/settings/http/setup.rs: runtime downloads, provider status, verify,
// sign-in, the ACP registry and user-added agents, over wails/assistant.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Blaise1030/orso/wails/assistant"
	"github.com/Blaise1030/orso/wails/platform"
)

const (
	probeTTL          = 30 * time.Second // how long a signed-in probe stays fresh
	signedOutProbeTTL = 3 * time.Second  // setup polls while the user signs in in Terminal
	verifyTimeout     = 25 * time.Second // initialize + session/new
)

func (s *Setup) registerAssistant(mux *http.ServeMux) {
	if s.Logins == nil {
		s.Logins = assistant.NewLoginManager(s.Agents.Resolver)
	}
	mux.HandleFunc("POST /api/setup/runtimes/{id}/download", s.download)
	mux.HandleFunc("POST /api/setup/runtimes/{id}/cancel", s.cancel)
	mux.HandleFunc("POST /api/setup/runtimes/{id}/retry", s.retry)
	mux.HandleFunc("POST /api/setup/providers/{id}/verify", s.verify)
	mux.HandleFunc("POST /api/setup/providers/{id}/sign-in", s.signIn)
	mux.HandleFunc("GET /api/setup/providers/{id}/sign-in", s.signInCurrent)
	mux.HandleFunc("POST /api/setup/providers/{id}/sign-in/code", s.signInCode)
	mux.HandleFunc("POST /api/setup/providers/{id}/cancel", s.cancelSignIn)
	mux.HandleFunc("POST /api/setup/providers/{id}/sign-out", s.signOut)
	mux.HandleFunc("GET /api/setup/acp-registry", s.acpRegistryList)
	mux.HandleFunc("POST /api/setup/acp-registry/{id}/add", s.acpRegistryAdd)
	mux.HandleFunc("POST /api/setup/agents/local", s.addLocalAgent)
	mux.HandleFunc("DELETE /api/setup/agents/{id}", s.removeAgent)
}

// RuntimeStatus is one runtime's wire state (camelCase phases).
type RuntimeStatus struct {
	Phase          string  `json:"phase"`
	Version        *string `json:"version"`
	Source         *string `json:"source"`
	Progress       *uint8  `json:"progress"`
	Message        *string `json:"message"`
	DownloadBytes  *uint64 `json:"downloadBytes,omitempty"`
	InstalledBytes *uint64 `json:"installedBytes,omitempty"`
}

func unsupported(message string) RuntimeStatus {
	return RuntimeStatus{Phase: "notDownloaded", Message: &message}
}

func readySystem(version *string) RuntimeStatus {
	system := "system"
	return RuntimeStatus{Phase: "ready", Version: version, Source: &system}
}

var phaseNames = map[assistant.PhaseKind]string{
	assistant.PhaseNotDownloaded:   "notDownloaded",
	assistant.PhaseDownloading:     "downloading",
	assistant.PhaseFinishing:       "finishing",
	assistant.PhaseReady:           "ready",
	assistant.PhaseDownloadError:   "downloadError",
	assistant.PhaseUpdateAvailable: "updateAvailable",
}

func fromSnapshot(snap assistant.RuntimeSnapshot) RuntimeStatus {
	st := RuntimeStatus{Phase: phaseNames[snap.Kind], Version: snap.Version, Progress: snap.Progress,
		Message: snap.Message, DownloadBytes: snap.DownloadBytes, InstalledBytes: snap.InstalledBytes}
	if snap.Source != nil {
		source := string(*snap.Source)
		st.Source = &source
	}
	return st
}

func (r RuntimeStatus) ready() bool { return r.Phase == "ready" }

// ProviderStatus is one assistant as /api/setup/status and /api/setup/runtimes report it.
type ProviderStatus struct {
	ID         string        `json:"id"`
	Name       string        `json:"name"`
	Available  bool          `json:"available"` // a runnable copy exists
	Runtime    RuntimeStatus `json:"runtime"`
	Installed  bool          `json:"installed"`
	SignedIn   *bool         `json:"signedIn"` // null when the CLI could not tell
	ChatReady  bool          `json:"chatReady"`
	FreeModels bool          `json:"freeModels"`
	Reason     *string       `json:"reason"`
	Source     string        `json:"source,omitempty"`
	LicenseURL string        `json:"licenseUrl,omitempty"`
}

type verifyResult struct {
	ChatReady bool    `json:"chatReady"`
	Reason    *string `json:"reason"`
}

func runtimeID(id string) (assistant.RuntimeID, error) {
	rid, err := assistant.ParseRuntimeID(id)
	if err != nil {
		return "", platform.Enoent("no such runtime: " + id)
	}
	return rid, nil
}

func hasAdapter(id assistant.RuntimeID) bool {
	return id == assistant.RuntimeClaude || id == assistant.RuntimeCodex
}

func (s *Setup) snapshotStatus(id assistant.RuntimeID) RuntimeStatus {
	snap, err := s.Agents.Runtimes.Snapshot(id)
	if err != nil {
		return unsupported(err.Error())
	}
	return fromSnapshot(snap)
}

func (s *Setup) nodeStatus() RuntimeStatus {
	if s.Target == "" {
		return unsupported(unsupportedMac)
	}
	return s.snapshotStatus(assistant.RuntimeNode)
}

// managesGit: orso runs its own git when there is a managed-runtime target (macOS) and the
// runtime lock pins git (state.rs manages_git). Otherwise the system git runs, as on Linux.
func (s *Setup) managesGit() bool {
	if s.Agents == nil || s.Target == "" {
		return false
	}
	_, err := s.Agents.Runtimes.Lock().Runtime(assistant.RuntimeGit)
	return err == nil
}

// gitStatus is managed git's status, nil when orso runs the system git.
func (s *Setup) gitStatus() *RuntimeStatus {
	if !s.managesGit() {
		return nil
	}
	st := s.snapshotStatus(assistant.RuntimeGit)
	return &st
}

// managedGitRuns: an installed managed git can run, because the daemon already runs one, or the
// runtime store records an installed version (ready, update available, or a failed update).
func (s *Setup) managedGitRuns() bool {
	if platform.CurrentGitBin().Kind == platform.GitManaged {
		return true
	}
	phase, err := s.Agents.Runtimes.Phase(assistant.RuntimeGit)
	return err == nil && phase.Version != nil
}

// refreshSitePaths hands the new child PATH (a managed Node install changes it) to npm and dev.
func (s *Setup) refreshSitePaths() {
	if s.RefreshPaths != nil {
		s.RefreshPaths(s.Agents.Resolver.ChildPath(""))
	}
}

// ensureAdapter installs the pinned ACP adapter without blocking the request.
func (s *Setup) ensureAdapter(id assistant.RuntimeID) {
	go func() { _, _ = s.Agents.Runtimes.EnsureAdapter(id) }()
}

// POST /api/setup/runtimes/{id}/download → the runtime's status (200 even on a download error;
// the status carries the message).
func (s *Setup) download(w http.ResponseWriter, r *http.Request) {
	s.action(w, r, s.Agents.Runtimes.Download, func(id assistant.RuntimeID, st RuntimeStatus) {
		// Claude and Codex need the pinned ACP adapter as well as the CLI.
		if hasAdapter(id) && st.ready() {
			s.ensureAdapter(id)
		}
	})
}

// POST /api/setup/runtimes/{id}/retry.
func (s *Setup) retry(w http.ResponseWriter, r *http.Request) {
	s.action(w, r, s.Agents.Runtimes.Retry, nil)
}

func (s *Setup) action(w http.ResponseWriter, r *http.Request, run func(assistant.RuntimeID) (assistant.RuntimeSnapshot, error), after func(assistant.RuntimeID, RuntimeStatus)) {
	id, err := runtimeID(r.PathValue("id"))
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	if s.Target == "" {
		platform.Reply(w, http.StatusOK, unsupported(unsupportedMac), nil)
		return
	}
	snap, err := run(id)
	var st RuntimeStatus
	switch {
	case err == nil:
		s.probes.clear(string(id))
		// Before answering, so npm and the dev server have the new install by the next click.
		s.refreshSitePaths()
		st = fromSnapshot(snap)
	case assistant.KindOf(err) == assistant.ErrBusy:
		platform.Reply(w, 0, nil, platform.Conflict("that download is already running; wait for it or cancel it"))
		return
	default:
		s.probes.clear(string(id))
		s.refreshSitePaths()
		// The manager keeps the failure in its status; the row shows Retry.
		st = s.snapshotStatus(id)
	}
	if after != nil {
		after(id, st)
	}
	platform.Reply(w, http.StatusOK, st, nil)
}

// POST /api/setup/runtimes/{id}/cancel.
func (s *Setup) cancel(w http.ResponseWriter, r *http.Request) {
	id, err := runtimeID(r.PathValue("id"))
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	_, _ = s.Agents.Runtimes.Cancel(id)
	if hasAdapter(id) {
		s.Agents.Runtimes.CancelAdapter(id)
	}
	s.probes.clear(string(id))
	s.refreshSitePaths()
	platform.Reply(w, http.StatusOK, s.snapshotStatus(id), nil)
}

func (s *Setup) providerStatuses(found func(string) bool) ([]ProviderStatus, error) {
	providers, err := s.Agents.Providers()
	if err != nil {
		return nil, err
	}
	out := make([]ProviderStatus, 0, len(providers))
	for _, p := range providers {
		out = append(out, s.providerStatus(p, found))
	}
	return out, nil
}

// userAddedAgent: local and registry agents with an ACP argv chat without a managed download.
func userAddedAgent(p assistant.Provider) bool {
	return len(p.ACP) > 0 && (p.Source == assistant.SourceLocal || p.Source == assistant.SourceRegistry)
}

func (s *Setup) providerRuntime(id string, systemAvailable bool) RuntimeStatus {
	rid, ok := assistant.RuntimeFromProvider(id)
	if !ok {
		return unsupported("this provider is configured outside the daemon")
	}
	if s.Target == "" {
		return unsupported(unsupportedMac)
	}
	st := s.snapshotStatus(rid)
	if !st.ready() && systemAvailable && st.Phase == "notDownloaded" {
		return readySystem(nil)
	}
	return st
}

func strp(v string) *string { return &v }

func (s *Setup) providerStatus(p assistant.Provider, found func(string) bool) ProviderStatus {
	id := p.ID
	agents := s.Agents
	userAgent := userAddedAgent(p)
	program := id
	if len(p.Command) > 0 {
		program = p.Command[0]
	}
	resolved, rerr := agents.Resolver.Resolve(id)
	managed := rerr == nil && resolved.Managed
	available := found(program) || managed || userAgent
	var rt RuntimeStatus
	if userAgent {
		var version *string
		if p.Version != "" {
			version = strp(p.Version)
		}
		rt = readySystem(version)
	} else {
		rt = s.providerRuntime(id, available)
	}
	acp, _ := agents.ACPArgv(id)
	freeModels := id == "opencode"
	nativeACP := id == "opencode" || id == "cursor"
	adapterID, hasAdapterProvider := assistant.RuntimeID(""), false
	if id == "claude" || id == "codex" {
		adapterID, hasAdapterProvider = assistant.RuntimeID(id), true
	}
	explicit := agents.HasExplicitACP(id) || userAgent
	var adapter assistant.AdapterState
	if hasAdapterProvider {
		adapter = agents.Runtimes.AdapterState(adapterID)
	}
	adapterReady := !hasAdapterProvider || explicit || adapter.IsReady()

	// Once the provider and Node are ready, install the pinned adapter in the background; the
	// next poll reports chatReady.
	if hasAdapterProvider && !explicit && (rt.ready() || available) && adapter.Kind == assistant.AdapterMissing &&
		!agents.Runtimes.AdapterNeedsNode(adapterID) {
		s.ensureAdapter(adapterID)
	}

	runnable := acp != nil &&
		(userAgent || explicit || ((available || managed) && rt.ready())) &&
		(userAgent || nativeACP || adapterReady)
	var signedIn *bool
	if available || managed {
		signedIn = s.probeSignedIn(id)
	}
	// OpenCode free models need a working Console login; elsewhere an unknown probe is OK so a
	// flaky status command doesn't block a working CLI.
	var chatReady bool
	if id == "opencode" {
		chatReady = runnable && signedIn != nil && *signedIn
	} else {
		chatReady = runnable && (signedIn == nil || *signedIn)
	}
	name := display(id)
	var reason *string
	switch {
	case chatReady:
	case s.Target == "":
		reason = strp("Assistants aren't available on this Mac.")
	case !rt.ready() && !available:
		reason = strp(fmt.Sprintf("Install %s to start chatting.", name))
	case !nativeACP && !adapterReady:
		if r := agents.UnavailableReason(id); r != "" {
			reason = &r
		} else {
			reason = strp(fmt.Sprintf("Chat with %s isn't ready yet. Check its setup and try again.", name))
		}
	case acp == nil:
		if r := agents.UnavailableReason(id); r != "" {
			reason = &r
		} else {
			reason = strp(fmt.Sprintf("Chat isn't set up for %s yet.", name))
		}
	case signedIn != nil && !*signedIn:
		if freeModels {
			reason = strp(fmt.Sprintf("Sign in to %s to use free models.", name))
		} else {
			reason = strp(fmt.Sprintf("Sign in to use your %s plan.", name))
		}
	default:
		reason = strp(fmt.Sprintf("%s isn't ready yet.", name))
	}
	label := p.DisplayName
	if label == "" {
		label = assistant.DisplayName(id)
	}
	source := ""
	if p.Source != "" && p.Source != assistant.SourceBuiltin {
		source = string(p.Source)
	}
	return ProviderStatus{ID: id, Name: label, Available: available, Runtime: rt,
		Installed: available || managed || rt.ready(), SignedIn: signedIn, ChatReady: chatReady,
		FreeModels: freeModels, Reason: reason, Source: source, LicenseURL: p.LicenseURL}
}

func (s *Setup) probeSignedIn(id string) *bool {
	if v, ok := s.probes.get(id); ok {
		return v
	}
	var v *bool
	if signedIn, known := s.Logins.SignedIn(id); known {
		v = &signedIn
	}
	s.probes.put(id, v)
	return v
}

// POST /api/setup/providers/{id}/verify: start the resolved ACP command and complete
// initialize + session/new in a temp directory.
func (s *Setup) verify(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("id")
	reply := func(reason string) {
		res := verifyResult{ChatReady: reason == ""}
		if reason != "" {
			res.Reason = &reason
		}
		platform.Reply(w, http.StatusOK, res, nil)
	}
	// The adapter is part of "installed": put it in place before the handshake.
	if rid, ok := assistant.RuntimeFromProvider(provider); ok && hasAdapter(rid) && !s.Agents.HasExplicitACP(provider) {
		if _, err := s.Agents.Runtimes.EnsureAdapter(rid); err != nil {
			reply(err.Error())
			return
		}
		s.probes.clear(provider)
	}
	argv, err := s.Agents.ACPArgv(provider)
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	if argv == nil {
		reason := s.Agents.UnavailableReason(provider)
		if reason == "" {
			reason = fmt.Sprintf("Chat isn't set up for %s yet.", display(provider))
		}
		reply(reason)
		return
	}
	if len(argv) == 0 {
		reply("Chat isn't set up yet.")
		return
	}
	dir := filepath.Join(os.TempDir(), "orso-verify-"+platform.RandomToken())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		platform.Reply(w, 0, nil, platform.FromIO(err))
		return
	}
	handshake := s.Handshake
	if handshake == nil {
		handshake = func(ctx context.Context, argv []string, dir string, env []string) error {
			return assistant.ACPHandshake(ctx, argv, dir, env, true)
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), verifyTimeout)
	err = handshake(ctx, argv, dir, s.Agents.Env(""))
	timedOut := ctx.Err() != nil
	cancel()
	_ = os.RemoveAll(dir)
	switch {
	case err == nil:
		s.probes.rememberVerified(provider)
		reply("")
	case timedOut || errors.Is(err, context.DeadlineExceeded):
		reply(fmt.Sprintf("%s took too long to check in. Try again.", display(provider)))
	default:
		reply(fmt.Sprintf("%s did not finish checking in: %v", display(provider), err))
	}
}

// POST /api/setup/providers/{id}/sign-in → start or poll the provider's login.
func (s *Setup) signIn(w http.ResponseWriter, r *http.Request) {
	platform.Reply(w, http.StatusOK, s.Logins.Start(r.PathValue("id")), nil)
}

// GET /api/setup/providers/{id}/sign-in → the current flow state.
func (s *Setup) signInCurrent(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("id")
	reply, ok := s.Logins.Current(provider)
	if !ok {
		reply = assistant.SignInReply{State: assistant.SignInCancelled, Message: "No sign-in is in progress."}
	}
	// A cached "signed out" probe would otherwise outlive the finished login.
	if reply.State == assistant.SignInConnected {
		s.probes.clear(provider)
	}
	platform.Reply(w, http.StatusOK, reply, nil)
}

// POST /api/setup/providers/{id}/sign-in/code {code}.
func (s *Setup) signInCode(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("id")
	var code string
	b, err := body(r, 0, "")
	if err == nil {
		err = decodeField(b, "code", &code, "{ code }")
	}
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	reply := s.Logins.SubmitCode(provider, code)
	s.probes.clear(provider)
	platform.Reply(w, http.StatusOK, reply, nil)
}

// POST /api/setup/providers/{id}/cancel.
func (s *Setup) cancelSignIn(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("id")
	reply := s.Logins.Cancel(provider)
	s.probes.clear(provider)
	platform.Reply(w, http.StatusOK, reply, nil)
}

// POST /api/setup/providers/{id}/sign-out.
func (s *Setup) signOut(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("id")
	reply := s.Logins.SignOut(provider)
	s.probes.clear(provider)
	platform.Reply(w, http.StatusOK, reply, nil)
}

func (s *Setup) agentsPath() (string, error) {
	if s.Agents.AgentsConfig == "" {
		return "", &platform.Error{Status: 502, Code: "AGENT_ERR", Message: "agents.json path is not configured"}
	}
	return s.Agents.AgentsConfig, nil
}

func (s *Setup) registryPlatform() string {
	if s.Target == assistant.DarwinX64 {
		return "darwin-x86_64"
	}
	return "darwin-aarch64"
}

// GET /api/setup/acp-registry → {agents} for this host platform.
func (s *Setup) acpRegistryList(w http.ResponseWriter, r *http.Request) {
	agents, err := assistant.NewACPRegistry(s.RuntimeDir).ListForPlatform(s.registryPlatform())
	platform.Reply(w, http.StatusOK, map[string]any{"agents": agents}, err)
}

// POST /api/setup/acp-registry/{id}/add {acceptLicense} → provider status.
func (s *Setup) acpRegistryAdd(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AcceptLicense bool `json:"acceptLicense"`
	}
	b, _ := body(r, 0, "")
	if json.Unmarshal(b, &req) != nil {
		req.AcceptLicense = false // like serde's unwrap_or: any bad body is "not accepted"
	}
	path, err := s.agentsPath()
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	installed, err := assistant.NewACPRegistry(s.RuntimeDir).Install(r.PathValue("id"), req.AcceptLicense)
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	saved, err := assistant.Upsert(path, assistant.Provider{
		ID: installed.ID, Command: []string{installed.ACP[0]}, ACP: installed.ACP,
		DisplayName: installed.DisplayName, Source: assistant.SourceRegistry, RegistryID: installed.ID,
		Version: installed.Version, License: installed.License, LicenseURL: installed.LicenseURL,
		Repository: installed.Repository, AcceptedLicenseAt: time.Now().UTC().Format("2006-01-02T15:04:05Z"),
	})
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	platform.Reply(w, http.StatusOK, s.providerStatus(saved, func(string) bool { return false }), nil)
}

// POST /api/setup/agents/local {id, displayName, acp} → provider status.
func (s *Setup) addLocalAgent(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID          *string   `json:"id"`
		DisplayName *string   `json:"displayName"`
		ACP         *[]string `json:"acp"`
	}
	b, err := body(r, 0, "")
	if err == nil {
		if derr := json.Unmarshal(b, &req); derr != nil {
			err = platform.BadReq(fmt.Sprintf("expected { id, displayName, acp }: %v", derr))
		} else if missing := firstMissing(req.ID == nil, "id", req.DisplayName == nil, "displayName", req.ACP == nil, "acp"); missing != "" {
			err = platform.BadReq(fmt.Sprintf("expected { id, displayName, acp }: missing field `%s`", missing))
		}
	}
	var path string
	if err == nil {
		path, err = s.agentsPath()
	}
	var saved assistant.Provider
	if err == nil {
		saved, err = assistant.UpsertLocal(path, *req.ID, *req.DisplayName, *req.ACP)
	}
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	platform.Reply(w, http.StatusOK, s.providerStatus(saved, func(string) bool { return false }), nil)
}

func firstMissing(pairs ...any) string {
	for i := 0; i+1 < len(pairs); i += 2 {
		if pairs[i].(bool) {
			return pairs[i+1].(string)
		}
	}
	return ""
}

// DELETE /api/setup/agents/{id} → {deleted}.
func (s *Setup) removeAgent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	path, err := s.agentsPath()
	if err == nil {
		err = assistant.RemoveUser(path, id)
	}
	platform.Reply(w, http.StatusOK, map[string]any{"deleted": id}, err)
}

func display(providerID string) string {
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

// probeCache keeps provider auth probes briefly so /api/setup/status polling is cheap.
type probeCache struct {
	mu      sync.Mutex
	entries map[string]cachedProbe
}

type cachedProbe struct {
	at       time.Time
	signedIn *bool
}

func (c *probeCache) get(id string) (*bool, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[id]
	if !ok {
		return nil, false
	}
	ttl := signedOutProbeTTL
	if e.signedIn != nil && *e.signedIn {
		ttl = probeTTL
	}
	if time.Since(e.at) >= ttl {
		return nil, false
	}
	return e.signedIn, true
}

func (c *probeCache) put(id string, signedIn *bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[string]cachedProbe{}
	}
	c.entries[id] = cachedProbe{at: time.Now(), signedIn: signedIn}
}

// rememberVerified: a finished ACP handshake is the strongest signal there is.
func (c *probeCache) rememberVerified(id string) {
	if id != "opencode" {
		yes := true
		c.put(id, &yes)
	}
}

func (c *probeCache) clear(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, id)
}
