package assistant

// Port of src/assistant/runtime/adapter.rs: managed ACP adapters for Claude and Codex.
// OpenCode and Cursor speak ACP themselves; Claude and Codex need a JavaScript bridge pinned in
// agent-runtime.lock.json and installed into <store>/acp/<provider>/ with the managed npm.
// Installs happen in <store>/.staging-acp-… and are renamed into place only after the package
// version and bin have been verified; a failed install leaves the previous adapter untouched.

import (
	"context"
	"encoding/json"
	"fmt"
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
	adapterInstallTimeout = 300 * time.Second
	adapterPoll           = 100 * time.Millisecond
)

// ACPAdapterSpec is the pinned adapter for one provider.
type ACPAdapterSpec struct {
	Provider RuntimeID
	Package  string
	Version  string
}

// AdapterSpecFor looks the adapter up in the lock file. Only Claude and Codex have one.
func AdapterSpecFor(provider RuntimeID, lock *LockFile) (ACPAdapterSpec, error) {
	if provider != RuntimeClaude && provider != RuntimeCodex {
		return ACPAdapterSpec{}, errNotFound(fmt.Sprintf("%s does not need an adapter", provider))
	}
	pkg, ok := lock.ACP[string(provider)]
	if !ok {
		return ACPAdapterSpec{}, errAdapter(fmt.Sprintf("Chat with %s is not available in this build.", adapterDisplay(provider)))
	}
	return ACPAdapterSpec{Provider: provider, Package: pkg.Package, Version: pkg.Version}, nil
}

// Prefix is <store>/acp/<provider>.
func (s ACPAdapterSpec) Prefix(store string) string {
	return filepath.Join(store, "acp", string(s.Provider))
}

// PackageTarget is package@version, the npm install target.
func (s ACPAdapterSpec) PackageTarget() string { return s.Package + "@" + s.Version }

func (s ACPAdapterSpec) packageDir(prefix string) string {
	return filepath.Join(prefix, "node_modules", s.Package)
}

// AdapterManifest is orso-adapter.json, written beside a completed adapter install.
type AdapterManifest struct {
	SchemaVersion uint32    `json:"schemaVersion"`
	Provider      RuntimeID `json:"provider"`
	Package       string    `json:"package"`
	Version       string    `json:"version"`
	Bin           string    `json:"bin"` // relative to the install prefix
	InstalledAt   uint64    `json:"installedAt"`
}

// AdapterStateKind is what the setup screen says about an adapter.
type AdapterStateKind int

const (
	AdapterNotNeeded AdapterStateKind = iota
	AdapterMissing
	AdapterInstalling
	AdapterReady
	AdapterFailed
)

// AdapterState carries Version when Ready and a user-safe Message when Failed.
type AdapterState struct {
	Kind    AdapterStateKind
	Version string
	Message string
}

func (s AdapterState) IsReady() bool { return s.Kind == AdapterReady }

type adapterSlot struct {
	installing bool
	cancel     *atomic.Bool
	err        string
	hasErr     bool
}

// AdapterInstaller installs and reports the pinned ACP adapters. Share it by pointer.
type AdapterInstaller struct {
	store string
	lock  *LockFile
	mu    sync.Mutex
	slots map[RuntimeID]*adapterSlot
	gate  sync.Mutex // serialises installs: adapters share the managed Node and npm cache
}

func newAdapterInstaller(store string, lock *LockFile) *AdapterInstaller {
	return &AdapterInstaller{store: store, lock: lock, slots: map[RuntimeID]*adapterSlot{}}
}

func (a *AdapterInstaller) Store() string { return a.store }

func (a *AdapterInstaller) Spec(provider RuntimeID) (ACPAdapterSpec, error) {
	return AdapterSpecFor(provider, a.lock)
}

// Installed is a verified install for this provider.
func (a *AdapterInstaller) Installed(provider RuntimeID) (*AdapterManifest, bool) {
	spec, err := a.Spec(provider)
	if err != nil {
		return nil, false
	}
	return ReadAdapter(a.store, spec)
}

func (a *AdapterInstaller) slot(provider RuntimeID) *adapterSlot {
	s, ok := a.slots[provider]
	if !ok {
		s = &adapterSlot{}
		a.slots[provider] = s
	}
	return s
}

