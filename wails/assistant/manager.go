package assistant

// Port of src/assistant/runtime/manager.rs: download, verify, stage and atomically install
// managed runtimes. One download per runtime at a time.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// RuntimeEventName is the event the HTTP layer forwards on WS /ws/events.
const RuntimeEventName = "setup.runtime"

const (
	versionTimeout        = 30 * time.Second
	progressInterval      = 100 * time.Millisecond
	defaultHeadroom       = 256 * 1024 * 1024
	defaultCleanupAfter   = 7 * 24 * time.Hour
	runtimeEventsCapacity = 256
)

// RuntimeSource is where a runtime came from.
type RuntimeSource string

const (
	SourceManagedRuntime RuntimeSource = "managed"
	SourceSystemRuntime  RuntimeSource = "system"
)

// PhaseKind is the coarse phase the UI shows.
type PhaseKind string

const (
	PhaseNotDownloaded   PhaseKind = "not-downloaded"
	PhaseDownloading     PhaseKind = "downloading"
	PhaseFinishing       PhaseKind = "finishing"
	PhaseReady           PhaseKind = "ready"
	PhaseDownloadError   PhaseKind = "download-error"
	PhaseUpdateAvailable PhaseKind = "update-available"
)

// RuntimePhase is a runtime's public state; nil fields serialize as null like the Rust Options.
type RuntimePhase struct {
	Kind      PhaseKind      `json:"phase"`
	Version   *string        `json:"version"`
	Available *string        `json:"available"`
	Progress  *uint8         `json:"progress"`
	Message   *string        `json:"message"`
	Source    *RuntimeSource `json:"source"`
}

func ptr[T any](v T) *T { return &v }

func PhaseNotDownloadedState() RuntimePhase { return RuntimePhase{Kind: PhaseNotDownloaded} }

func PhaseDownloadingState(progress *uint8, message *string) RuntimePhase {
	return RuntimePhase{Kind: PhaseDownloading, Progress: progress, Message: message}
}

func PhaseFinishingState() RuntimePhase {
	return RuntimePhase{Kind: PhaseFinishing, Progress: ptr(uint8(100))}
}

func PhaseReadyState(version string, source RuntimeSource) RuntimePhase {
	return RuntimePhase{Kind: PhaseReady, Version: &version, Source: &source}
}

func PhaseDownloadErrorState(version *string, message string) RuntimePhase {
	return RuntimePhase{Kind: PhaseDownloadError, Version: version, Message: &message}
}

func PhaseUpdateAvailableState(version, available string) RuntimePhase {
	return RuntimePhase{Kind: PhaseUpdateAvailable, Version: &version, Available: &available, Source: ptr(SourceManagedRuntime)}
}

// InstalledVersion is the installed version, "" when there is none.
func (p RuntimePhase) InstalledVersion() string {
	if p.Version == nil {
		return ""
	}
	return *p.Version
}

func (p RuntimePhase) IsReady() bool { return p.Kind == PhaseReady }

// RuntimeSnapshot is what Snapshot returns: the runtime, its phase (flattened) and sizes.
type RuntimeSnapshot struct {
	Runtime RuntimeID `json:"runtime"`
	RuntimePhase
	DownloadBytes  *uint64 `json:"downloadBytes"`
	InstalledBytes *uint64 `json:"installedBytes"`
}

// RuntimeEvent is one setup.runtime event.
type RuntimeEvent struct {
	Runtime RuntimeID `json:"runtime"`
	RuntimePhase
}

type runtimeSlot struct {
	phase      RuntimePhase
	active     bool
	cancel     *atomic.Bool
	generation uint64
}

// RuntimeManager is the per-store runtime manager. Share it by pointer.
type RuntimeManager struct {
	store         string
	lock          *LockFile
	target        RuntimeTarget
	baseURL       string
	client        *http.Client
	mu            sync.Mutex
	slots         map[RuntimeID]*runtimeSlot
	subsMu        sync.Mutex
	subs          []chan RuntimeEvent
	headroom      uint64
	cleanupAfter  time.Duration
	installLock   sync.Mutex
	adapters      *AdapterInstaller
	diskAvailable *uint64
}

