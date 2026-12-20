package changes

// Built, immutable previews of the three sides of a conflict (src/changes/conflict_preview.rs).
// Each built side is served at the root of an origin of its own, so it builds with base "/"
// like the live site. The app frames them cross-origin and without scripts, so it asks
// HasPage whether a page exists instead of reading the frame.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

// buildTimeout is how long one side's preview build may run.
const buildTimeout = 90 * time.Second

// Source is one side of a conflict preview.
type Source string

const (
	SourceYours  Source = "yours"
	SourceLatest Source = "latest"
	SourceResult Source = "result"
)

// ParseSource reads a wire source name.
func ParseSource(s string) (Source, bool) {
	switch Source(s) {
	case SourceYours, SourceLatest, SourceResult:
		return Source(s), true
	}
	return "", false
}

// PreviewState is one side's preview: ready (served at port, first-load token), unavailable
// (reason) or invalid (the revision's build is broken).
type PreviewState struct {
	Status string // "ready", "unavailable" or "invalid"
	Port   int
	Token  *string
	Reason string
	Errors string
}

func (p PreviewState) MarshalJSON() ([]byte, error) {
	switch p.Status {
	case "ready":
		return json.Marshal(map[string]any{"status": p.Status, "port": p.Port, "token": p.Token})
	case "invalid":
		return json.Marshal(map[string]any{"status": p.Status, "errors": p.Errors})
	}
	return json.Marshal(map[string]any{"status": "unavailable", "reason": p.Reason})
}

func unavailablePreview(reason string) PreviewState {
	return PreviewState{Status: "unavailable", Reason: reason}
}

// BuildFailure is a snapshot build that did not produce a site. Invalid: the revision itself
// is broken (its errors are shown); otherwise the preview is merely unavailable.
type BuildFailure struct {
	Invalid bool
	Message string
}

func (e *BuildFailure) Error() string { return e.Message }

// SnapshotBuilder builds revision of repo and leaves the built site at out
// (src/preview/snapshot_build.rs build). A *BuildFailure says why it could not; any other error
// means unavailable.
type SnapshotBuilder func(repo, revision, out string, timeout time.Duration) error

// OriginOpener serves handler at the root of an origin of its own (src/preview OriginServer):
// its port, that origin's first-load token (nil without auth) and how to close it.
type OriginOpener func(handler http.Handler) (port int, token *string, close func(), err error)

type snapshot struct {
	revision string
	state    PreviewState
	dir      string // the built site; "" when there is none
	close    func()
}

type previewKey struct {
	session string
	source  Source
}

// ConflictPreviews builds and serves conflict previews under Base.
type ConflictPreviews struct {
	Base  string
	Build SnapshotBuilder
	Open  OriginOpener

	mu      sync.Mutex
	entries map[previewKey]*snapshot

	// Work turned away while managed git downloads, run again when it is ready. waitMu is
	// taken inside mu, never the other way round.
	waitMu        sync.Mutex
	waitingBuilds map[previewKey]waitingBuild
	waitingPrunes []string
	swept         []string // the folders Startup removed, whose worktree entries waitingPrunes drop
	gitWait       platform.GitWaitLog
}

// waitingBuild is a side to build once git is ready.
type waitingBuild struct{ projectDir, revision string }

// NewConflictPreviews builds under base (the daemon's state folder).
func NewConflictPreviews(base string, build SnapshotBuilder, open OriginOpener) *ConflictPreviews {
	return &ConflictPreviews{Base: base, Build: build, Open: open}
}

// Startup runs at daemon start, before any conflict session: removes every built side a
// previous run left, plus legacy temp-dir builds, then the checkouts' entries for those
// worktrees. While managed git downloads the prunes wait for it (RerunWhenGitReady).
func (m *ConflictPreviews) Startup(repos []string) {
	swept := leftovers(m.Base, os.TempDir())
	unpruned := sweep(swept, repos)
	if len(unpruned) == 0 {
		return
	}
	m.gitWait.Note("Pruning conflict preview worktrees")
	m.waitMu.Lock()
	m.swept = swept
	m.waitMu.Unlock()
	m.addPrunes(unpruned)
	// Git may have become ready while this ran, before the prunes were recorded.
	if platform.GitIsReady() == nil {
		m.gitReady()
	}
}