// State is the current user-facing state.
func (a *AdapterInstaller) State(provider RuntimeID) AdapterState {
	spec, err := a.Spec(provider)
	if err != nil {
		return AdapterState{Kind: AdapterNotNeeded}
	}
	if m, ok := ReadAdapter(a.store, spec); ok {
		return AdapterState{Kind: AdapterReady, Version: m.Version}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.slots[provider]
	switch {
	case !ok:
		return AdapterState{Kind: AdapterMissing}
	case s.installing:
		return AdapterState{Kind: AdapterInstalling}
	case s.hasErr:
		return AdapterState{Kind: AdapterFailed, Message: s.err}
	}
	return AdapterState{Kind: AdapterMissing}
}

// NodeMissing reports whether installing this adapter needs a managed Node that is not there.
func (a *AdapterInstaller) NodeMissing(provider RuntimeID) bool {
	_, err := a.Spec(provider)
	_, ok := LatestNodeBin(a.store)
	return err == nil && !ok
}

// Ensure installs the adapter if it is not already present. Idempotent; safe from a poll.
func (a *AdapterInstaller) Ensure(provider RuntimeID) (*AdapterManifest, error) {
	spec, err := a.Spec(provider)
	if err != nil {
		return nil, err
	}
	if m, ok := ReadAdapter(a.store, spec); ok {
		a.mu.Lock()
		if s, ok := a.slots[provider]; ok {
			s.hasErr, s.err = false, ""
		}
		a.mu.Unlock()
		return m, nil
	}
	// Mark the intent before waiting for the gate so polls do not queue duplicate installs.
	cancel := &atomic.Bool{}
	a.mu.Lock()
	s := a.slot(provider)
	s.installing, s.cancel = true, cancel
	a.mu.Unlock()

	a.gate.Lock()
	defer a.gate.Unlock()
	cancelled := fmt.Sprintf("Setting up chat with %s was cancelled.", adapterDisplay(provider))
	if m, ok := ReadAdapter(a.store, spec); ok {
		a.mu.Lock()
		s := a.slot(provider)
		s.installing, s.cancel, s.hasErr, s.err = false, nil, false, ""
		a.mu.Unlock()
		return m, nil
	}
	if cancel.Load() {
		a.mu.Lock()
		s := a.slot(provider)
		s.installing, s.cancel, s.hasErr, s.err = false, nil, true, cancelled
		a.mu.Unlock()
		return nil, errCanceled
	}
	a.mu.Lock()
	s = a.slot(provider)
	s.installing, s.hasErr, s.err, s.cancel = true, false, "", cancel
	a.mu.Unlock()

	m, err := a.install(spec, cancel)
	a.mu.Lock()
	s = a.slot(provider)
	s.installing, s.cancel = false, nil
	switch {
	case err == nil:
		s.hasErr, s.err = false, ""
	case KindOf(err) == ErrCanceled:
		s.hasErr, s.err = true, cancelled
	default:
		s.hasErr, s.err = true, err.Error()
	}
	a.mu.Unlock()
	return m, err
}

// Shutdown cancels every running install and waits up to within for them to stop, so no npm
// they started outlives the daemon (Rust drops them, and kill_on_drop kills npm, when the
// runtime shuts down).
func (a *AdapterInstaller) Shutdown(within time.Duration) {
	busy := func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		installing := false
		for _, s := range a.slots {
			if s.cancel != nil {
				s.cancel.Store(true)
			}
			installing = installing || s.installing
		}
		return installing
	}
	deadline := time.Now().Add(within)
	for busy() && time.Now().Before(deadline) {
		time.Sleep(adapterPoll)
	}
}

// Cancel stops a running install; the previous adapter keeps working.
func (a *AdapterInstaller) Cancel(provider RuntimeID) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if s, ok := a.slots[provider]; ok && s.cancel != nil {
		s.cancel.Store(true)
	}
}

