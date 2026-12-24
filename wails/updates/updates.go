// Package updates keeps the Mac app up to date: it asks GitHub for a newer release, downloads it
// beside the running app, checks that it is genuine, and hands it to Wails' updater to install.
package updates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
	"golang.org/x/mod/semver"

	"github.com/Blaise1030/orso/wails/platform"
)

// State is what the app can offer about the update.
type State string

const (
	None   State = "none"
	Ready  State = "ready"  // downloaded and genuine: a restart installs it
	Manual State = "manual" // there is one, but the person has to download it
	// SwapFailed is Manual after Orso tried to install Version and the old version came back.
	SwapFailed State = "swap_failed"
)

// Status is GET /api/updates.
type Status struct {
	State   State  `json:"state"`
	Version string `json:"version,omitempty"` // the update's, without "v"
	Notes   string `json:"notesUrl,omitempty"`
	// Dismissed: the person closed the notice for Version.
	Dismissed bool `json:"dismissed,omitempty"`
}

const (
	checkEvery  = 24 * time.Hour
	retryAfter  = time.Hour
	maxFailures = 3 // downloads of one version, before offering its link instead
)

var isVersion = regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString

// Deps is what the Mac app provides. Nothing else looks for updates.
type Deps struct {
	Version string // the running version
	Arch    string // the Mac's chip, not the build's: aarch64 or x86_64
	// APIBase replaces api.github.com (ORSO_UPDATE_API). While it is "", the app checks but never
	// downloads or installs (canSelfUpdate).
	APIBase string
	Quit    func() // closes the window; may return before the app has exited. nil without a window
	// Busy reports whether an agent is working in any project. Emit publishes an event, and PrefsDir holds
	// the app's preferences. The server sets all three.
	Busy     func() bool
	Emit     func(kind string, fields map[string]any)
	PrefsDir string
}

// Service finds, checks and installs the update.
type Service struct {
	deps    *Deps       // nil outside the Mac app
	exe     string      // the running program, links resolved; "" when unknown. Tests replace it
	http    http.Client // guard limits it
	updater *updater.Updater
	signed  func(app string) error                          // signedByOrso; tests replace it
	able    func() error                                    // whether this app can be replaced where it is; tests replace it
	wait    func(ctx context.Context, d time.Duration) bool // sleep; tests replace it
	swap    func() error                                    // starts the helper that replaces the app once this process exits

	mu         sync.Mutex
	status     Status
	dismissed  string // the version whose notice was closed
	tried      string // the version failures counts for
	failures   int
	restarting bool   // from the click on, while the copy is checked too
	installing bool   // the helper is starting, or waits for Orso to close: the copy is its
	closed     bool   // Orso is closing: no helper may start any more
	swapFailed string // the version whose swap failed: not downloaded again
}

// New is the updater for deps, or one that never finds anything when deps is nil.
func New(deps *Deps) (*Service, error) {
	s := &Service{deps: deps, signed: signedByOrso, status: Status{State: None}}
	if deps == nil {
		return s, nil
	}
	s.http.Transport = guard{next: http.DefaultTransport}
	s.dismissed = platform.DismissedUpdate(deps.PrefsDir)
	s.lookBack()
	s.wait = sleep
	if exe, err := os.Executable(); err == nil {
		s.exe, _ = filepath.EvalSymlinks(exe)
	}
	s.able = func() error { return replaceable(s.exe, s.signed) }
	asset := "orso-" + deps.Arch + "-apple-darwin.app.zip"
	releases, err := github.New(github.Config{
		Repository: "Blaise1030/orso", BaseURL: deps.APIBase, HTTPClient: &s.http,
		// The package's own choice is the DMG, which it can't install.
		AssetMatcher: func(_ updater.CheckRequest, assets []github.ReleaseAsset) int {
			return slices.IndexFunc(assets, func(a github.ReleaseAsset) bool { return a.Name == asset })
		},
	})
	if err != nil {
		return nil, err
	}
	s.updater = updater.New(host{})
	s.swap = func() error { return s.updater.Restart(context.Background()) }
	return s, s.updater.Init(updater.Config{CurrentVersion: deps.Version, Providers: []updater.Provider{releases}})
}

// lookBack finds out how the last attempt to install an update went: still running a version before it
// means the swap failed.
func (s *Service) lookBack() {
	if s.deps.Quit == nil || !isVersion(s.deps.Version) {
		return // neither updates itself, so the attempt was another Orso's
	}
	attempt := platform.UpdateAttempt(s.deps.PrefsDir)
	if !isVersion(attempt) {
		return
	}
	if semver.Compare("v"+s.deps.Version, "v"+attempt) < 0 {
		s.swapFailed = attempt
		s.show(Status{State: SwapFailed, Version: attempt})
	} else if err := platform.ClearUpdateAttempt(s.deps.PrefsDir); err != nil {
		log.Printf("update: %v", err)
	}
}

