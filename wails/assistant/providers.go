package assistant

// Port of src/assistant/providers.rs: the provider registry read from agents.json and each
// provider's launch argv (turn-end hook, agent guide, sessions, headless runs). See the Rust
// module docs for how each hook was verified against the real CLIs.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"

	"github.com/Blaise1030/orso/wails/platform"
)

// agentErr is ApiError::agent: 502 AGENT_ERR.
func agentErr(msg string) *platform.Error {
	return &platform.Error{Status: 502, Code: "AGENT_ERR", Message: msg}
}

// ProviderSource is where a provider entry came from.
type ProviderSource string

const (
	SourceBuiltin  ProviderSource = "builtin"
	SourceLocal    ProviderSource = "local"
	SourceRegistry ProviderSource = "registry"
)

func parseSource(raw *string) (ProviderSource, error) {
	if raw == nil {
		return SourceBuiltin, nil
	}
	switch s := ProviderSource(*raw); s {
	case SourceBuiltin, SourceLocal, SourceRegistry:
		return s, nil
	}
	return "", fmt.Errorf("unknown source %q", *raw)
}

// Provider is { id, command, acp } plus optional metadata. An empty optional string means None.
// shortcut: Some("") and None are the same here; upgrade to *string if an empty value matters.
type Provider struct {
	ID                string
	Command           []string
	ACP               []string
	DisplayName       string
	Source            ProviderSource // "" is treated as builtin
	RegistryID        string
	Version           string
	License           string
	LicenseURL        string
	Repository        string
	AcceptedLicenseAt string
}

func (p Provider) isBuiltinSource() bool { return p.Source == "" || p.Source == SourceBuiltin }

func (p Provider) hasMeta() bool {
	return p.DisplayName != "" || p.RegistryID != "" || p.Version != "" || p.License != "" ||
		p.LicenseURL != "" || p.Repository != "" || p.AcceptedLicenseAt != ""
}

type providerWire struct {
	ID                string   `json:"id,omitempty"`
	Command           []string `json:"command"`
	ACP               []string `json:"acp"`
	DisplayName       string   `json:"displayName,omitempty"`
	Source            string   `json:"source,omitempty"`
	RegistryID        string   `json:"registryId,omitempty"`
	Version           string   `json:"version,omitempty"`
	License           string   `json:"license,omitempty"`
	LicenseURL        string   `json:"licenseUrl,omitempty"`
	Repository        string   `json:"repository,omitempty"`
	AcceptedLicenseAt string   `json:"acceptedLicenseAt,omitempty"`
}

func (p Provider) wire(withID bool) providerWire {
	w := providerWire{Command: nonNil(p.Command), ACP: nonNil(p.ACP), DisplayName: p.DisplayName,
		RegistryID: p.RegistryID, Version: p.Version, License: p.License, LicenseURL: p.LicenseURL,
		Repository: p.Repository, AcceptedLicenseAt: p.AcceptedLicenseAt}
	if withID {
		w.ID = p.ID
	}
	if !p.isBuiltinSource() {
		w.Source = string(p.Source)
	}
	return w
}

