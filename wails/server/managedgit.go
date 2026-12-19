package server

// Managed git, wired (src/composition.rs follow_git_ready, follow_node_installs,
// use_installed_git, git_startup, start_managed_git; state.rs manages_git and
// refresh_site_paths): which git the daemon runs, downloading it at start on a Mac, and the
// subscribers that switch to it and rerun the work that waited for it.

import (
	"log"
	"path/filepath"
	"time"

	"github.com/Blaise1030/orso/wails/assistant"
	"github.com/Blaise1030/orso/wails/platform"
)

// gitWorkGrace is how long shutdown waits for the work that waited on git: well inside the 10 s
// the desktop app gives the daemon to stop before it kills it.
const gitWorkGrace = 5 * time.Second

// managedGit is what managed git needs from the daemon's state.
type managedGit struct {
	target   assistant.RuntimeTarget // "" when there is no managed-runtime target (Linux)
	runtimes *assistant.RuntimeManager
	events   *platform.EventBus
	// refreshPaths hands npm and the dev server a new child PATH (state.rs refresh_site_paths).
	refreshPaths func()
}

// managesGit: orso runs its own git when there is a managed-runtime target (macOS) and the
// runtime lock pins git. Otherwise the system git runs, as on Linux.
func (m *managedGit) managesGit() bool {
	if m.target == "" {
		return false
	}
	_, err := m.runtimes.Lock().Runtime(assistant.RuntimeGit)
	return err == nil
}

// installedLauncher is the launcher of the installed git phase describes, "" when it
// describes none.
func (m *managedGit) installedLauncher(phase assistant.RuntimePhase) string {
	if phase.Kind != assistant.PhaseReady && phase.Kind != assistant.PhaseUpdateAvailable {
		return ""
	}
	if phase.Version == nil {
		return ""
	}
	return filepath.Join(m.runtimes.Store(), string(assistant.RuntimeGit), *phase.Version, assistant.GitLauncher)
}

// gitStartupKind is what daemon startup does about git.
type gitStartupKind int

const (
	// startupSystem runs the system git: no managed target (Linux), or the lock pins no git.
	startupSystem gitStartupKind = iota
	// startupInstalled runs the installed managed git's launcher.
	startupInstalled
	// startupDownload: managed git is missing; download it, answer git_not_ready until it is in.
	// The launcher is where the download will put it.
	startupDownload
)

func (m *managedGit) startup() (gitStartupKind, string) {
	if !m.managesGit() {
		return startupSystem, ""
	}
	phase, err := m.runtimes.Phase(assistant.RuntimeGit)
	if err != nil {
		return startupSystem, ""
	}
	if launcher := m.installedLauncher(phase); launcher != "" {
		return startupInstalled, launcher
	}
	pinned, _ := m.runtimes.Lock().Runtime(assistant.RuntimeGit) // managesGit checked it
	return startupDownload, filepath.Join(m.runtimes.Store(), string(assistant.RuntimeGit), pinned.Version, assistant.GitLauncher)
}

// start decides which git runs and, on a Mac without managed git, starts downloading it with
// no user action. follow takes over when the download finishes.
func (m *managedGit) start() {
	switch kind, launcher := m.startup(); kind {
	case startupSystem:
		platform.SetGitBin(platform.SystemGit())
	case startupInstalled:
		platform.SetGitBin(platform.ManagedGit(launcher))
	case startupDownload:
		// The launcher's folder lets the built-in terminal put managed git first meanwhile.
		platform.SetGitBin(platform.GitBin{Kind: platform.GitNotReady, Launcher: launcher})
		go func() {
			if _, err := m.runtimes.Download(assistant.RuntimeGit); err != nil {
				log.Printf("orso: cannot download git: %v", err)
			}
		}()
	}
}

// follow starts the runtime subscribers: when managed git becomes ready or is updated, git runs
// from the new install's launcher, npm and the dev server get the new PATH, and git.ready is
// published; when managed Node is installed, npm and the dev server get its PATH. Both catch up
// first, so an install that finished before they started still counts. The returned func stops
// them.
func (m *managedGit) follow() (stop func()) {
	events, cancel := m.runtimes.Subscribe()
	quit, done := make(chan struct{}), make(chan struct{})
	// shortcut: the runtime manager's subscriber misses events when its buffer is full, with no
	// Lagged signal as tokio's broadcast gives; while git is not ready a slow tick re-reads
	// its phase, so a missed "ready" still switches.
	tick := time.NewTicker(2 * time.Second)
	go func() {
		defer close(done)
		defer tick.Stop()
		if phase, err := m.runtimes.Phase(assistant.RuntimeGit); err == nil {
			m.useInstalledGit(phase)
		}
		m.refreshPaths()
		for {
			select {
			case <-quit:
				return
			case <-tick.C:
				if platform.CurrentGitBin().Kind == platform.GitNotReady {
					if phase, err := m.runtimes.Phase(assistant.RuntimeGit); err == nil {
						m.useInstalledGit(phase)
					}
				}
			case event := <-events:
				switch {
				case event.Runtime == assistant.RuntimeGit:
					m.useInstalledGit(event.RuntimePhase)
				case event.Runtime == assistant.RuntimeNode && event.Kind == assistant.PhaseReady:
					m.refreshPaths()
				}
			}
		}
	}()
	return func() { cancel(); close(quit); <-done }
}

// useInstalledGit switches to the installed git when phase says one is installed and it isn't
// the one in use. Does nothing while startup leaves git to the system (Linux, or a lock
// without git).
func (m *managedGit) useInstalledGit(phase assistant.RuntimePhase) {
	current := platform.CurrentGitBin()
	if current.Kind == platform.GitSystem {
		return
	}
	launcher := m.installedLauncher(phase)
	if launcher == "" {
		return
	}
	bin := platform.ManagedGit(launcher)
	if current == bin {
		return
	}
	platform.SetGitBin(bin)
	m.refreshPaths()
	m.events.Emit(platform.GitReady, map[string]any{"version": phase.Version})
}