// Run looks for an update now and then every day, or an hour after a failure, until ctx ends. Then
// Orso is closing, and a copy that isn't being installed is deleted.
func (s *Service) Run(ctx context.Context) {
	if s.deps == nil || !isVersion(s.deps.Version) { // a "dev" build would find every release newer
		return
	}
	if app, ok := bundle(s.exe); ok {
		deleteLeftovers(app)
	}
	for {
		next := checkEvery
		// Ready ends the checks, unless the copy is refused at the click: then a newer one can still come.
		if s.Status().State != Ready {
			if err := s.check(ctx); err != nil && ctx.Err() == nil {
				log.Printf("update: %q", err) // quoted: it can hold the server's own text
				next = retryAfter
			}
		}
		if !s.wait(ctx, next) {
			break
		}
	}
	if ctx.Err() != nil {
		s.close()
	}
}

// sleep waits for d, or returns false when ctx ends. It goes by the wall clock: a timer stops while the
// Mac sleeps, so a day would take several.
func sleep(ctx context.Context, d time.Duration) bool {
	until := time.Now().Add(d).Round(0)
	for left := d; left > 0; left = time.Until(until) {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(min(left, time.Minute)):
		}
	}
	return ctx.Err() == nil
}

// check looks for an update once and gets it ready, or offers the link. An error means: try again soon.
func (s *Service) check(ctx context.Context) error {
	rel, err := s.updater.Check(ctx)
	if err != nil {
		return err
	}
	if rel == nil {
		s.show(Status{State: None})
		return nil
	}
	if !isVersion(rel.Version) {
		return fmt.Errorf("the newest release is %q, not a version of Orso", rel.Version)
	}
	// Built here, not taken from the answer: the page opens it.
	offer := Status{State: Manual, Version: rel.Version, Notes: "https://github.com/Blaise1030/orso/releases/tag/v" + rel.Version}
	s.mu.Lock()
	if rel.Version != s.tried {
		s.tried, s.failures = rel.Version, 0
	}
	gaveUp := s.failures >= maxFailures
	s.mu.Unlock()
	if rel.Version == s.swapFailed {
		offer.State = SwapFailed
		s.show(offer)
		return nil
	}
	if gaveUp {
		s.show(offer)
		return nil
	}
	if err := s.canSelfUpdate(); err != nil {
		log.Printf("update: v%s has to be installed by hand: %v", rel.Version, err)
		s.show(offer)
		return nil
	}

	// Silent until it's ready; an older version's link, if shown, is out of date. "Install" only unpacks
	// the download beside the app.
	s.show(Status{State: None})
	err = s.updater.DownloadAndInstall(ctx)
	if ctx.Err() != nil {
		return ctx.Err() // Orso is closing: Run deletes what was downloaded
	}
	if err != nil {
		if s.failed(1) {
			s.show(offer)
		}
		return err
	}
	if err := s.verify(rel.Version); err != nil {
		log.Printf("update: %v", err)
		s.failed(maxFailures)
		s.show(offer)
		return nil
	}
	offer.State = Ready
	s.show(offer)
	return nil
}

// failed counts n more failures of the version being tried, and reports whether to give up on it.
func (s *Service) failed(n int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failures += n
	return s.failures >= maxFailures
}

// canSelfUpdate says why this app can't download and install an update by itself, if it can't.
func (s *Service) canSelfUpdate() error {
	if s.deps.APIBase == "" { // the temporary switch: #591 removes it
		return errors.New("updating by itself is off without ORSO_UPDATE_API")
	}
	if s.deps.Quit == nil {
		return errors.New("there is no window to close")
	}
	return s.able()
}

// show makes next the status, and publishes it when it changed.
func (s *Service) show(next Status) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.showLocked(next)
}

func (s *Service) showLocked(next Status) {
	next.Dismissed = next.Version != "" && next.Version == s.dismissed
	if next == s.status {
		return
	}
	s.status = next
	var fields map[string]any // the event carries what GET /api/updates answers
	text, _ := json.Marshal(next)
	_ = json.Unmarshal(text, &fields)
	s.deps.Emit(platform.UpdateChanged, fields) // under the lock, so events keep their order; it never waits
}