// NewRuntimeManager builds a manager and detects what is already installed under store.
func NewRuntimeManager(store string, lock *LockFile, target RuntimeTarget) *RuntimeManager {
	slots := map[RuntimeID]*runtimeSlot{}
	for _, id := range lock.IDs() {
		phase := PhaseNotDownloadedState()
		if v, ok := latestInstalled(store, id); ok {
			phase = installedPhase(lock, id, v)
		}
		slots[id] = &runtimeSlot{phase: phase}
	}
	return &RuntimeManager{store: store, lock: lock, target: target, client: &http.Client{},
		slots: slots, headroom: defaultHeadroom, cleanupAfter: defaultCleanupAfter,
		adapters: newAdapterInstaller(store, lock)}
}

// RuntimeManagerFromLockPath builds a manager from a lock file on disk.
func RuntimeManagerFromLockPath(store, lockPath string, target RuntimeTarget) (*RuntimeManager, error) {
	lock, err := LoadLock(lockPath)
	if err != nil {
		return nil, err
	}
	return NewRuntimeManager(store, lock, target), nil
}

// WithBaseURL points downloads at a stub server or mirror.
func (m *RuntimeManager) WithBaseURL(u string) *RuntimeManager {
	m.baseURL = strings.TrimRight(u, "/")
	return m
}
func (m *RuntimeManager) WithHeadroom(bytes uint64) *RuntimeManager { m.headroom = bytes; return m }

// WithDiskAvailable overrides the free-space reading (tests).
func (m *RuntimeManager) WithDiskAvailable(bytes uint64) *RuntimeManager {
	m.diskAvailable = &bytes
	return m
}
func (m *RuntimeManager) WithCleanupAfter(age time.Duration) *RuntimeManager {
	m.cleanupAfter = age
	return m
}

func (m *RuntimeManager) Store() string         { return m.store }
func (m *RuntimeManager) Lock() *LockFile       { return m.lock }
func (m *RuntimeManager) Target() RuntimeTarget { return m.target }

// Subscribe returns setup.runtime events; a full subscriber misses new events (like a lagged
// broadcast receiver). cancel stops delivery.
func (m *RuntimeManager) Subscribe() (events <-chan RuntimeEvent, cancel func()) {
	ch := make(chan RuntimeEvent, runtimeEventsCapacity)
	m.subsMu.Lock()
	m.subs = append(m.subs, ch)
	m.subsMu.Unlock()
	return ch, func() {
		m.subsMu.Lock()
		defer m.subsMu.Unlock()
		for i, c := range m.subs {
			if c == ch {
				m.subs = append(m.subs[:i], m.subs[i+1:]...)
				return
			}
		}
	}
}

func (m *RuntimeManager) send(e RuntimeEvent) {
	m.subsMu.Lock()
	defer m.subsMu.Unlock()
	for _, c := range m.subs {
		select {
		case c <- e:
		default:
		}
	}
}

// Snapshots is every runtime in the lock.
func (m *RuntimeManager) Snapshots() []RuntimeSnapshot {
	var out []RuntimeSnapshot
	for _, id := range m.lock.IDs() {
		if s, err := m.Snapshot(id); err == nil {
			out = append(out, s)
		}
	}
	return out
}

// Snapshot is one runtime's phase plus its pinned sizes.
func (m *RuntimeManager) Snapshot(id RuntimeID) (RuntimeSnapshot, error) {
	phase, err := m.Phase(id)
	if err != nil {
		return RuntimeSnapshot{}, err
	}
	s := RuntimeSnapshot{Runtime: id, RuntimePhase: phase}
	if a, err := m.lock.Artifact(id, m.target); err == nil {
		s.DownloadBytes, s.InstalledBytes = a.DownloadBytes, a.InstalledBytes
	}
	return s, nil
}

