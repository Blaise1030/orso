package settings

// The app setup routes (src/settings/http/setup.rs) and the app preferences they keep
// (src/setup_prefs.rs).

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/Blaise1030/orso/wails/assistant"
	"github.com/Blaise1030/orso/wails/platform"
)

// GitHub reports whether a GitHub session is saved (http::github::status user is set).
type GitHub interface {
	SignedIn() bool
}

// Terminal opens Terminal running one of the setup guides' commands (src/terminal run).
type Terminal interface {
	Run(command string) error
}

// Setup serves /api/setup/*.
type Setup struct {
	PrefsDir    string  // app prefs; DefaultPrefsDir() in the daemon
	ProjectsDir string  // reported as projectsDir
	SearchPath  *string // PATH-style dirs to look for git, gh and agents; nil uses DefaultSearchPath
	GitHub      GitHub
	Terminal    Terminal

	// The assistant routes (setup_assistant.go). Agents nil: no providers, an unsupported
	// node, and no runtime/provider/agent routes.
	Agents     *assistant.Agents
	Logins     *assistant.LoginManager
	RuntimeDir string                  // ACP registry cache and installs
	Target     assistant.RuntimeTarget // "" when this machine has no managed downloads
	// Handshake runs ACP initialize + session/new for verify; nil uses assistant.ACPHandshake.
	Handshake func(ctx context.Context, argv []string, dir string, env []string) error
	// RefreshPaths gets the new child PATH after a download or cancel (projects'
	// set_install_path and devservers' set_path); nil skips it.
	RefreshPaths func(path string)

	probes probeCache
}

// DefaultPrefsDir is the parent of the runtime dir (ORSO_RUNTIME_DIR, else the per-user data dir).
func DefaultPrefsDir() string {
	runtimeDir := os.Getenv("ORSO_RUNTIME_DIR")
	if runtimeDir == "" {
		home := os.Getenv("HOME")
		if home == "" {
			home = "."
		}
		switch data := os.Getenv("XDG_DATA_HOME"); {
		case runtime.GOOS == "darwin":
			runtimeDir = filepath.Join(home, "Library/Application Support/orso/runtimes")
		case data != "":
			runtimeDir = filepath.Join(data, "orso/runtimes")
		default:
			runtimeDir = filepath.Join(home, ".local/share/orso/runtimes")
		}
	}
	return filepath.Dir(runtimeDir)
}

// DefaultSearchPath is where agents are looked for when Setup.SearchPath is nil: the login
// shell's PATH (an app opened from the Finder only has launchd's), then the daemon's own.
func DefaultSearchPath() string {
	login, _ := platform.LoginPath()
	own := os.Getenv("PATH")
	if login == "" {
		return own
	}
	return login + string(os.PathListSeparator) + own
}

const (
	dismissFile        = "setup-dismissed"
	assistantOrderFile = "assistant-order.json"
	railOrderFile      = "rail-order.json"
	keybindingsFile    = "keybindings.json"
	toursSeenFile      = "tours-seen.json"
	featuresFile       = "features.json"

	maxOrderLen         = 64
	maxKeybindings      = 100
	maxKeybindingsBytes = 8 * 1024
	maxFeaturesBytes    = 4 * 1024
	unsupportedMac      = "This Mac is not supported by the managed downloads."
)