func (m *ConflictPreviews) addPrunes(repos []string) {
	m.waitMu.Lock()
	defer m.waitMu.Unlock()
	for _, repo := range repos {
		if !slices.Contains(m.waitingPrunes, repo) {
			m.waitingPrunes = append(m.waitingPrunes, repo)
		}
	}
}

// RerunWhenGitReady runs the builds and prunes turned away while git downloaded, each time
// platform.GitReady is published. Started once, from `server`.
func (m *ConflictPreviews) RerunWhenGitReady(events *platform.EventBus) *platform.ReadyTask {
	return platform.WhenGitReady(events, m.gitReady)
}

// gitReady: git is ready, so prune and build what waited for it.
func (m *ConflictPreviews) gitReady() {
	m.waitMu.Lock()
	prunes, swept := m.waitingPrunes, m.swept
	m.waitingPrunes = nil
	m.waitMu.Unlock()
	// Under mu, so no side is building: a build's worktree under Base is never removed mid-build.
	m.mu.Lock()
	left := removeWorktrees(prunes, swept)
	m.mu.Unlock()
	m.addPrunes(left)
	m.waitMu.Lock()
	keys := make([]previewKey, 0, len(m.waitingBuilds))
	for key := range m.waitingBuilds {
		keys = append(keys, key)
	}
	m.waitMu.Unlock()
	// Every change to the waiting sides happens under mu, so a side is built only if it still
	// waits: not removed, and not built since at a newer revision.
	for _, key := range keys {
		m.mu.Lock()
		m.waitMu.Lock()
		build, ok := m.waitingBuilds[key]
		delete(m.waitingBuilds, key)
		m.waitMu.Unlock()
		if ok {
			m.prepareLocked(build.projectDir, key.session, key.source, build.revision)
		}
		m.mu.Unlock()
	}
}

// forgetWaiting forgets the sides waiting for git that keep turns down. Called with mu held.
func (m *ConflictPreviews) forgetWaiting(keep func(previewKey) bool) {
	m.waitMu.Lock()
	defer m.waitMu.Unlock()
	for key := range m.waitingBuilds {
		if !keep(key) {
			delete(m.waitingBuilds, key)
		}
	}
}

// Prepare builds revision for (session, source) unless it is already built, and opens its origin.
func (m *ConflictPreviews) Prepare(projectDir, session string, source Source, revision string) PreviewState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.prepareLocked(projectDir, session, source, revision)
}

// prepareLocked is Prepare with mu held.
func (m *ConflictPreviews) prepareLocked(projectDir, session string, source Source, revision string) PreviewState {
	key := previewKey{session, source}
	if m.entries == nil {
		m.entries = map[previewKey]*snapshot{}
	}
	if old := m.entries[key]; old != nil {
		if old.revision == revision {
			return old.state
		}
		removeSnapshot(old)
		delete(m.entries, key)
	}
	m.waitMu.Lock()
	delete(m.waitingBuilds, key)
	m.waitMu.Unlock()
	path := filepath.Join(m.Base, randomHex(8))
	snap := &snapshot{revision: revision}
	var err error
	if m.Build == nil {
		err = errors.New("previews are not available in this build")
	} else {
		err = m.Build(projectDir, revision, path, buildTimeout)
	}
	if platform.IsGitNotReady(err) {
		// Not a failed side: nothing is cached, and it builds when git is ready.
		m.gitWait.Note("Building conflict previews")
		m.waitMu.Lock()
		if m.waitingBuilds == nil {
			m.waitingBuilds = map[previewKey]waitingBuild{}
		}
		m.waitingBuilds[key] = waitingBuild{projectDir, revision}
		m.waitMu.Unlock()
		return unavailablePreview("Downloading Git…")
	}
	var failure *BuildFailure
	switch {
	case err == nil && m.Open == nil:
		snap.state = unavailablePreview("Couldn't open a preview port: no origin server")
	case err == nil:
		port, token, closeFn, openErr := m.Open(snapshotHandler(path))
		if openErr != nil {
			snap.state = unavailablePreview("Couldn't open a preview port: " + openErr.Error())
		} else {
			snap.state = PreviewState{Status: "ready", Port: port, Token: token}
			snap.close = closeFn
		}
	case errors.As(err, &failure) && failure.Invalid:
		snap.state = PreviewState{Status: "invalid", Errors: failure.Message}
	default:
		snap.state = unavailablePreview(err.Error())
	}
	if _, statErr := os.Stat(path); statErr == nil {
		snap.dir = path
	}
	m.entries[key] = snap
	return snap.state
}