// Phase is the current phase for one runtime.
func (m *RuntimeManager) Phase(id RuntimeID) (RuntimePhase, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.slots[id]
	if !ok {
		return RuntimePhase{}, errNotFound(fmt.Sprintf("%s is not managed here", id))
	}
	return s.phase, nil
}

// Spec is the install recipe for one runtime on this manager's target.
func (m *RuntimeManager) Spec(id RuntimeID) (*RuntimeSpec, error) {
	return SpecFor(id, m.target, m.lock)
}

func (m *RuntimeManager) AdapterSpec(id RuntimeID) (ACPAdapterSpec, error) {
	return m.adapters.Spec(id)
}
func (m *RuntimeManager) AdapterInstall(id RuntimeID) (*AdapterManifest, bool) {
	return m.adapters.Installed(id)
}
func (m *RuntimeManager) AdapterState(id RuntimeID) AdapterState { return m.adapters.State(id) }
func (m *RuntimeManager) AdapterNeedsNode(id RuntimeID) bool     { return m.adapters.NodeMissing(id) }
func (m *RuntimeManager) EnsureAdapter(id RuntimeID) (*AdapterManifest, error) {
	return m.adapters.Ensure(id)
}
func (m *RuntimeManager) CancelAdapter(id RuntimeID) { m.adapters.Cancel(id) }

// ShutdownAdapters cancels every adapter install and waits up to within for them to stop.
func (m *RuntimeManager) ShutdownAdapters(within time.Duration) { m.adapters.Shutdown(within) }

// Download downloads and installs id. Only one attempt per runtime is allowed.
func (m *RuntimeManager) Download(id RuntimeID) (RuntimeSnapshot, error) {
	spec, err := m.Spec(id)
	if err != nil {
		return RuntimeSnapshot{}, err
	}
	cancel := &atomic.Bool{}
	m.mu.Lock()
	slot, ok := m.slots[id]
	if !ok {
		slot = &runtimeSlot{phase: PhaseNotDownloadedState()}
		m.slots[id] = slot
	}
	if slot.active {
		m.mu.Unlock()
		return RuntimeSnapshot{}, errBusy(id)
	}
	slot.active = true
	slot.generation++
	generation := slot.generation
	slot.cancel = cancel
	previous := slot.phase.Version
	slot.phase = PhaseDownloadingState(ptr(uint8(0)), nil)
	m.mu.Unlock()
	m.emit(id)

	manifest, err := m.installSpec(spec, cancel, generation)
	var phase RuntimePhase
	switch {
	case err == nil:
		phase = PhaseReadyState(manifest.Version, SourceManagedRuntime)
	case KindOf(err) == ErrCanceled:
		phase = PhaseNotDownloadedState()
		if previous != nil {
			phase = installedPhase(m.lock, id, *previous)
		}
	default:
		phase = PhaseDownloadErrorState(previous, err.Error())
	}
	m.mu.Lock()
	if s, ok := m.slots[id]; ok && s.generation == generation {
		s.active, s.cancel, s.phase = false, nil, phase
	}
	m.mu.Unlock()
	m.emit(id)
	if err != nil {
		return RuntimeSnapshot{}, err
	}
	return m.Snapshot(id)
}

// Cancel aborts an in-flight download; the install removes its partial and staging dirs.
func (m *RuntimeManager) Cancel(id RuntimeID) (RuntimePhase, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.slots[id]
	if !ok {
		return RuntimePhase{}, errNotFound(fmt.Sprintf("%s is not managed here", id))
	}
	if s.cancel != nil {
		s.cancel.Store(true)
	}
	return s.phase, nil
}

// Retry removes a failed partial download and tries again.
func (m *RuntimeManager) Retry(id RuntimeID) (RuntimeSnapshot, error) {
	m.mu.Lock()
	active := m.slots[id] != nil && m.slots[id].active
	m.mu.Unlock()
	if active {
		return RuntimeSnapshot{}, errBusy(id)
	}
	spec, err := m.Spec(id)
	if err != nil {
		return RuntimeSnapshot{}, err
	}
	if partial := m.partialPath(spec); exists(partial) {
		if err := os.Remove(partial); err != nil {
			return RuntimeSnapshot{}, ioErr(err)
		}
	}
	return m.Download(id)
}