func (a *AdapterInstaller) install(spec ACPAdapterSpec, cancel *atomic.Bool) (*AdapterManifest, error) {
	provider := spec.Provider
	setup := errAdapter(fmt.Sprintf("Set up the site builder before chatting with %s.", adapterDisplay(provider)))
	nodeBin, ok := LatestNodeBin(a.store)
	if !ok {
		return nil, setup
	}
	npm := filepath.Join(nodeBin, "npm")
	if !isExecutable(npm) {
		return nil, setup
	}
	prefix := spec.Prefix(a.store)
	staging := filepath.Join(a.store, fmt.Sprintf(".staging-acp-%s-%d-%d", provider, os.Getpid(), nonce()))
	_ = os.RemoveAll(staging)
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return nil, ioErr(err)
	}
	logDir := filepath.Join(a.store, ".downloads")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return nil, ioErr(err)
	}
	log := filepath.Join(logDir, fmt.Sprintf("acp-%s-%d.log", provider, nonce()))
	fail := func(err error) (*AdapterManifest, error) {
		_ = os.RemoveAll(staging)
		return nil, err
	}
	if err := runNpm(npm, nodeBin, staging, spec, cancel, log); err != nil {
		if k := KindOf(err); k == ErrCanceled || k == ErrAdapter {
			return fail(err)
		}
		return fail(errAdapter(installFailedText(provider)))
	}
	pkgDir := spec.packageDir(staging)
	version, err := packageVersion(pkgDir)
	if err != nil {
		return fail(err)
	}
	if version != spec.Version {
		return fail(errAdapter(fmt.Sprintf("The chat add-on for %s doesn't match. Set it up again.", adapterDisplay(provider))))
	}
	bin, err := packageBin(staging, pkgDir, provider)
	if err != nil {
		return fail(err)
	}
	m := &AdapterManifest{SchemaVersion: 1, Provider: provider, Package: spec.Package, Version: version,
		Bin: bin, InstalledAt: uint64(time.Now().Unix())}
	if err := writeAdapter(staging, m); err != nil {
		return nil, err
	}
	notSetUp := errAdapter(fmt.Sprintf("Chat with %s could not be set up. Try again.", adapterDisplay(provider)))
	if err := replaceDir(staging, prefix, a.store, ".replaced-acp-"+string(provider)); err != nil {
		return fail(notSetUp)
	}
	if m, ok := ReadAdapter(a.store, spec); ok {
		return m, nil
	}
	return nil, notSetUp
}

// AdapterArgv is the absolute argv for a managed adapter: [<managed node>, <adapter bin>].
func AdapterArgv(store string, provider RuntimeID, lock *LockFile) ([]string, bool) {
	spec, err := AdapterSpecFor(provider, lock)
	if err != nil {
		return nil, false
	}
	m, ok := ReadAdapter(store, spec)
	if !ok {
		return nil, false
	}
	nodeBin, ok := LatestNodeBin(store)
	if !ok {
		return nil, false
	}
	node := filepath.Join(nodeBin, "node")
	bin := filepath.Join(spec.Prefix(store), m.Bin)
	if !isFile(node) || !isFile(bin) {
		return nil, false
	}
	return []string{node, bin}, true
}

// LatestNodeBin is the newest managed Node bin directory.
func LatestNodeBin(store string) (string, bool) {
	root := filepath.Join(store, string(RuntimeNode))
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", false
	}
	var newestVersion, newestBin string
	found := false
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		m, err := ReadManifest(filepath.Join(root, e.Name()))
		if err != nil || m.Runtime != RuntimeNode {
			continue
		}
		node := filepath.Join(root, e.Name(), m.Executable)
		if !isFile(node) {
			continue
		}
		if found && VersionCmp(m.Version, newestVersion) <= 0 {
			continue
		}
		newestVersion, newestBin, found = m.Version, filepath.Dir(node), true
	}
	return newestBin, found
}

// ReadAdapter reads and validates orso-adapter.json below spec.Prefix(store).
func ReadAdapter(store string, spec ACPAdapterSpec) (*AdapterManifest, bool) {
	prefix := spec.Prefix(store)
	text, err := os.ReadFile(filepath.Join(prefix, "orso-adapter.json"))
	if err != nil {
		return nil, false
	}
	var m AdapterManifest
	if err := json.Unmarshal(text, &m); err != nil {
		return nil, false
	}
	if m.SchemaVersion != 1 || m.Provider != spec.Provider || m.Package != spec.Package || m.Version != spec.Version {
		return nil, false
	}
	bin := filepath.Join(prefix, m.Bin)
	if !isFile(bin) || !strings.HasPrefix(bin, prefix+string(filepath.Separator)) {
		return nil, false
	}
	return &m, true
}

func writeAdapter(prefix string, m *AdapterManifest) error {
	text, err := jsonPretty(m)
	if err != nil {
		return errAdapter(err.Error())
	}
	return ioErr(os.WriteFile(filepath.Join(prefix, "orso-adapter.json"), []byte(text+"\n"), 0o644))
}

func readPackageJSON(pkgDir string) (map[string]any, error) {
	text, err := os.ReadFile(filepath.Join(pkgDir, "package.json"))
	if err != nil {
		return nil, errAdapter("The chat add-on did not finish downloading.")
	}
	var v map[string]any
	if err := json.Unmarshal(text, &v); err != nil {
		return nil, errAdapter("The chat add-on is not usable. Try again.")
	}
	return v, nil
}