// RemoveSession drops every side of a session, closing its origins and deleting its builds.
func (m *ConflictPreviews) RemoveSession(id string) {
	for _, s := range []Source{SourceYours, SourceLatest, SourceResult} {
		m.RemoveSource(id, s)
	}
}

// RemoveSource drops one side.
func (m *ConflictPreviews) RemoveSource(id string, source Source) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := previewKey{id, source}
	m.forgetWaiting(func(k previewKey) bool { return k != key })
	if old := m.entries[key]; old != nil {
		removeSnapshot(old)
		delete(m.entries, key)
	}
}

// Prune drops the sides of every session not in active.
func (m *ConflictPreviews) Prune(active []string) {
	keep := map[string]bool{}
	for _, id := range active {
		keep[id] = true
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.forgetWaiting(func(k previewKey) bool { return keep[k.session] })
	for key, old := range m.entries {
		if !keep[key.session] {
			removeSnapshot(old)
			delete(m.entries, key)
		}
	}
}

// Shutdown drops every side.
func (m *ConflictPreviews) Shutdown() { m.Prune(nil) }

// IsInvalid: the side was built and its build is broken.
func (m *ConflictPreviews) IsInvalid(id string, source Source) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.entries[previewKey{id, source}]
	return s != nil && s.state.Status == "invalid"
}

func (m *ConflictPreviews) readyDir(id string, source Source) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.entries[previewKey{id, source}]
	if s == nil || s.state.Status != "ready" || s.dir == "" {
		return "", false
	}
	return s.dir, true
}

// Serve writes one file of a built side, as its origin would.
func (m *ConflictPreviews) Serve(w http.ResponseWriter, session string, source Source, rest, section string) error {
	m.mu.Lock()
	s := m.entries[previewKey{session, source}]
	m.mu.Unlock()
	if s == nil {
		return platform.Enoent("preview not prepared")
	}
	dir, ready := m.readyDir(session, source)
	if !ready {
		return platform.Enoent("preview unavailable")
	}
	return serveDir(w, dir, rest, section)
}

// HasPage: whether the built side has a page at route (what its origin would answer 200).
func (m *ConflictPreviews) HasPage(session string, source Source, route string) bool {
	dir, ready := m.readyDir(session, source)
	if !ready {
		return false
	}
	_, _, err := readPage(dir, strings.TrimLeft(route, "/"))
	return err == nil
}

// snapshotHandler serves a built site at dir from the root of its origin.
func snapshotHandler(dir string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimLeft(r.URL.EscapedPath(), "/")
		section := ""
		for _, p := range strings.Split(r.URL.RawQuery, "&") {
			if v, found := strings.CutPrefix(p, "section="); found {
				section = v
				break
			}
		}
		err := serveDir(w, dir, rest, section)
		var e *platform.Error
		if errors.As(err, &e) && e.Code == "ENOENT" && isPageRoute(rest) {
			html := `<!doctype html><html><head><meta charset="utf-8"></head><body>This page is missing from the preview.</body></html>`
			pageResponse(w, "missing.html", []byte(html), http.StatusNotFound)
			return
		}
		if err != nil {
			platform.Reply(w, 0, nil, err)
		}
	})
}

// isPageRoute: the route names a page rather than an asset (a folder, extensionless or HTML).
func isPageRoute(rest string) bool {
	last := rest[strings.LastIndex(rest, "/")+1:]
	return !strings.Contains(last, ".") || strings.HasSuffix(last, ".html")
}

func validSection(s string) bool {
	if s == "" {
		return false
	}
	for _, b := range []byte(s) {
		if !(b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '-') {
			return false
		}
	}
	return true
}