// Cleanup removes stale staging/replaced dirs and old versions, keeping the current install
// and one previous version for rollback.
func (m *RuntimeManager) Cleanup() error { return m.CleanupExpired(m.cleanupAfter) }

// CleanupExpired is Cleanup with an explicit age threshold.
func (m *RuntimeManager) CleanupExpired(age time.Duration) error {
	if err := os.MkdirAll(m.store, 0o755); err != nil {
		return ioErr(err)
	}
	now := time.Now()
	entries, err := os.ReadDir(m.store)
	if err != nil {
		return ioErr(err)
	}
	for _, e := range entries {
		name := e.Name()
		if (strings.HasPrefix(name, ".staging-") || strings.HasPrefix(name, ".replaced-")) && olderThan(filepath.Join(m.store, name), now, age) {
			_ = os.RemoveAll(filepath.Join(m.store, name))
		}
	}
	downloads := filepath.Join(m.store, ".downloads")
	if entries, err := os.ReadDir(downloads); err == nil {
		for _, e := range entries {
			p := filepath.Join(downloads, e.Name())
			if filepath.Ext(p) == ".partial" && olderThan(p, now, age) {
				_ = os.Remove(p)
			}
		}
	}
	for _, id := range m.lock.IDs() {
		pruneVersions(filepath.Join(m.store, string(id)), age, now)
	}
	return nil
}

func (m *RuntimeManager) emit(id RuntimeID) {
	m.mu.Lock()
	s, ok := m.slots[id]
	var phase RuntimePhase
	if ok {
		phase = s.phase
	}
	m.mu.Unlock()
	if ok {
		m.send(RuntimeEvent{Runtime: id, RuntimePhase: phase})
	}
}

func (m *RuntimeManager) updatePhase(id RuntimeID, generation uint64, phase RuntimePhase) {
	m.mu.Lock()
	s, ok := m.slots[id]
	if !ok || s.generation != generation {
		m.mu.Unlock()
		return
	}
	s.phase = phase
	m.mu.Unlock()
	m.send(RuntimeEvent{Runtime: id, RuntimePhase: phase})
}

func (m *RuntimeManager) installSpec(spec *RuntimeSpec, cancel *atomic.Bool, generation uint64) (*InstallManifest, error) {
	if err := os.MkdirAll(filepath.Join(m.store, ".downloads"), 0o755); err != nil {
		return nil, ioErr(err)
	}
	if err := m.checkDisk(spec); err != nil {
		return nil, err
	}
	archive, err := m.downloadArchive(spec, cancel, generation)
	if err != nil {
		return nil, err
	}
	staging := filepath.Join(m.store, fmt.Sprintf(".staging-%s-%d-%d", spec.ID, os.Getpid(), nonce()))
	manifest, err := m.installArchive(spec, archive, staging, cancel, generation)
	if err != nil {
		_ = os.RemoveAll(staging)
		if KindOf(err) == ErrCanceled {
			_ = os.Remove(archive)
		}
	}
	return manifest, err
}

func checkCancel(cancel *atomic.Bool) error {
	if cancel.Load() {
		return errCanceled
	}
	return nil
}

func (m *RuntimeManager) installArchive(spec *RuntimeSpec, archive, staging string, cancel *atomic.Bool, generation uint64) (*InstallManifest, error) {
	if err := checkCancel(cancel); err != nil {
		return nil, err
	}
	m.updatePhase(spec.ID, generation, PhaseFinishingState())
	manifest, err := spec.Stage(archive, staging)
	if err != nil {
		return nil, err
	}
	if err := checkCancel(cancel); err != nil {
		return nil, err
	}
	version, err := runVersion(spec, staging)
	if err != nil {
		return nil, err
	}
	if VersionCmp(version, spec.Version) != 0 {
		return nil, errVersion(spec.Version, version)
	}
	if err := checkCancel(cancel); err != nil {
		return nil, err
	}
	m.installLock.Lock()
	err = replaceDir(staging, m.installDir(spec), m.store, ".replaced-"+string(spec.ID))
	m.installLock.Unlock()
	if err != nil {
		return nil, err
	}
	_ = os.Remove(archive)
	return manifest, nil
}

