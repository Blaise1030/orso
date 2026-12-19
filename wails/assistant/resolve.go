package assistant

// Port of src/assistant/runtime/resolve.rs: resolve a provider to a managed runtime or the
// user's own CLI. Managed installs are always addressed by absolute path; PATH is only used to
// find a system fallback and to build child environments (git shim, managed Node, managed
// provider bins, login-shell PATH, daemon PATH).

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ResolveSource is where a provider executable came from.
type ResolveSource string

const (
	ResolveManaged ResolveSource = "managed"
	ResolveSystem  ResolveSource = "system"
)

// ACPSource is which override supplied an ACP argv.
type ACPSource string

const (
	ACPFromEnv          ACPSource = "env"
	ACPFromAgentsConfig ACPSource = "agents-config"
	ACPFromManaged      ACPSource = "managed"
	ACPFromSystem       ACPSource = "system"
)

// ResolvedProvider is a resolved provider executable. Version is "" when unknown.
type ResolvedProvider struct {
	ID         string
	Executable string
	Version    string
	Source     ResolveSource
	Managed    bool
}

// Argv is the base argv for an interactive launch.
func (r ResolvedProvider) Argv() []string { return []string{r.Executable} }

// BinDir is the directory to add to PATH for this provider.
func (r ResolvedProvider) BinDir() string { return filepath.Dir(r.Executable) }

// ACPResolution is an ACP argv and where it came from.
type ACPResolution struct {
	Argv   []string
	Source ACPSource
}

// ManagedInstall is one managed install found in the store.
type ManagedInstall struct {
	ID      RuntimeID
	Version string
	Root    string
}

// AgentACPOverrides are ACP overrides parsed from agents.json.
type AgentACPOverrides map[string][]string

// Insert adds a non-empty argv.
func (o AgentACPOverrides) Insert(providerID string, argv []string) {
	if len(argv) > 0 {
		o[providerID] = argv
	}
}

// OverridesFromProviders collects the explicit acp arrays; pass only entries read from
// agents.json (built-in defaults are not overrides).
func OverridesFromProviders(providers []Provider) AgentACPOverrides {
	o := AgentACPOverrides{}
	for _, p := range providers {
		o.Insert(p.ID, p.ACP)
	}
	return o
}

// ACPPrecedence picks the first non-empty argv: environment, agents.json, managed, system.
func ACPPrecedence(environment, agents, managed, system []string) (ACPResolution, bool) {
	for _, c := range []struct {
		argv   []string
		source ACPSource
	}{{environment, ACPFromEnv}, {agents, ACPFromAgentsConfig}, {managed, ACPFromManaged}, {system, ACPFromSystem}} {
		if len(c.argv) > 0 {
			return ACPResolution{Argv: c.argv, Source: c.source}, true
		}
	}
	return ACPResolution{}, false
}

// ParseACPOverride parses ORSO_ACP_ARGV (a JSON string array); bad JSON or [] is none.
func ParseACPOverride(raw *string) ([]string, bool) {
	if raw == nil {
		return nil, false
	}
	var argv []string
	if err := json.Unmarshal([]byte(*raw), &argv); err != nil || len(argv) == 0 {
		return nil, false
	}
	return argv, true
}

// PathParts are the ordered pieces of a child PATH.
type PathParts struct {
	GitShim        string
	ManagedNodeBin string
	ProviderBins   []string
	LoginShell     string
	Daemon         string
	Extra          []string
}

// BuildPath joins the parts in the documented order, dropping empty and repeated directories.
func BuildPath(p PathParts) string {
	seen := map[string]bool{}
	var dirs []string
	push := func(d string) {
		if d != "" && !seen[d] {
			seen[d] = true
			dirs = append(dirs, d)
		}
	}
	push(p.GitShim)
	push(p.ManagedNodeBin)
	for _, d := range p.ProviderBins {
		push(d)
	}
	for _, d := range filepath.SplitList(p.LoginShell) {
		push(d)
	}
	for _, d := range filepath.SplitList(p.Daemon) {
		push(d)
	}
	for _, d := range p.Extra {
		push(d)
	}
	return strings.Join(dirs, string(os.PathListSeparator))
}

// RuntimeResolver resolves provider ids against a runtime store. Copy it to derive variants.
type RuntimeResolver struct {
	store          string
	lock           *LockFile
	target         RuntimeTarget
	daemonPath     string
	loginShellPath string
	gitShim        string
	acpEnv         []string
	acpEnvSet      bool
	agentsACP      AgentACPOverrides
	providers      []Provider
}

// NewResolver builds a resolver without invoking a login shell.
func NewResolver(store string, lock *LockFile, target RuntimeTarget) RuntimeResolver {
	r := RuntimeResolver{store: store, lock: lock, target: target, daemonPath: os.Getenv("PATH"),
		agentsACP: AgentACPOverrides{}, providers: DefaultProviders()}
	if raw, ok := os.LookupEnv("ORSO_ACP_ARGV"); ok {
		r.acpEnv, r.acpEnvSet = ParseACPOverride(&raw)
	}
	return r
}

