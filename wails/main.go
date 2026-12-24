// orso-wails: the Wails desktop shell around the Go orso daemon (wails/server), run in-process,
// mirroring src-tauri (splash page → daemon URL).
package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Blaise1030/orso/wails/ctl"
	"github.com/Blaise1030/orso/wails/github"
	"github.com/Blaise1030/orso/wails/gitshim"
	"github.com/Blaise1030/orso/wails/platform"
	"github.com/Blaise1030/orso/wails/server"
	"github.com/Blaise1030/orso/wails/static"
	"github.com/Blaise1030/orso/wails/updates"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"github.com/wailsapp/wails/v3/pkg/updater"
)

//go:embed frontend
var splash embed.FS

func main() {
	// Chat agents run this binary as $ORSO_HOOK_EXE: `ctl <cmd>` and the git launcher's `git-shim`.
	// `ctl` alone lists the commands instead of opening a second window.
	if len(os.Args) >= 2 && os.Args[1] == "ctl" {
		if len(os.Args) == 2 {
			os.Exit(ctl.Run("help", nil))
		}
		os.Exit(ctl.Run(os.Args[2], os.Args[3:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "git-shim" {
		args := os.Args[2:]
		if len(args) > 0 && args[0] == "--" {
			args = args[1:]
		}
		os.Exit(gitshim.Run(args))
	}

	// To install an update, the app starts itself again as the helper that swaps it (wails/updates). After
	// the agents' commands above: an agent must not reach the helper through its environment.
	updater.HandleHelperMode()

	addr := flag.String("addr", "127.0.0.1:7800", "daemon listen address")
	home, _ := os.UserHomeDir()
	projectsDir := flag.String("projects-dir", filepath.Join(home, "orso-projects"), "directory holding projects")
	headless := flag.Bool("headless", false, "run only the daemon, no window")
	flag.Parse()

	if _, err := static.WebApp.Open("index.html"); err != nil {
		log.Fatal("no web app embedded: run `pnpm -C web build && go generate ./static` first")
	}
	// Apps launched from Finder get a bare PATH; the daemon runs node, npm, git and agents.
	os.Setenv("PATH", launchPath(os.Getenv("PATH")))
	ln, err := listen(*addr)
	if err != nil {
		log.Fatalf("daemon: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	token := platform.RandomToken()
	// Headless runs no AppKit main loop, so asking the window would block forever.
	fullscreen := isFullscreen
	if *headless {
		fullscreen = func() bool { return false }
	}
	cfg := server.Config{
		Port: port, ProjectsDir: *projectsDir, Token: token,
		AgentsConfig: filepath.Join(home, ".config/orso/agents.json"),
		Github:       github.ConfigFromEnv(os.Getenv),
		Hostname:     "orso.localhost", RuntimeDir: platform.DefaultRuntimeDir(),
		PluginsCatalogURL: os.Getenv("ORSO_PLUGINS_CATALOG_URL"), PluginsPublicKey: os.Getenv("ORSO_PLUGINS_PUBLIC_KEY"),
		Version: platform.Version, WrapStatic: desktopShellHandler(static.WebApp, fullscreen),
	}
	cfg.Updates = &updates.Deps{Version: platform.Version, Arch: machineArch(), APIBase: os.Getenv("ORSO_UPDATE_API")}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// Headless has no window to pick a folder in, or to close for an update.
	window := make(chan context.Context, 1)
	if !*headless {
		cfg.PickFolder = pickFolder
		cfg.Updates.Quit = func() { quitToUpdate(stop, func() { runtime.Quit(<-window) }, os.Exit) }
	}
	if v, ok := os.LookupEnv("ORSO_RUNTIME_BASE"); ok {
		cfg.RuntimeBaseURL = &v
	}
	d, err := server.New(cfg)
	if err != nil {
		log.Fatalf("daemon: %v", err)
	}
	origin := fmt.Sprintf("http://127.0.0.1:%d", port)
	daemonOrigin, daemonToken = origin, token
	fmt.Printf("orso ready: %s/?t=%s\n", origin, token)

	served := make(chan error, 1)
	go func() { served <- d.Serve(ctx, ln) }()
	if *headless {
		if err := <-served; err != nil {
			log.Fatal(err)
		}
		return
	}

	err = wails.Run(&options.App{
		Title:       appName(platform.Version),
		Width:       1280,
		Height:      820,
		AssetServer: &assetserver.Options{Assets: splash},
		// No title bar: the traffic lights sit over the app's own top bar, like src-tauri.
		Mac: &mac.Options{
			TitleBar: mac.TitleBarHidden(),
			About:    &mac.AboutInfo{Title: appName(platform.Version), Message: "Version " + platform.Version},
		},
		// The standard menus (with no Menu, Wails sets none: no Quit, Hide or copy and paste);
		// installAppMenuItems then adds Projects and Settings… to the app menu, like src-tauri.
		Menu:      menu.NewMenuFromItems(menu.AppMenu(), menu.EditMenu(), menu.WindowMenu()),
		OnStartup: func(ctx context.Context) { window <- ctx },
		OnDomReady: func(context.Context) {
			centerTrafficLights()
			installAppMenuItems()
			installNewWindowHandling()
		},
		// The splash page reads the daemon URL from here and navigates to it, like src-tauri/ui.
		Bind: []any{&Daemon{Origin: origin, Token: token}},
	})
	// The window is gone: stop the daemon and its child processes (dev servers, agents).
	stop()
	if serveErr := <-served; serveErr != nil && !errors.Is(serveErr, context.Canceled) {
		log.Print(serveErr)
	}
	if err != nil {
		log.Fatal(err)
	}
}

// appName is the name bundle.sh gives the app: a nightly build has its own.
func appName(version string) string {
	if strings.Contains(version, "-nightly.") {
		return "orso nightly"
	}
	return "orso"
}

// quitToUpdate stops the daemon and closes the window, and ends Orso after 20 seconds if it is still closing then: at 30 the
// helper that waits for it (wails/updates) gives up and opens a second Orso.
func quitToUpdate(stopDaemon, closeWindow func(), exit func(code int)) {
	time.AfterFunc(20*time.Second, func() {
		log.Print("update: Orso took over 20 seconds to close; ending it")
		exit(1)
	})
	stopDaemon() // now, not once the window has closed: it may never
	closeWindow()
}

// Daemon is bound to the splash page so it can find the daemon.
type Daemon struct{ Origin, Token string }

// URL is where the splash sends the window: /desktop marks the shell, ?t= signs it in.
func (d *Daemon) URL() string { return d.Origin + "/desktop?t=" + d.Token }

// launchPath is src-tauri's launch_path: Homebrew first, then the current PATH, then the system
// folders, without repeats.
func launchPath(current string) string {
	parts := append([]string{"/opt/homebrew/bin", "/usr/local/bin"}, strings.Split(current, ":")...)
	parts = append(parts, "/usr/bin", "/bin", "/usr/sbin", "/sbin")
	seen := map[string]bool{}
	out := parts[:0]
	for _, p := range parts {
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return strings.Join(out, ":")
}

// listen binds addr, or any free loopback port when addr is taken (an orso daemon already runs
// there): from Finder a refusal would just look like the app not opening.
func listen(addr string) (net.Listener, error) {
	ln, err := net.Listen("tcp", addr)
	if err == nil {
		return ln, nil
	}
	log.Printf("daemon: %v; using a free port instead", err)
	return net.Listen("tcp", "127.0.0.1:0")
}