func (m *RuntimeManager) checkDisk(spec *RuntimeSpec) error {
	required := m.headroom
	if spec.DownloadBytes != nil {
		required += *spec.DownloadBytes
	}
	if spec.InstalledBytes != nil {
		required += *spec.InstalledBytes
	}
	available := ^uint64(0)
	if m.diskAvailable != nil {
		available = *m.diskAvailable
	} else if v, ok := availableBytes(m.store); ok {
		available = v
	}
	if available < required {
		return errDiskFull(required, available)
	}
	return nil
}

func (m *RuntimeManager) downloadArchive(spec *RuntimeSpec, cancel *atomic.Bool, generation uint64) (string, error) {
	partial := m.partialPath(spec)
	if err := os.MkdirAll(filepath.Dir(partial), 0o755); err != nil {
		return "", ioErr(err)
	}
	var existing uint64
	if info, err := os.Stat(partial); err == nil {
		existing = uint64(info.Size())
	}
	cancelled := func() error { _ = os.Remove(partial); return errCanceled }

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	// Watch the cancel flag so a stalled read is interrupted too.
	go func() {
		t := time.NewTicker(progressInterval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if cancel.Load() {
					stop()
					return
				}
			}
		}
	}()
	url := m.downloadURL(spec)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", errHTTP(err.Error())
	}
	if existing > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", existing))
	}
	resp, err := m.client.Do(req)
	if err != nil {
		if cancel.Load() {
			return "", cancelled()
		}
		return "", errHTTP(err.Error())
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", errHTTP(fmt.Sprintf("HTTP %s from %s", resp.Status, url))
	}
	resumed := existing > 0 && resp.StatusCode == http.StatusPartialContent
	if existing > 0 && !resumed {
		_ = os.Remove(partial)
	}
	flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	if resumed {
		flags = os.O_CREATE | os.O_WRONLY | os.O_APPEND
	}
	f, err := os.OpenFile(partial, flags, 0o644)
	if err != nil {
		return "", ioErr(err)
	}
	defer f.Close()
	var downloaded uint64
	if resumed {
		downloaded = existing
	}
	expected := spec.DownloadBytes
	tooBig := func() error {
		_ = os.Remove(partial)
		return errSize(*expected, downloaded)
	}
	if expected != nil && downloaded > *expected {
		return "", tooBig()
	}
	lastEmit := time.Now().Add(-progressInterval)
	buf := make([]byte, 32*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			downloaded += uint64(n)
			if expected != nil && downloaded > *expected {
				return "", tooBig()
			}
			if _, err := f.Write(buf[:n]); err != nil {
				return "", ioErr(err)
			}
			if time.Since(lastEmit) >= progressInterval {
				var progress *uint8
				if expected != nil {
					progress = ptr(uint8(min(downloaded*100/max(*expected, 1), 100)))
				}
				m.updatePhase(spec.ID, generation, PhaseDownloadingState(progress, nil))
				lastEmit = time.Now()
			}
		}
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			if cancel.Load() {
				return "", cancelled()
			}
			return "", errHTTP(rerr.Error())
		}
	}
	if err := f.Sync(); err != nil {
		return "", ioErr(err)
	}
	f.Close()
	if cancel.Load() {
		return "", cancelled()
	}
	if expected != nil && downloaded != *expected {
		_ = os.Remove(partial)
		return "", errSize(*expected, downloaded)
	}
	m.updatePhase(spec.ID, generation, PhaseDownloadingState(ptr(uint8(100)), nil))
	actual, err := HashFile(partial)
	if err != nil {
		return "", err
	}
	if actual != spec.SHA256 {
		_ = os.Remove(partial)
		return "", errHash(spec.SHA256, actual)
	}
	return partial, nil
}