// MarshalJSON is the provider list's camelCase shape; source is omitted when builtin.
func (p Provider) MarshalJSON() ([]byte, error) {
	if p.ID == "" {
		return nil, errors.New("provider without id")
	}
	return []byte(jsonText(p.wire(true))), nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

var (
	acpOverrideMu sync.Mutex
	acpOverride   = map[string][]string{}
)

// SetTestACPArgv installs the ACP argv chat start uses for providerID (tests point it at a fake).
func SetTestACPArgv(providerID string, argv []string) {
	acpOverrideMu.Lock()
	defer acpOverrideMu.Unlock()
	acpOverride[providerID] = argv
}

// ACPArgv is the test override for providerID, else ORSO_ACP_ARGV (a JSON string array).
func ACPArgv(providerID string) ([]string, bool) {
	acpOverrideMu.Lock()
	argv, ok := acpOverride[providerID]
	acpOverrideMu.Unlock()
	if ok {
		return argv, true
	}
	raw, set := os.LookupEnv("ORSO_ACP_ARGV")
	if !set {
		return nil, false
	}
	return ParseACPOverride(&raw)
}

func defaultACP(id string) []string {
	switch id {
	case "cursor":
		return []string{"cursor-agent", "acp"}
	case "claude":
		return []string{"npx", "--yes", "@agentclientprotocol/claude-agent-acp"}
	case "codex":
		return []string{"npx", "--yes", "@agentclientprotocol/codex-acp"}
	case "opencode":
		return []string{"opencode", "acp"}
	}
	return []string{}
}

// SessionKind says which agent conversation a launch belongs to.
type SessionKind int

const (
	// SessionFresh: a new conversation whose id the CLI picks.
	SessionFresh SessionKind = iota
	// SessionAssign: a new conversation with this id.
	SessionAssign
	// SessionResume: continue this conversation.
	SessionResume
)

// AgentSession is the Rust AgentSession enum; ID is empty for Fresh.
type AgentSession struct {
	Kind SessionKind
	ID   string
}

// CanResume reports whether the provider's conversations can be resumed by id.
func CanResume(providerID string) bool { return isBuiltinID(providerID) }

// LaunchSpec is what to spawn: the full argv plus extra environment.
type LaunchSpec struct {
	Argv []string
	Env  [][2]string
}

var builtinIDs = []string{"cursor", "claude", "codex", "opencode"}

func isBuiltinID(id string) bool {
	for _, b := range builtinIDs {
		if b == id {
			return true
		}
	}
	return false
}

// DefaultProviders are the built-in Cursor CLI, Claude, Codex and OpenCode.
func DefaultProviders() []Provider {
	programs := map[string]string{"cursor": "cursor-agent", "claude": "claude", "codex": "codex", "opencode": "opencode"}
	out := make([]Provider, 0, len(builtinIDs))
	for _, id := range builtinIDs {
		out = append(out, Provider{ID: id, Command: []string{programs[id]}, ACP: defaultACP(id), Source: SourceBuiltin})
	}
	return out
}

// RejectUnpinnedACP errors when any ACP argv element looks like an unpinned package spec.
func RejectUnpinnedACP(acp []string) error {
	for _, arg := range acp {
		if looksUnpinnedPackage(arg) {
			return fmt.Errorf("ACP argv must pin a version (found %s)", arg)
		}
	}
	return nil
}

func looksUnpinnedPackage(arg string) bool {
	if strings.HasSuffix(arg, "@latest") {
		return true
	}
	name, version, ok := splitNpmSpec(arg)
	if !ok || name == "" {
		return false
	}
	return version == "" || version == "latest" || version == "*" ||
		strings.HasPrefix(version, "^") || strings.HasPrefix(version, "~") ||
		strings.HasPrefix(version, ">") || strings.HasPrefix(version, "<") ||
		strings.Contains(version, " - ") || strings.Contains(version, "||")
}

func splitNpmSpec(arg string) (string, string, bool) {
	if rest, ok := strings.CutPrefix(arg, "@"); ok {
		slash := strings.IndexByte(rest, '/')
		if slash < 0 {
			return "", "", false
		}
		after := rest[slash+1:]
		if at := strings.IndexByte(after, '@'); at >= 0 {
			return arg[:slash+2+at], after[at+1:], true
		}
		return arg, "", true
	}
	if at := strings.IndexByte(arg, '@'); at >= 0 {
		return arg[:at], arg[at+1:], true
	}
	// A bare name only counts as a package when it has a slash.
	if strings.Contains(arg, "/") {
		return arg, "", true
	}
	return "", "", false
}

// DisplayName is what people call the provider; unknown ids are shown as is.
func DisplayName(providerID string) string {
	switch providerID {
	case "cursor":
		return "Cursor CLI"
	case "claude":
		return "Claude Code"
	case "codex":
		return "Codex"
	case "opencode":
		return "OpenCode"
	}
	return providerID
}

// Load reads providers from path. An empty path or a missing file gives the defaults; file
// entries overlay the defaults by id and unknown ids append.
func Load(path string) ([]Provider, error) {
	if path == "" {
		return DefaultProviders(), nil
	}
	text, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return DefaultProviders(), nil
	}
	if err != nil {
		return nil, agentErr(fmt.Sprintf("cannot read %s: %v", path, err))
	}
	file, err := Parse(string(text))
	if err != nil {
		return nil, agentErr(fmt.Sprintf("invalid %s: %v", path, err))
	}
	return mergeDefaults(file), nil
}

func mergeDefaults(file []Provider) []Provider {
	byID := map[string]Provider{}
	order := append([]string{}, builtinIDs...)
	for _, p := range DefaultProviders() {
		byID[p.ID] = p
	}
	for _, e := range file {
		if _, ok := byID[e.ID]; !ok {
			order = append(order, e.ID)
		}
		byID[e.ID] = e
	}
	out := make([]Provider, 0, len(order))
	for _, id := range order {
		if p, ok := byID[id]; ok {
			out = append(out, p)
			delete(byID, id)
		}
	}
	return out
}