// DiscoverResolver also reads the login shell's PATH so a Finder-launched app sees Homebrew.
func DiscoverResolver(store string, lock *LockFile, target RuntimeTarget) RuntimeResolver {
	r := NewResolver(store, lock, target)
	r.loginShellPath = LoginShellPath()
	return r
}

func (r RuntimeResolver) WithDaemonPath(p string) RuntimeResolver     { r.daemonPath = p; return r }
func (r RuntimeResolver) WithLoginShellPath(p string) RuntimeResolver { r.loginShellPath = p; return r }
func (r RuntimeResolver) WithGitShim(dir string) RuntimeResolver      { r.gitShim = dir; return r }

// WithACPEnv pins the environment override (nil means "none", ignoring ORSO_ACP_ARGV).
func (r RuntimeResolver) WithACPEnv(argv []string) RuntimeResolver {
	r.acpEnv, r.acpEnvSet = argv, true
	return r
}
func (r RuntimeResolver) WithAgentsACP(o AgentACPOverrides) RuntimeResolver {
	r.agentsACP = o
	return r
}
func (r RuntimeResolver) WithProviders(p []Provider) RuntimeResolver { r.providers = p; return r }

func (r RuntimeResolver) Store() string         { return r.store }
func (r RuntimeResolver) Lock() *LockFile       { return r.lock }
func (r RuntimeResolver) Target() RuntimeTarget { return r.target }

// ManagedNodeBin is managed Node's bin directory, "" when Node is not installed.
func (r RuntimeResolver) ManagedNodeBin() string {
	if i, ok := r.ManagedInstall(RuntimeNode); ok {
		return filepath.Join(i.Root, "bin")
	}
	return ""
}

// ManagedInstall is the newest usable managed install for a runtime.
func (r RuntimeResolver) ManagedInstall(id RuntimeID) (ManagedInstall, bool) {
	root := filepath.Join(r.store, string(id))
	entries, err := os.ReadDir(root)
	if err != nil {
		return ManagedInstall{}, false
	}
	var best *ManagedInstall
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name())
		m, err := ReadManifest(dir)
		if err != nil || m.Runtime != id {
			continue
		}
		if min := id.MinimumVersion(); min != "" && !VersionMeetsMinimum(m.Version, min) {
			continue
		}
		spec, err := SpecFor(id, r.target, r.lock)
		if err != nil {
			return ManagedInstall{}, false
		}
		if !isExecutable(spec.ExecutablePath(dir)) {
			continue
		}
		// Rust max_by keeps the last of equal maxima.
		if best == nil || VersionCmp(m.Version, best.Version) >= 0 {
			best = &ManagedInstall{ID: id, Version: m.Version, Root: dir}
		}
	}
	if best == nil {
		return ManagedInstall{}, false
	}
	return *best, true
}

// Resolve finds a provider: managed first, then the system CLI. Paths with a slash are taken
// as explicit system installations.
func (r RuntimeResolver) Resolve(providerID string) (ResolvedProvider, error) {
	if strings.Contains(providerID, "/") {
		if isExecutable(providerID) {
			return ResolvedProvider{ID: providerID, Executable: providerID, Source: ResolveSystem}, nil
		}
		return ResolvedProvider{}, errNotFound(providerID + " is not executable")
	}
	if id, ok := RuntimeFromProvider(providerID); ok {
		if install, ok := r.ManagedInstall(id); ok {
			spec, err := SpecFor(id, r.target, r.lock)
			if err != nil {
				return ResolvedProvider{}, err
			}
			return ResolvedProvider{ID: providerID, Executable: spec.ExecutablePath(install.Root),
				Version: install.Version, Source: ResolveManaged, Managed: true}, nil
		}
	}
	exe, ok := r.findOnPath(systemProgram(providerID))
	if !ok {
		return ResolvedProvider{}, errNotFound(providerID + " is not installed")
	}
	return ResolvedProvider{ID: providerID, Executable: exe, Source: ResolveSystem}, nil
}

// ResolveChecked resolves and runs --version (system CLIs), enforcing the minimum version.
func (r RuntimeResolver) ResolveChecked(ctx context.Context, providerID string) (ResolvedProvider, error) {
	resolved, err := r.Resolve(providerID)
	if err != nil {
		return resolved, err
	}
	version := resolved.Version
	if !resolved.Managed {
		if version, err = runCLIVersion(ctx, resolved.Executable); err != nil {
			return resolved, err
		}
	}
	if version != "" {
		if id, ok := RuntimeFromProvider(providerID); ok {
			if min := id.MinimumVersion(); min != "" && !VersionMeetsMinimum(version, min) {
				return resolved, errVersion("at least "+min, version)
			}
		}
	}
	resolved.Version = version
	return resolved, nil
}