func (m *RuntimeManager) downloadURL(spec *RuntimeSpec) string {
	if m.baseURL != "" {
		name := path.Base(spec.SourceURL)
		if name == "" || name == "/" || name == "." || strings.HasSuffix(spec.SourceURL, "/") {
			name = "artifact.tar.gz"
		}
		return m.baseURL + "/" + name
	}
	return spec.SourceURL
}

func (m *RuntimeManager) installDir(spec *RuntimeSpec) string {
	return filepath.Join(m.store, string(spec.ID), spec.Version)
}

func (m *RuntimeManager) partialPath(spec *RuntimeSpec) string {
	return filepath.Join(m.store, ".downloads", fmt.Sprintf("%s-%s.partial", spec.ID, spec.Version))
}

func runVersion(spec *RuntimeSpec, root string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), versionTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, spec.ExecutablePath(root), "--version")
	cmd.Env = []string{"HOME=" + os.Getenv("HOME"), "PATH=" + versionPath(spec, root)}
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", errHTTP(fmt.Sprintf("%s --version timed out", spec.ID))
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return "", errHTTP(fmt.Sprintf("%s --version exited with %v", spec.ID, cmd.ProcessState))
	}
	if err != nil {
		return "", ioErr(err)
	}
	v, first := spec.ParseVersion(stdout.String())
	if first == nil {
		return v, nil
	}
	if v, err := spec.ParseVersion(stderr.String()); err == nil {
		return v, nil
	}
	return "", first
}

func versionPath(spec *RuntimeSpec, root string) string {
	parts := []string{spec.BinDir(root)}
	if spec.ID != RuntimeNode {
		parts = append(parts, filepath.Join(root, "bin"))
	}
	return strings.Join(append(parts, "/usr/bin", "/bin", "/usr/sbin", "/sbin"), ":")
}

// installedPhase is the phase of an installed copy. Managed git shows "Update available" when
// the lock pins a newer version; the other runtimes stay ready on whatever version is installed.
func installedPhase(lock *LockFile, id RuntimeID, version string) RuntimePhase {
	if id == RuntimeGit {
		if pinned, ok := lock.Runtimes[string(id)]; ok && VersionCmp(version, pinned.Version) < 0 {
			return PhaseUpdateAvailableState(version, pinned.Version)
		}
	}
	return PhaseReadyState(version, SourceManagedRuntime)
}

func latestInstalled(store string, id RuntimeID) (string, bool) {
	root := filepath.Join(store, string(id))
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", false
	}
	best, found := "", false
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		mf, err := ReadManifest(filepath.Join(root, e.Name()))
		if err != nil || mf.Runtime != id {
			continue
		}
		if !found || VersionCmp(mf.Version, best) >= 0 {
			best, found = mf.Version, true
		}
	}
	return best, found
}

func olderThan(p string, now time.Time, age time.Duration) bool {
	info, err := os.Stat(p)
	if err != nil {
		return age <= 0
	}
	d := now.Sub(info.ModTime())
	if d < 0 {
		d = 0
	}
	return d >= age
}

func pruneVersions(root string, age time.Duration, now time.Time) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	type v struct{ version, path string }
	var versions []v
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name())
		if mf, err := ReadManifest(dir); err == nil {
			versions = append(versions, v{mf.Version, dir})
		}
	}
	sort.SliceStable(versions, func(i, j int) bool { return VersionCmp(versions[i].version, versions[j].version) > 0 })
	for i, ver := range versions {
		if i >= 2 && olderThan(ver.path, now, age) {
			_ = os.RemoveAll(ver.path)
		}
	}
}

func availableBytes(p string) (uint64, bool) {
	var st syscall.Statfs_t
	if syscall.Statfs(p, &st) != nil {
		return 0, false
	}
	return uint64(st.Bavail) * uint64(st.Bsize), true
}
