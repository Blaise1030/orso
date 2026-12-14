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
	"syscall"

	"github.com/Blaise1030/orso/wails/ctl"
	"github.com/Blaise1030/orso/wails/github"
	"github.com/Blaise1030/orso/wails/gitshim"
	"github.com/Blaise1030/orso/wails/platform"
	"github.com/Blaise1030/orso/wails/server"
	"github.com/Blaise1030/orso/wails/static"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
)

//go:embed frontend
var splash embed.FS

// version is the daemon version /api/health reports; override with -ldflags "-X main.version=…".
var version = "0.1.24"

func main() {
	// Chat agents run this binary as $ORSO_HOOK_EXE: `ctl <cmd>` and the git launcher's `git-shim`.
	if len(os.Args) == 3 && os.Args[1] == "ctl" {
		os.Exit(ctl.Run(os.Args[2]))
	}
	if len(os.Args) > 1 && os.Args[1] == "git-shim" {
		args := os.Args[2:]
		if len(args) > 0 && args[0] == "--" {
			args = args[1:]
		}
		os.Exit(gitshim.Run(args))
	}

	addr := flag.String("addr", "127.0.0.1:7800", "daemon listen address")
	home, _ := os.UserHomeDir()
	projectsDir := flag.String("projects-dir", filepath.Join(home, "orso-projects"), "directory holding projects")
	headless := flag.Bool("headless", false, "run only the daemon, no window")
	flag.Parse()

	if _, err := static.WebApp.Open("index.html"); err != nil {
		log.Fatal("no web app embedded: run `pnpm -C web build && go generate ./static` first")
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatalf("daemon: %v (is another orso daemon running on %s?)", err, *addr)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	token := platform.RandomToken()
	cfg := server.Config{
		Port: port, ProjectsDir: *projectsDir, Token: token,
		AgentsConfig: filepath.Join(home, ".config/orso/agents.json"),
		Github:       github.ConfigFromEnv(os.Getenv),
		Hostname:     "orso.localhost", RuntimeDir: platform.DefaultRuntimeDir(),
		PluginsCatalogURL: os.Getenv("ORSO_PLUGINS_CATALOG_URL"), PluginsPublicKey: os.Getenv("ORSO_PLUGINS_PUBLIC_KEY"),
		Version: version, WrapStatic: desktopShellHandler(static.WebApp),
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	served := make(chan error, 1)
	go func() { served <- d.Serve(ctx, ln) }()
	if *headless {
		if err := <-served; err != nil {
			log.Fatal(err)
		}
		return
	}

	err = wails.Run(&options.App{
		Title:       "orso",
		Width:       1280,
		Height:      820,
		AssetServer: &assetserver.Options{Assets: splash},
		// No title bar: the traffic lights sit over the app's own top bar, like src-tauri.
		Mac: &mac.Options{
			TitleBar: mac.TitleBarHidden(),
			About:    &mac.AboutInfo{Title: "orso", Message: "Version " + version},
		},
		// The standard menus (with no Menu, Wails sets none: no Quit, Hide or copy and paste);
		// installAppMenuItems then adds Projects and Settings… to the app menu, like src-tauri.
		Menu: menu.NewMenuFromItems(menu.AppMenu(), menu.EditMenu(), menu.WindowMenu()),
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

// Daemon is bound to the splash page so it can find the daemon.
type Daemon struct{ Origin, Token string }

// URL is where the splash sends the window: /desktop marks the shell, ?t= signs it in.
func (d *Daemon) URL() string { return d.Origin + "/desktop?t=" + d.Token }