// Save persists providers that differ from the pure defaults or have a non-builtin source.
func Save(path string, providers []Provider) error {
	defaults := map[string]Provider{}
	for _, p := range DefaultProviders() {
		defaults[p.ID] = p
	}
	var b bytes.Buffer
	b.WriteString("{")
	n := 0
	for _, p := range providers {
		d, known := defaults[p.ID]
		worth := !p.isBuiltinSource() || !known ||
			!equalArgv(d.Command, p.Command) || !equalArgv(d.ACP, p.ACP) || p.hasMeta()
		if !worth {
			continue
		}
		if n > 0 {
			b.WriteString(",")
		}
		n++
		b.WriteString(jsonText(p.ID) + ":" + jsonText(p.wire(false)))
	}
	b.WriteString("}")
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, b.Bytes(), "", "  "); err != nil {
		return agentErr(fmt.Sprintf("could not encode agents.json: %v", err))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return platform.IOErr(fmt.Sprintf("could not create %s: %v", filepath.Dir(path), err))
	}
	if err := os.WriteFile(path, append(pretty.Bytes(), '\n'), 0o644); err != nil {
		return platform.IOErr(fmt.Sprintf("could not write %s: %v", path, err))
	}
	return nil
}

func equalArgv(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Upsert adds or replaces a provider entry in agents.json.
func Upsert(path string, entry Provider) (Provider, error) {
	if len(entry.ACP) == 0 || entry.ACP[0] == "" {
		return Provider{}, platform.BadReq("acp must be a non-empty argv")
	}
	if err := RejectUnpinnedACP(entry.ACP); err != nil {
		return Provider{}, platform.BadReq(err.Error())
	}
	providers := DefaultProviders()
	if exists(path) {
		var err error
		if providers, err = Load(path); err != nil {
			return Provider{}, err
		}
	}
	found := false
	for i := range providers {
		if providers[i].ID == entry.ID {
			providers[i], found = entry, true
			break
		}
	}
	if !found {
		providers = append(providers, entry)
	}
	if err := Save(path, providers); err != nil {
		return Provider{}, err
	}
	return entry, nil
}

// UpsertLocal adds or replaces a local ACP agent in agents.json.
func UpsertLocal(path, id, displayName string, acp []string) (Provider, error) {
	if err := validateUserID(id); err != nil {
		return Provider{}, err
	}
	first := ""
	if len(acp) > 0 {
		first = acp[0]
	}
	return Upsert(path, Provider{ID: id, Command: []string{first}, ACP: acp, DisplayName: displayName, Source: SourceLocal})
}

// RemoveUser removes a user-added agent. Built-in ids are always rejected.
func RemoveUser(path, id string) error {
	if isBuiltinID(id) {
		return platform.BadReq(fmt.Sprintf("cannot remove built-in assistant %s", id))
	}
	if !exists(path) {
		return platform.BadReq(fmt.Sprintf("unknown assistant %s", id))
	}
	providers, err := Load(path)
	if err != nil {
		return err
	}
	next := providers[:0:0]
	for _, p := range providers {
		if p.ID != id {
			next = append(next, p)
		}
	}
	if len(next) == len(providers) {
		return platform.BadReq(fmt.Sprintf("unknown assistant %s", id))
	}
	return Save(path, next)
}

func validateUserID(id string) error {
	ok := id != "" && id[0] >= 'a' && id[0] <= 'z'
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			ok = false
		}
	}
	if !ok {
		return platform.BadReq("id must be lowercase letters, digits, and hyphens, starting with a letter")
	}
	if isBuiltinID(id) {
		return platform.BadReq(fmt.Sprintf("%s is a built-in assistant id; pick another", id))
	}
	return nil
}

// ACPOverrides is the explicit acp arrays in agents.json. Built-in defaults are not overrides.
func ACPOverrides(path string) (AgentACPOverrides, error) {
	overrides := AgentACPOverrides{}
	if path == "" {
		return overrides, nil
	}
	text, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return overrides, nil
	}
	if err != nil {
		return nil, agentErr(fmt.Sprintf("cannot read %s: %v", path, err))
	}
	var value any
	if err := json.Unmarshal(text, &value); err != nil {
		return nil, agentErr(fmt.Sprintf("invalid %s: %v", path, err))
	}
	entries, ok := value.(map[string]any)
	if !ok {
		return overrides, nil
	}
	for id, entry := range entries {
		fields, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		acp, ok := fields["acp"]
		if !ok {
			continue
		}
		list, err := argv(id, acp)
		if err != nil {
			return nil, agentErr(fmt.Sprintf("invalid %s: %v", path, err))
		}
		overrides.Insert(id, list)
	}
	return overrides, nil
}