// serveDir writes one file of the built site; HTML pages get the conflict highlight for section.
func serveDir(w http.ResponseWriter, dir, rest, section string) error {
	file, body, err := readPage(dir, rest)
	if err != nil {
		return err
	}
	if filepath.Ext(file) == ".html" && validSection(section) {
		html := string(body)
		if strings.Count(html, fmt.Sprintf(`id="%s"`, section)) == 1 {
			// A band as wide as the preview, so the changed section reads edge to edge even
			// when the site insets it with margins.
			style := fmt.Sprintf(`<style data-conflict-highlight>html{overflow-x:clip!important}section[id="%[1]s"]{position:relative!important}section[id="%[1]s"]::after{content:"";position:absolute;top:-4px;bottom:-4px;left:calc(50%% - 50vw);width:100vw;box-sizing:border-box;border:3px solid #f59e0b;pointer-events:none;z-index:2147483647}</style>`, section)
			body = injectHead(body, style)
		}
	}
	pageResponse(w, file, body, http.StatusOK)
	return nil
}

// injectHead puts snippet before the first </head>, or at the end when there is none.
func injectHead(html []byte, snippet string) []byte {
	text := string(html)
	if at := strings.Index(text, "</head>"); at >= 0 {
		return []byte(text[:at] + snippet + text[at:])
	}
	return append(html, snippet...)
}

// readPage reads the file a preview route names inside dir: a folder or an extensionless
// route means its index.html; ".." and encoded segments are refused.
func readPage(dir, rest string) (string, []byte, error) {
	safe, valid := safeRoute(rest)
	if !valid {
		return "", nil, platform.BadReq("invalid preview path")
	}
	file := filepath.Join(dir, safe)
	if st, err := os.Stat(file); err == nil && st.IsDir() {
		file = filepath.Join(file, "index.html")
	}
	if _, err := os.Stat(file); err != nil && filepath.Ext(file) == "" {
		file = filepath.Join(file, "index.html")
	}
	body, err := os.ReadFile(file)
	if err != nil {
		return "", nil, platform.Enoent("preview page not found")
	}
	return file, body, nil
}

func pageResponse(w http.ResponseWriter, file string, body []byte, status int) {
	types := map[string]string{
		".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8",
		".mjs": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8",
		".svg": "image/svg+xml", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
		".webp": "image/webp", ".woff2": "font/woff2", ".json": "application/json",
	}
	ct, known := types[filepath.Ext(file)]
	if !known {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func safeRoute(rest string) (string, bool) {
	var parts []string
	for _, seg := range strings.Split(rest, "/") {
		if seg == "" {
			continue
		}
		if seg == "." || seg == ".." || strings.ContainsAny(seg, `\%`) {
			return "", false
		}
		parts = append(parts, seg)
	}
	return filepath.Join(parts...), true
}

// StartupSweep removes base (this daemon's conflict previews), tmp/orso-conflict-previews and
// tmp/wb-preview-* folders (where older versions built), then each repo's entries for the
// worktrees in them. Returns the repos it could not clean because git isn't ready yet.
func StartupSweep(base, tmp string, repos []string) []string {
	return sweep(leftovers(base, tmp), repos)
}

// leftovers is the folders StartupSweep removes.
func leftovers(base, tmp string) []string {
	dirs := []string{base, filepath.Join(tmp, "orso-conflict-previews")}
	if entries, err := os.ReadDir(tmp); err == nil {
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "wb-preview-") && e.IsDir() {
				dirs = append(dirs, filepath.Join(tmp, e.Name()))
			}
		}
	}
	return dirs
}

func sweep(dirs, repos []string) []string {
	for _, dir := range dirs {
		_ = os.RemoveAll(dir)
	}
	return removeWorktrees(repos, dirs)
}

// removeWorktrees removes each repo's worktrees under dirs, never the user's own (a bare
// `git worktree prune` would forget those that are offline). Returns the repos left because
// git isn't ready.
func removeWorktrees(repos, dirs []string) []string {
	for done, repo := range repos {
		if err := platform.RemoveWorktreesUnder(repo, dirs...); platform.IsGitNotReady(err) {
			return append([]string(nil), repos[done:]...)
		}
	}
	return nil
}

func removeSnapshot(s *snapshot) {
	if s.close != nil {
		s.close()
	}
	if s.dir != "" {
		_ = os.RemoveAll(s.dir)
	}
}

// LinkNodeModules lets a checkout at dir build with the dependencies installed at installed
// (src/preview/snapshot_build.rs link_node_modules). An existing link is an fs.ErrExist error.
func LinkNodeModules(installed, dir string) error {
	src := filepath.Join(installed, "node_modules")
	if _, err := os.Stat(src); err != nil {
		return nil
	}
	return os.Symlink(src, filepath.Join(dir, "node_modules"))
}
