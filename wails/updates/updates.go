// Package updates keeps the Mac app up to date: it asks GitHub for a newer release, downloads it
// beside the running app, checks that it is genuine, and hands it to Wails' updater to install.
package updates

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"

	"github.com/Blaise1030/orso/wails/platform"
)

// State is what the app can offer about the update.
type State string

const (
	None   State = "none"
	Ready  State = "ready"  // downloaded and genuine: a restart installs it
	Manual State = "manual" // there is one, but the person has to download it
)

// Status is GET /api/updates.
type Status struct {
	State   State  `json:"state"`
	Version string `json:"version,omitempty"` // the update's, without "v"
	Notes   string `json:"notesUrl,omitempty"`
}

// Deps is what the Mac app provides. Nothing else can update itself.
type Deps struct {
	Version string // the running version
	Arch    string // the Mac's chip, not the build's: aarch64 or x86_64
	// APIBase replaces api.github.com (ORSO_UPDATE_API). Temporary switch (#591 removes it):
	// while it is "", the app never checks, downloads or installs.
	APIBase string
	Quit    func() // closes the window; may return before the app has exited
}

// Service finds, checks and installs the update.
type Service struct {
	deps    *Deps       // nil when this app can't replace itself
	http    http.Client // no total timeout: a download may take longer than any fixed limit
	updater *updater.Updater
	signed  func(app string) error // signedByOrso; tests replace it
	swap    func() error           // starts the helper that replaces the app once this process exits

	mu         sync.Mutex
	status     Status
	restarting bool
}

// New is the updater for deps, or one that never finds anything when deps is nil.
func New(deps *Deps) (*Service, error) {
	s := &Service{deps: deps, signed: signedByOrso, status: Status{State: None}}
	if deps == nil {
		return s, nil
	}
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil || insideAnotherApp(exe) {
		log.Printf("update: %q can't replace itself (%v)", exe, err)
		s.deps = nil
		return s, nil
	}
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

// Run looks for an update once and gets it ready.
func (s *Service) Run(ctx context.Context) {
	if s.deps == nil || s.deps.APIBase == "" {
		return
	}
	if err := s.check(ctx); err != nil {
		log.Printf("update: %v", err)
	}
}

func (s *Service) check(ctx context.Context) error {
	rel, err := s.updater.Check(ctx)
	if err != nil || rel == nil {
		return err
	}
	if err := s.updater.DownloadAndInstall(ctx); err != nil { // "install" only unpacks it beside the app
		return err
	}
	next := Status{State: Ready, Version: rel.Version}
	next.Notes, _ = rel.Metadata["github.release.htmlURL"].(string)
	err = s.verify(rel.Version)
	if err != nil {
		next.State = Manual
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = next
	return err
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
	if dir := filepath.Dir(app); strings.HasPrefix(filepath.Base(dir), "wails-update-") {
		err = errors.Join(err, os.RemoveAll(dir))
	}
	return fmt.Errorf("refused v%s: %w", version, err)
}

// Status is what to show now.
func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

// prepareRestart checks the downloaded copy again and starts the helper, which waits for this process
// to exit. After it succeeds the caller must quit.
func (s *Service) prepareRestart() error {
	s.mu.Lock()
	if s.status.State != Ready || s.restarting {
		s.mu.Unlock()
		return platform.Conflict("no update is ready to install").WithReason("not_ready")
	}
	s.restarting = true
	version := s.status.Version
	s.mu.Unlock() // the rest can take seconds, and Status must keep answering

	var failed error
	if err := s.verify(version); err != nil {
		log.Printf("update: %v", err)
		failed = platform.Conflict("the downloaded update can't be installed").WithReason("not_ready")
	} else if err := s.swap(); err != nil {
		failed = platform.IOErr("could not start the installer: " + err.Error())
	}
	if failed != nil {
		s.mu.Lock()
		s.status.State, s.restarting = Manual, false
		s.mu.Unlock()
	}
	return failed
}

// host is the part of a Wails v3 app the package expects. Orso shows its own notice and quits by itself.
type host struct{}

func (host) Emit(string, ...any) bool                              { return false }
func (host) OnEvent(string, func(any)) func()                      { return func() {} }
func (host) OpenWindow(updater.WindowOptions) updater.WindowHandle { return nil }
func (host) Quit()                                                 {}

// insideAnotherApp reports whether exe's app sits in a folder that is itself named .app. The package
// replaces the outermost one, which would then be someone else's folder.
func insideAnotherApp(exe string) bool { return strings.Count(exe, ".app/") > 1 }