// dismiss hides the notice for version, also after a restart.
func (s *Service) dismiss(version string) error {
	if !isVersion(version) {
		return platform.BadReq("version must look like 0.1.42")
	}
	if s.deps == nil {
		return nil // no notice to hide
	}
	if err := platform.SaveDismissedUpdate(s.deps.PrefsDir, version); err != nil {
		return platform.IOErr("could not save the closed notice: " + err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dismissed = version
	s.showLocked(s.status)
	return nil
}

// verify refuses the downloaded copy, and deletes it, unless it is Orso's and is version.
func (s *Service) verify(version string) error {
	app := s.updater.DownloadedPath()
	err := s.signed(app)
	if err == nil {
		err = hasVersion(app, version)
	}
	if err == nil {
		return nil
	}
	return fmt.Errorf("refused v%s: %w", version, errors.Join(err, s.deleteCopy()))
}

// deleteCopy deletes the downloaded copy, if there is one.
func (s *Service) deleteCopy() error {
	dir := filepath.Dir(s.updater.DownloadedPath())
	if !strings.HasPrefix(filepath.Base(dir), "wails-update-") {
		return nil
	}
	return os.RemoveAll(dir)
}

// Status is what to show now.
func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

// busy reports whether a restart would stop an agent's work.
func (s *Service) busy() bool { return s.deps != nil && s.deps.Busy != nil && s.deps.Busy() }

// prepareRestart checks the downloaded copy again and starts the helper, which waits for this process
// to exit. After it succeeds the caller must quit. It refuses while an agent works, unless force.
func (s *Service) prepareRestart(force bool) error {
	busy := !force && s.busy()
	s.mu.Lock()
	if s.status.State != Ready || s.restarting {
		s.mu.Unlock()
		return platform.Conflict("no update is ready to install").WithReason("not_ready")
	}
	if busy {
		s.mu.Unlock()
		return platform.Conflict("an agent is still working").WithReason("agent_running")
	}
	s.restarting = true
	version := s.status.Version
	s.mu.Unlock() // the rest can take seconds, and Status must keep answering

	var failed error
	if err := s.verify(version); err != nil {
		log.Printf("update: %v", err)
		failed = platform.Conflict("the downloaded update can't be installed").WithReason("not_ready")
	} else if err := s.install(version); err != nil {
		failed = platform.IOErr("could not start the installer: " + err.Error())
	}
	if failed != nil {
		s.mu.Lock()
		s.restarting, s.failures = false, maxFailures // not downloaded again
		next := s.status
		next.State = Manual
		s.showLocked(next)
		s.mu.Unlock()
	}
	return failed
}

// install starts the helper, or leaves nothing behind: no copy, and no attempt for the next start to find.
func (s *Service) install(version string) error {
	err := s.saveAttempt(version)
	if err == nil {
		err = s.swap()
	}
	if err == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.installing = false
	return errors.Join(err, platform.ClearUpdateAttempt(s.deps.PrefsDir), s.deleteCopy())
}

// saveAttempt remembers, for the next start, that version is about to be installed. Its notice opens again
// if it was closed: "ready" was closed, not what comes of this.
func (s *Service) saveAttempt(version string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("Orso is closing")
	}
	// Dated now, so that an Orso started meanwhile doesn't take it for a leftover (deleteLeftovers).
	now := time.Now()
	if err := os.Chtimes(filepath.Dir(s.updater.DownloadedPath()), now, now); err != nil {
		return err
	}
	s.installing = true
	if s.dismissed == version {
		if err := platform.SaveDismissedUpdate(s.deps.PrefsDir, ""); err != nil {
			return err
		}
		s.dismissed = ""
	}
	return platform.SaveUpdateAttempt(s.deps.PrefsDir, version)
}

// close deletes the downloaded copy, unless the helper is waiting for Orso to close to install it.
func (s *Service) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if s.installing {
		return
	}
	if err := s.deleteCopy(); err != nil {
		log.Printf("update: %v", err)
	}
}

// host is the part of a Wails v3 app the package expects. Orso shows its own notice and quits by itself.
type host struct{}

func (host) Emit(string, ...any) bool                              { return false }
func (host) OnEvent(string, func(any)) func()                      { return func() {} }
func (host) OpenWindow(updater.WindowOptions) updater.WindowHandle { return nil }
func (host) Quit()                                                 {}

// replaceable fails unless the app running as exe can be swapped for a newer one where it is.
func replaceable(exe string, signed func(app string) error) error {
	app, ok := bundle(exe)
	switch {
	case !ok:
		return fmt.Errorf("%s is not in an .app", exe)
	case insideAnotherApp(exe):
		return fmt.Errorf("%s is inside another .app folder", app)
	case strings.Contains(app, "/AppTranslocation/"):
		return fmt.Errorf("%s is macOS's quarantine copy", app)
	}
	const write = 2 // W_OK; it also fails on a read-only volume, as a DMG is
	if err := syscall.Access(filepath.Dir(app), write); err != nil {
		return fmt.Errorf("can't write to %s: %w", filepath.Dir(app), err)
	}
	return signed(app)
}

// bundle is the .app that exe is the program of, or false when there is none.
func bundle(exe string) (app string, ok bool) {
	app = strings.TrimSuffix(exe, filepath.Join("/Contents/MacOS", filepath.Base(exe)))
	return app, strings.HasSuffix(app, ".app")
}

// insideAnotherApp reports whether exe's app sits in a folder that is itself named .app. The package
// replaces the outermost one, which would then be someone else's folder.
func insideAnotherApp(exe string) bool { return strings.Count(exe, ".app/") > 1 }