type kv struct {
	key string
	raw json.RawMessage
}

// orderedObject decodes a JSON object keeping its key order (serde_json preserve_order).
func orderedObject(data []byte) ([]kv, bool, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return nil, false, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		// Still reject trailing garbage / invalid JSON like serde would.
		var v any
		if err := json.Unmarshal(data, &v); err != nil {
			return nil, false, err
		}
		return nil, false, nil
	}
	var out []kv
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, false, err
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, false, err
		}
		out = append(out, kv{tok.(string), raw})
	}
	if _, err := dec.Token(); err != nil {
		return nil, false, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, false, errors.New("trailing characters")
	}
	return out, true, nil
}

// Parse reads the agents.json registry. Each value is the command array (legacy shape) or
// { "command"?: [...], "acp"?: [...], ...metadata }; an omitted acp falls back to the
// built-in ACP command for a known id.
func Parse(text string) ([]Provider, error) {
	entries, isObj, err := orderedObject([]byte(text))
	if err != nil {
		return nil, err
	}
	if !isObj {
		return nil, errors.New("expected a JSON object mapping provider id to command array")
	}
	var providers []Provider
	for _, e := range entries {
		id := e.key
		if id == "" || strings.IndexFunc(id, unicode.IsControl) >= 0 {
			return nil, fmt.Errorf("invalid provider id %q", id)
		}
		var value any
		if err := json.Unmarshal(e.raw, &value); err != nil {
			return nil, err
		}
		p := Provider{ID: id, Source: SourceBuiltin}
		var command, acp []string
		var hasCommand, hasACP bool
		switch v := value.(type) {
		case []any:
			if command, err = argv(id, v); err != nil {
				return nil, err
			}
			hasCommand = true
		case map[string]any:
			if c, ok := v["command"]; ok {
				if command, err = argv(id, c); err != nil {
					return nil, err
				}
				hasCommand = true
			}
			if a, ok := v["acp"]; ok {
				if acp, err = argv(id, a); err != nil {
					return nil, err
				}
				hasACP = true
			}
			if err := parseMeta(v, &p); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("provider %q: command must be an array of strings or an object", id)
		}
		if !hasACP {
			acp = defaultACP(id)
		}
		if !hasCommand {
			command = nil
			for _, d := range DefaultProviders() {
				if d.ID == id {
					command = d.Command
				}
			}
			if command == nil {
				command = []string{}
				if len(acp) > 0 {
					command = []string{acp[0]}
				}
			}
		}
		if len(command) == 0 || command[0] == "" {
			return nil, fmt.Errorf("provider %q: command must not be empty", id)
		}
		p.Command, p.ACP = command, acp
		providers = append(providers, p)
	}
	return providers, nil
}

func parseMeta(fields map[string]any, p *Provider) error {
	str := func(key string, dst *string) error {
		v, ok := fields[key]
		if !ok {
			return nil
		}
		s, ok := v.(string)
		if !ok {
			return fmt.Errorf("%s must be a string", key)
		}
		*dst = s
		return nil
	}
	for key, dst := range map[string]*string{
		"displayName": &p.DisplayName, "registryId": &p.RegistryID, "version": &p.Version,
		"license": &p.License, "licenseUrl": &p.LicenseURL, "repository": &p.Repository,
		"acceptedLicenseAt": &p.AcceptedLicenseAt,
	} {
		if err := str(key, dst); err != nil {
			return err
		}
	}
	var source *string
	if s, ok := fields["source"].(string); ok {
		source = &s
	}
	src, err := parseSource(source)
	if err != nil {
		return err
	}
	p.Source = src
	return nil
}