func packageVersion(pkgDir string) (string, error) {
	pj, err := readPackageJSON(pkgDir)
	if err != nil {
		return "", err
	}
	if v, ok := pj["version"].(string); ok {
		return v, nil
	}
	return "", errAdapter("The chat add-on is missing its version.")
}

// packageBin resolves the package's bin entry to a path relative to the install prefix.
func packageBin(prefix, pkgDir string, provider RuntimeID) (string, error) {
	missing := errAdapter("The chat add-on is missing the program to start.")
	pj, err := readPackageJSON(pkgDir)
	if err != nil {
		return "", err
	}
	relative := ""
	switch bin := pj["bin"].(type) {
	case string:
		relative = bin
	case map[string]any:
		wanted := ""
		switch provider {
		case RuntimeClaude:
			wanted = "claude-agent-acp"
		case RuntimeCodex:
			wanted = "codex-acp"
		default:
			return "", errAdapter("This assistant has no adapter.")
		}
		value, ok := bin[wanted]
		if !ok {
			// shortcut: Go maps are unordered, so "first key containing acp" is the
			// alphabetically first; package.json order would need a token decoder.
			for _, name := range sortedKeys(bin) {
				if strings.Contains(name, "acp") {
					value, ok = bin[name], true
					break
				}
			}
		}
		if !ok && len(bin) == 1 {
			for _, v := range bin {
				value, ok = v, true
			}
		}
		relative, _ = value.(string)
	}
	if relative == "" {
		return "", missing
	}
	if filepath.IsAbs(relative) {
		return "", errAdapter("The chat add-on points outside its own folder.")
	}
	for _, part := range strings.Split(filepath.ToSlash(relative), "/") {
		if part == ".." {
			return "", errAdapter("The chat add-on points outside its own folder.")
		}
	}
	if !isFile(filepath.Join(pkgDir, relative)) {
		return "", missing
	}
	pkgRel, err := filepath.Rel(prefix, pkgDir)
	if err != nil || strings.HasPrefix(pkgRel, "..") {
		return "", errAdapter("The chat add-on is outside its folder.")
	}
	return filepath.ToSlash(filepath.Join(pkgRel, relative)), nil
}

func runNpm(npm, nodeBin, prefix string, spec ACPAdapterSpec, cancel *atomic.Bool, log string) error {
	f, err := os.Create(log)
	if err != nil {
		return ioErr(err)
	}
	defer f.Close()
	cmd := exec.Command(npm, "install", "--prefix", prefix, "--no-audit", "--no-fund", "--omit=dev", spec.PackageTarget())
	cmd.Env = []string{
		"HOME=" + os.Getenv("HOME"),
		"PATH=" + strings.Join([]string{nodeBin, "/usr/bin", "/bin", "/usr/sbin", "/sbin"}, ":"),
		"npm_config_cache=" + filepath.Join(filepath.Dir(log), ".npm-cache"),
	}
	cmd.Stdout, cmd.Stderr = f, f
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return errAdapter(fmt.Sprintf("Couldn't finish setting up chat with %s. Check your connection and try again. (%v)", adapterDisplay(spec.Provider), err))
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	ctx, stop := context.WithTimeout(context.Background(), adapterInstallTimeout)
	defer stop()
	tick := time.NewTicker(adapterPoll)
	defer tick.Stop()
	for {
		select {
		case err := <-done:
			if err != nil {
				return errAdapter(installFailedText(spec.Provider))
			}
			return nil
		case <-tick.C:
			if cancel.Load() {
				killGroup(cmd.Process.Pid)
				<-done
				return errCanceled
			}
		case <-ctx.Done():
			killGroup(cmd.Process.Pid)
			<-done
			return errAdapter(installFailedText(spec.Provider))
		}
	}
}

func installFailedText(provider RuntimeID) string {
	return fmt.Sprintf("Couldn't finish setting up chat with %s. Check your connection and try again.", adapterDisplay(provider))
}

func adapterDisplay(provider RuntimeID) string {
	switch provider {
	case RuntimeClaude:
		return "Claude"
	case RuntimeCodex:
		return "Codex"
	case RuntimeOpenCode:
		return "OpenCode"
	case RuntimeCursor:
		return "Cursor"
	case RuntimeGit:
		return "Git"
	}
	return "the site builder"
}

// killGroup SIGKILLs the process group led by pid.
func killGroup(pid int) {
	if pid > 0 {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}
}
