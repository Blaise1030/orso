package main

// `orso serve` around the daemon: validate, bind 127.0.0.1, print the ready line the e2e
// fixture parses (`orso ready: <url>`), then serve until SIGINT/SIGTERM (src/lib.rs serve).

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"github.com/Blaise1030/orso/wails/platform"
)

// Daemon is the running app state (src/state AppState + composition::build_router).
type Daemon interface {
	// Serve answers on ln until ctx is done (SIGINT/SIGTERM), then shuts down like
	// src/lib.rs serve_until: end chat turns, stop dev servers, watchers and previews.
	Serve(ctx context.Context, ln net.Listener) error
}

// NewDaemon builds the daemon from cfg (cfg.Port is the bound port). An error refuses to start
// before the ready line, like the projects registry's init_error. Wired by the integrator.
var NewDaemon func(cfg Config) (Daemon, error)

// AdvertiseBase is the public base URL for the ready link; the bind stays on loopback.
func AdvertiseBase(hostname string, port int) string {
	return "http://" + hostname + ":" + strconv.Itoa(port)
}

// ReadyURL is the URL printed (and optionally opened) after bind.
func ReadyURL(base, token string, noAuth bool) string {
	base = strings.TrimRight(base, "/")
	if token != "" && !noAuth {
		return base + "/?t=" + token
	}
	return base + "/"
}

func serve(cfg Config, stdout, stderr io.Writer) error {
	if err := (platform.AuthConfig{Origin: cfg.Origin, NoAuth: cfg.NoAuth, Token: cfg.Token}).Validate(); err != nil {
		return err
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.Port)))
	if err != nil {
		return err
	}
	cfg.Port = ln.Addr().(*net.TCPAddr).Port
	if NewDaemon == nil {
		ln.Close()
		return errors.New("serve is not wired into this build")
	}
	d, err := NewDaemon(cfg)
	if err != nil {
		ln.Close()
		return err
	}
	base := AdvertiseBase(cfg.Hostname, cfg.Port)
	if cfg.UIURL != "" {
		base = strings.TrimRight(cfg.UIURL, "/")
	}
	url := ReadyURL(base, cfg.Token, cfg.NoAuth)
	if cfg.NoAuth || cfg.Token == "" {
		fmt.Fprintf(stdout, "orso ready: %s (auth disabled)\n", url)
	} else {
		fmt.Fprintf(stdout, "orso ready: %s\n", url)
	}
	if cfg.OpenBrowser {
		openURL(url, stderr)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return d.Serve(ctx, ln)
}

// openURL opens url in the OS default browser; a failure is logged, serve goes on.
func openURL(url string, stderr io.Writer) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "windows":
		cmd = exec.Command("cmd", "/C", "start", "", url)
	default:
		fmt.Fprintln(stderr, "orso: could not open browser: open browser is not supported on this OS")
		return
	}
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(stderr, "orso: could not open browser: %v\n", err)
		return
	}
	go cmd.Wait()
}