func argv(id string, value any) ([]string, error) {
	list, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("provider %q: command must be an array of strings", id)
	}
	out := make([]string, 0, len(list))
	for _, a := range list {
		s, ok := a.(string)
		if !ok {
			return nil, fmt.Errorf("provider %q: command must be an array of strings", id)
		}
		out = append(out, s)
	}
	return out, nil
}

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func opencodePlugin(exe string) string {
	return `// Written by orso on every launch. Reports turn end to the daemon.
import { execFile } from "node:child_process"

const exe = ` + jsonText(exe) + `

export default {
  id: "orso.turn-end",
  setup: async (ctx: any) => {
    const stop = new AbortController()
    void (async () => {
      for await (const e of ctx.event.subscribe(undefined, { signal: stop.signal })) {
        const id = e?.data?.sessionID
        if (typeof id !== "string") continue
        if (e.type.startsWith("session.execution.") && e.type !== "session.execution.started") {
          const child = execFile(exe, ["hook", "turn-end"], () => {})
          child.stdin?.end(JSON.stringify({ session_id: id }))
        }
      }
    })().catch(() => {})
    return () => stop.abort()
  },
}
`
}

// AgentGuide is everything a guided agent is told: OrsoGuide then GitGuide.
func AgentGuide() string { return OrsoGuide + "\n\n" + GitGuide }

// GetsGitGuide reports whether the provider receives AgentGuide (and so may start on main).
func GetsGitGuide(providerID string) bool { return isBuiltinID(providerID) }

// CursorRulePath is where WriteCursorRule puts AgentGuide, relative to the project.
const CursorRulePath = ".cursor/rules/orso-changes.mdc"

// WriteCursorRule writes the guide as an always-applied Cursor rule and lists it in
// .git/info/exclude so it never lands in a commit.
func WriteCursorRule(projectDir string) error {
	rule := filepath.Join(projectDir, CursorRulePath)
	if err := os.MkdirAll(filepath.Dir(rule), 0o755); err != nil {
		return err
	}
	body := "---\ndescription: How to work in this app: changes, checks, and syncing\nalwaysApply: true\n---\n" + AgentGuide() + "\n"
	if err := os.WriteFile(rule, []byte(body), 0o644); err != nil {
		return err
	}
	git := filepath.Join(projectDir, ".git")
	if !isDir(git) {
		return nil
	}
	info := filepath.Join(git, "info")
	if err := os.MkdirAll(info, 0o755); err != nil {
		return err
	}
	exclude := filepath.Join(info, "exclude")
	line := "/" + CursorRulePath
	raw, err := os.ReadFile(exclude)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	current := string(raw)
	for _, l := range strings.Split(current, "\n") {
		if strings.TrimSpace(l) == line {
			return nil
		}
	}
	sep := ""
	if current != "" && !strings.HasSuffix(current, "\n") {
		sep = "\n"
	}
	return os.WriteFile(exclude, []byte(current+sep+line+"\n"), 0o644)
}

type hookCmd struct {
	Type    string `json:"type"`
	Command string `json:"command"`
}

// LaunchSpecFor resolves the argv/env for launching provider, injecting its turn-end hook.
// hookExe is the daemon executable (<exe> hook turn-end). For OpenCode this writes the plugin
// and permission config under {stateDir}/{projectID}/opencode on every call.
func LaunchSpecFor(p Provider, hookExe string, autoApprove bool, stateDir, projectID string, session AgentSession) LaunchSpec {
	argv := append([]string{}, p.Command...)
	var env [][2]string
	switch p.ID {
	case "cursor":
		if session.Kind != SessionFresh {
			argv = append(argv, "--resume", session.ID)
		}
		if autoApprove {
			argv = append(argv, "--force", "--trust")
		}
	case "claude":
		settings := map[string]any{"hooks": map[string]any{"Stop": []any{map[string]any{
			"hooks": []hookCmd{{Type: "command", Command: shQuote(hookExe) + " hook turn-end"}},
		}}}}
		argv = append(argv, "--settings", jsonText(settings), "--append-system-prompt", AgentGuide())
		switch session.Kind {
		case SessionAssign:
			argv = append(argv, "--session-id", session.ID)
		case SessionResume:
			argv = append(argv, "--resume", session.ID)
		}
		if autoApprove {
			argv = append(argv, "--dangerously-skip-permissions")
		}
	case "codex":
		// `codex resume [OPTIONS] <id>`: the subcommand right after the base argv.
		if session.Kind == SessionResume {
			argv = append(argv, "resume")
		}
		argv = append(argv, "-c", `notify=[`+jsonText(hookExe)+`,"hook","turn-end"]`)
		// A JSON string is a valid TOML basic string, which is what `-c` parses.
		argv = append(argv, "-c", "developer_instructions="+jsonText(AgentGuide()))
		if autoApprove {
			argv = append(argv, "--dangerously-bypass-approvals-and-sandbox")
		}
		if session.Kind == SessionResume {
			argv = append(argv, session.ID)
		}
	case "opencode":
		if session.Kind == SessionResume {
			argv = append(argv, "--session", session.ID)
		}
		dir := filepath.Join(stateDir, projectID, "opencode")
		if err := writeOpencodeConfig(dir, hookExe, autoApprove); err != nil {
			fmt.Fprintf(os.Stderr, "orso: opencode turn-end hook unavailable; checkpoints disabled (%v)\n", err)
		} else {
			env = append(env, [2]string{"OPENCODE_CONFIG_DIR", dir})
		}
	}
	return LaunchSpec{Argv: argv, Env: env}
}