// Register adds the ported /api/setup routes to mux.
func (s *Setup) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/setup/status", s.status)
	mux.HandleFunc("GET /api/setup/runtimes", s.runtimes)
	mux.HandleFunc("POST /api/setup/dismiss", s.dismiss)
	mux.HandleFunc("PUT /api/setup/assistant-order", s.saveList(assistantOrderFile, "order", "the assistant order", 0))
	mux.HandleFunc("GET /api/setup/rail-order", s.readList(railOrderFile, "order", false))
	mux.HandleFunc("PUT /api/setup/rail-order", s.saveList(railOrderFile, "order", "the tab order", 0))
	mux.HandleFunc("GET /api/setup/features", s.readList(featuresFile, "enabled", true))
	mux.HandleFunc("PUT /api/setup/features", s.saveList(featuresFile, "enabled", "the experimental features", maxFeaturesBytes))
	mux.HandleFunc("GET /api/setup/keybindings", s.keybindings)
	mux.HandleFunc("PUT /api/setup/keybindings", s.saveKeybindings)
	mux.HandleFunc("GET /api/setup/tours", s.readList(toursSeenFile, "seen", true))
	mux.HandleFunc("POST /api/setup/tours", s.markTourSeen)
	mux.HandleFunc("POST /api/setup/terminal", s.runInTerminal)
	if s.Agents != nil {
		s.registerAssistant(mux)
	}
}

// SetupStatus is GET /api/setup/status. Field order is the wire's.
type SetupStatus struct {
	Git            bool             `json:"git"`
	GH             bool             `json:"gh"`
	GitHubSignedIn bool             `json:"githubSignedIn"`
	Node           RuntimeStatus    `json:"node"`
	Providers      []ProviderStatus `json:"providers"`
	ProjectsDir    string           `json:"projectsDir"`
	SetupDismissed bool             `json:"setupDismissed"`
	AssistantOrder *[]string        `json:"assistantOrder"`
}

func (s *Setup) searchPath() string {
	if s.SearchPath != nil {
		return *s.SearchPath
	}
	return DefaultSearchPath()
}

// snapshot is the node runtime and providers; without Agents, an unsupported node and none.
func (s *Setup) snapshot(found func(string) bool) (RuntimeStatus, []ProviderStatus, error) {
	if s.Agents == nil {
		return unsupported(unsupportedMac), []ProviderStatus{}, nil
	}
	providers, err := s.providerStatuses(found)
	return s.nodeStatus(), providers, err
}

func (s *Setup) status(w http.ResponseWriter, r *http.Request) {
	search := s.searchPath()
	found := func(program string) bool { return onPath(program, search) }
	node, providers, err := s.snapshot(found)
	var st *SetupStatus
	if err == nil {
		// "git can run": with managed git, only once it is installed. An installed git keeps
		// running while its update downloads or after the update fails.
		git := found("git") && !isMacOSGitStub(search)
		if s.gitStatus() != nil {
			git = s.managedGitRuns()
		}
		st = &SetupStatus{
			Git:            git,
			GH:             found("gh"),
			GitHubSignedIn: s.GitHub != nil && s.GitHub.SignedIn(),
			Node:           node,
			Providers:      providers,
			ProjectsDir:    s.ProjectsDir,
			SetupDismissed: isFile(filepath.Join(s.PrefsDir, dismissFile)),
			AssistantOrder: s.list(assistantOrderFile),
		}
	}
	platform.Reply(w, http.StatusOK, st, err)
}

func (s *Setup) runtimes(w http.ResponseWriter, r *http.Request) {
	search := s.searchPath()
	node, providers, err := s.snapshot(func(program string) bool { return onPath(program, search) })
	platform.Reply(w, http.StatusOK, map[string]any{"node": node, "git": s.gitStatus(), "providers": providers}, err)
}

// POST /api/setup/dismiss → {dismissed: true}: hides onboarding across relaunches.
func (s *Setup) dismiss(w http.ResponseWriter, r *http.Request) {
	err := os.MkdirAll(s.PrefsDir, 0o755)
	if err == nil {
		err = os.WriteFile(filepath.Join(s.PrefsDir, dismissFile), []byte("1"), 0o644)
	}
	if err != nil {
		err = platform.IOErr(fmt.Sprintf("could not save setup dismissal: %v", err))
	}
	platform.Reply(w, http.StatusOK, map[string]any{"dismissed": true}, err)
}

// list reads a saved list of ids; nil when missing or unreadable.
func (s *Setup) list(file string) *[]string {
	var v []string
	if !s.readJSON(file, &v) || v == nil {
		return nil
	}
	return &v
}