// ACP is the ACP argv with the documented precedence.
func (r RuntimeResolver) ACP(providerID string) (ACPResolution, bool) {
	env := r.acpEnv
	if !r.acpEnvSet {
		if raw, ok := os.LookupEnv("ORSO_ACP_ARGV"); ok {
			env, _ = ParseACPOverride(&raw)
		}
	}
	return ACPPrecedence(env, r.agentsACP[providerID], r.managedACPArgv(providerID), r.systemACPArgv(providerID))
}

// ChildPath is PATH for a child process; providerID ("" for none) puts that provider's managed
// bin first, every other managed runtime bin follows.
func (r RuntimeResolver) ChildPath(providerID string) string {
	var bins []string
	if providerID != "" {
		if res, err := r.Resolve(providerID); err == nil && res.Managed {
			bins = append(bins, res.BinDir())
		}
	}
	for _, id := range r.lock.IDs() {
		if install, ok := r.ManagedInstall(id); ok {
			if spec, err := SpecFor(id, r.target, r.lock); err == nil {
				bins = append(bins, spec.BinDir(install.Root))
			}
		}
	}
	return BuildPath(PathParts{GitShim: r.gitShim, ManagedNodeBin: r.ManagedNodeBin(), ProviderBins: bins,
		LoginShell: r.loginShellPath, Daemon: r.daemonPath})
}

func (r RuntimeResolver) findOnPath(program string) (string, bool) {
	seen := map[string]bool{}
	dirs := append(filepath.SplitList(r.loginShellPath), filepath.SplitList(r.daemonPath)...)
	for _, dir := range append(dirs, commonDirs()...) {
		if seen[dir] {
			continue
		}
		seen[dir] = true
		if candidate := filepath.Join(dir, program); isExecutable(candidate) {
			return candidate, true
		}
	}
	return "", false
}

func (r RuntimeResolver) managedACPArgv(providerID string) []string {
	id, ok := RuntimeFromProvider(providerID)
	if !ok {
		return nil
	}
	// The Claude/Codex adapter runs on managed Node and drives a managed or the writer's own
	// CLI, so it does not need a managed copy of the CLI itself.
	if id == RuntimeClaude || id == RuntimeCodex {
		argv, _ := AdapterArgv(r.store, id, r.lock)
		return argv
	}
	install, ok := r.ManagedInstall(id)
	if !ok {
		return nil
	}
	spec, err := SpecFor(id, r.target, r.lock)
	if err != nil {
		return nil
	}
	return []string{spec.ExecutablePath(install.Root), "acp"}
}

func (r RuntimeResolver) systemACPArgv(providerID string) []string {
	id, known := RuntimeFromProvider(providerID)
	if known && (id == RuntimeClaude || id == RuntimeCodex) {
		if pkg, ok := r.lock.ACP[string(id)]; ok {
			return []string{"npx", "--yes", pkg.Package + "@" + pkg.Version}
		}
	}
	if res, err := r.Resolve(providerID); err == nil && known && (id == RuntimeOpenCode || id == RuntimeCursor) {
		return []string{res.Executable, "acp"}
	}
	for _, p := range r.providers {
		if p.ID == providerID && len(p.ACP) > 0 {
			return p.ACP
		}
	}
	return nil
}

func systemProgram(providerID string) string {
	if providerID == "cursor" {
		return "cursor-agent"
	}
	return providerID
}

func commonDirs() []string {
	dirs := []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin"}
	if home, ok := os.LookupEnv("HOME"); ok {
		// OpenCode's installer puts its CLI in ~/.opencode/bin.
		dirs = append(dirs, filepath.Join(home, ".local/bin"), filepath.Join(home, ".opencode/bin"), filepath.Join(home, ".cargo/bin"))
	}
	return dirs
}

// LoginShellPath asks the login shell for its PATH; "" on failure or after 5 s.
func LoginShellPath() string {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/zsh"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Markers keep out anything the shell prints at start or exit (zsh's "Restored session: …").
	const marker = "__ORSO_LOGIN_PATH__"
	out, err := exec.CommandContext(ctx, shell, "-ilc", `printf '`+marker+`%s`+marker+`' "$PATH"`).Output()
	if err != nil {
		return ""
	}
	_, rest, ok := strings.Cut(string(out), marker)
	path, _, ok2 := strings.Cut(rest, marker)
	if !ok || !ok2 {
		return ""
	}
	return strings.TrimSpace(path)
}

func runCLIVersion(ctx context.Context, executable string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, "--version")
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", errNotFound(executable + " --version timed out")
	}
	if err != nil {
		if _, ok := err.(*exec.ExitError); ok {
			return "", errNotFound(fmt.Sprintf("%s --version exited with %v", executable, cmd.ProcessState))
		}
		return "", ioErr(err)
	}
	for _, token := range strings.Fields(stdout.String() + "\n" + stderr.String()) {
		token = strings.TrimFunc(token, func(c rune) bool {
			return !(c < 128 && (c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') || c == '.' || c == '-')
		})
		token = strings.TrimPrefix(token, "v")
		if token != "" && token[0] >= '0' && token[0] <= '9' && strings.Contains(token, ".") {
			return token, nil
		}
	}
	return "", errNotFound(executable + " did not report a version")
}