// HeadlessSpec resolves the argv/env for running provider once, non-interactively, on prompt.
// Always auto-approves; no turn-end hook. model is the CLI's own model id ("" for none).
// Codex and OpenCode only resume (Assign is Fresh). Unknown providers ignore model and get
// the prompt appended last.
func HeadlessSpec(p Provider, prompt, stateDir, projectID string, session AgentSession, model string) LaunchSpec {
	// The CLIs would parse a leading `-` as an option.
	if strings.HasPrefix(prompt, "-") {
		prompt = " " + prompt
	}
	argv := append([]string{}, p.Command...)
	var env [][2]string
	switch p.ID {
	case "cursor":
		if session.Kind != SessionFresh {
			argv = append(argv, "--resume", session.ID)
		}
		argv = append(argv, "-p", "--force", "--output-format", "stream-json")
		if model != "" {
			argv = append(argv, "--model", model)
		}
		argv = append(argv, prompt)
	case "claude":
		argv = append(argv, "-p", prompt, "--output-format", "stream-json", "--verbose",
			"--dangerously-skip-permissions", "--append-system-prompt", AgentGuide())
		switch session.Kind {
		case SessionAssign:
			argv = append(argv, "--session-id", session.ID)
		case SessionResume:
			argv = append(argv, "--resume", session.ID)
		}
		if model != "" {
			argv = append(argv, "--model", model)
		}
	case "codex":
		argv = append(argv, "exec", "--json", "--dangerously-bypass-approvals-and-sandbox", "-c",
			"developer_instructions="+jsonText(AgentGuide()))
		if model != "" {
			argv = append(argv, "-m", model)
		}
		// `codex exec [OPTIONS] resume <id> <prompt>`: options must precede `resume`.
		if session.Kind == SessionResume {
			argv = append(argv, "resume", session.ID)
		}
		argv = append(argv, prompt)
	case "opencode":
		argv = append(argv, "run", "--format", "json", "--thinking")
		if model != "" {
			argv = append(argv, "-m", model)
		}
		if session.Kind == SessionResume {
			argv = append(argv, "-s", session.ID)
		}
		argv = append(argv, prompt)
		dir := filepath.Join(stateDir, projectID, "opencode-headless")
		err := os.MkdirAll(dir, 0o755)
		if err == nil {
			err = writeOpencodeJSON(dir, true)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "orso: opencode headless config unavailable (%v)\n", err)
		} else {
			env = append(env, [2]string{"OPENCODE_CONFIG_DIR", dir})
		}
	default:
		argv = append(argv, prompt)
	}
	return LaunchSpec{Argv: argv, Env: env}
}

func writeOpencodeConfig(dir, exe string, autoApprove bool) error {
	if err := os.MkdirAll(filepath.Join(dir, "plugins"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "plugins", "orso.ts"), []byte(opencodePlugin(exe)), 0o644); err != nil {
		return err
	}
	return writeOpencodeJSON(dir, autoApprove)
}

// writeOpencodeJSON writes opencode.json in dir loading AgentGuide (written next to it) as
// instructions, allowing every permission when allowAll.
func writeOpencodeJSON(dir string, allowAll bool) error {
	guide := filepath.Join(dir, "orso-guide.md")
	if err := os.WriteFile(guide, []byte(AgentGuide()), 0o644); err != nil {
		return err
	}
	config := struct {
		Instructions []string `json:"instructions"`
		Permission   string   `json:"permission,omitempty"`
	}{Instructions: []string{guide}}
	if allowAll {
		config.Permission = "allow"
	}
	return os.WriteFile(filepath.Join(dir, "opencode.json"), []byte(jsonText(config)), 0o644)
}