func (s *Setup) readJSON(file string, v any) bool {
	b, err := os.ReadFile(filepath.Join(s.PrefsDir, file))
	return err == nil && json.Unmarshal(b, v) == nil
}

// writeJSON writes to a temp file and renames, so a crash never leaves half a file behind.
func (s *Setup) writeJSON(file string, v any) error {
	if err := os.MkdirAll(s.PrefsDir, 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.PrefsDir, file+".tmp")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.PrefsDir, file))
}

// readList is GET → {key: list}; emptyIsList reads a missing list as [] rather than null.
func (s *Setup) readList(file, key string, emptyIsList bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var out any
		if l := s.list(file); l != nil {
			out = *l
		} else if emptyIsList {
			out = []string{}
		}
		platform.Reply(w, http.StatusOK, map[string]any{key: out}, nil)
	}
}

// body reads the request body, refusing one over max bytes (0: no limit).
func body(r *http.Request, max int, tooBig string) ([]byte, error) {
	reader := io.Reader(r.Body)
	if max > 0 {
		reader = io.LimitReader(r.Body, int64(max)+1)
	}
	b, err := io.ReadAll(reader)
	if err != nil {
		return nil, platform.BadReq(err.Error())
	}
	if max > 0 && len(b) > max {
		return nil, platform.BadReq(tooBig)
	}
	return b, nil
}

// decodeField reads {key: …} into dst (a pointer to a pointer); a missing or null key is refused,
// as serde refuses a missing required field.
func decodeField(b []byte, key string, dst any, shape string) error {
	var raw map[string]json.RawMessage
	err := json.Unmarshal(b, &raw)
	if err == nil {
		v, ok := raw[key]
		if !ok || string(v) == "null" {
			err = fmt.Errorf("missing field `%s`", key)
		} else {
			err = json.Unmarshal(v, dst)
		}
	}
	if err != nil {
		return platform.BadReq(fmt.Sprintf("expected JSON body %s: %v", shape, err))
	}
	return nil
}

// saveList is PUT {key: [ids]} → {key: ids}, repeats dropped.
func (s *Setup) saveList(file, key, what string, max int) http.HandlerFunc {
	tooBig := map[string]string{featuresFile: "the feature list is over 4 KB"}[file]
	shape := fmt.Sprintf("{ %s }", key)
	if file == featuresFile {
		shape = "{ enabled }, a list of ids"
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var ids []string
		b, err := body(r, max, tooBig)
		if err == nil {
			err = decodeField(b, key, &ids, shape)
		}
		if err == nil {
			ids, err = cleanOrder(ids)
		}
		if err == nil {
			if werr := s.writeJSON(file, ids); werr != nil {
				err = platform.IOErr(fmt.Sprintf("could not save %s: %v", what, werr))
			}
		}
		platform.Reply(w, http.StatusOK, map[string]any{key: ids}, err)
	}
}

// cleanOrder drops repeats and refuses anything but a short list of short ids.
func cleanOrder(order []string) ([]string, error) {
	if len(order) > maxOrderLen {
		return nil, platform.BadReq("too many ids in the order")
	}
	seen := map[string]bool{}
	out := []string{}
	for _, id := range order {
		if id == "" || len(id) > maxOrderLen {
			return nil, platform.BadReq("each id must be 1-64 characters")
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, nil
}

// GET /api/setup/keybindings → {overrides}: action id → key string or null; null until saved
// (or when the file isn't such a map).
func (s *Setup) keybindings(w http.ResponseWriter, r *http.Request) {
	var m map[string]*string
	var out any
	if s.readJSON(keybindingsFile, &m) && m != nil {
		out = m
	}
	platform.Reply(w, http.StatusOK, map[string]any{"overrides": out}, nil)
}

// PUT /api/setup/keybindings {overrides} → {overrides}. 400 for anything but a map of key strings
// or null, over 100 entries, or a body over 8 KB; the saved file is then left as it was.
func (s *Setup) saveKeybindings(w http.ResponseWriter, r *http.Request) {
	var m map[string]*string
	b, err := body(r, maxKeybindingsBytes, "keybindings are over 8 KB")
	if err == nil {
		err = decodeField(b, "overrides", &m, "{ overrides }, a map of action id to a key string or null")
	}
	if err == nil && len(m) > maxKeybindings {
		err = platform.BadReq("too many keybindings")
	}
	if err == nil {
		if werr := s.writeJSON(keybindingsFile, m); werr != nil {
			err = platform.IOErr(fmt.Sprintf("could not save the keybindings: %v", werr))
		}
	}
	platform.Reply(w, http.StatusOK, map[string]any{"overrides": m}, err)
}

// POST /api/setup/tours {tour, seen?} → {seen}: mark one first-run tour as seen, or with `seen: false` as not seen, so it shows again.
func (s *Setup) markTourSeen(w http.ResponseWriter, r *http.Request) {
	var tour string
	var seen []string
	var mark struct {
		Seen *bool `json:"seen"`
	}
	b, err := body(r, 0, "")
	if err == nil {
		err = decodeField(b, "tour", &tour, "{ tour }")
	}
	if err == nil {
		if jerr := json.Unmarshal(b, &mark); jerr != nil {
			err = platform.BadReq(fmt.Sprintf("expected JSON body { tour, seen }: %v", jerr))
		}
	}
	if err == nil {
		if l := s.list(toursSeenFile); l != nil {
			seen = *l
		}
		seen, err = cleanOrder(append(seen, tour))
	}
	if err == nil && mark.Seen != nil && !*mark.Seen {
		seen = slices.DeleteFunc(seen, func(id string) bool { return id == tour })
	}
	if err == nil {
		if werr := s.writeJSON(toursSeenFile, seen); werr != nil {
			err = platform.IOErr(fmt.Sprintf("could not save the tours seen: %v", werr))
		}
	}
	platform.Reply(w, http.StatusOK, map[string]any{"seen": seen}, err)
}

// POST /api/setup/terminal {command} → {opened: true}.
func (s *Setup) runInTerminal(w http.ResponseWriter, r *http.Request) {
	var command string
	b, err := body(r, 0, "")
	if err == nil {
		err = decodeField(b, "command", &command, "{ command }")
	}
	if err == nil && s.Terminal == nil {
		// shortcut: wails/terminal isn't wired; this answers like the Rust daemon off macOS.
		err = platform.BadReq("Opening Terminal only works on a Mac. Copy the command into your terminal instead.").WithStatus(501)
	}
	if err == nil {
		err = s.Terminal.Run(command)
	}
	platform.Reply(w, http.StatusOK, map[string]any{"opened": true}, err)
}

// onPath reports whether program is an executable file: as given when it contains a "/", else
// in one of the PATH-style search directories.
func onPath(program, search string) bool {
	if strings.Contains(program, "/") {
		return isExecutable(program)
	}
	for _, dir := range filepath.SplitList(search) {
		if isExecutable(filepath.Join(dir, program)) {
			return true
		}
	}
	return false
}

func isExecutable(path string) bool {
	meta, err := os.Stat(path)
	return err == nil && meta.Mode().IsRegular() && meta.Mode().Perm()&0o111 != 0
}

func isFile(path string) bool {
	meta, err := os.Stat(path)
	return err == nil && meta.Mode().IsRegular()
}

// isMacOSGitStub: macOS ships /usr/bin/git even without git; it only offers to install the
// Command Line Tools, and is real once those or Xcode are installed.
func isMacOSGitStub(search string) bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	first := ""
	for _, dir := range filepath.SplitList(search) {
		if p := filepath.Join(dir, "git"); isExecutable(p) {
			first = p
			break
		}
	}
	return first == "/usr/bin/git" &&
		!isExecutable("/Library/Developer/CommandLineTools/usr/bin/git") &&
		!isExecutable("/Applications/Xcode.app/Contents/Developer/usr/bin/git")
}
