package main

// The desktop shell's additions to the daemon's app shell (src-tauri parity): the orso_desktop
// cookie, the desktopShell marker in index.html and the service-worker replacement. The daemon
// itself is wails/server, run in-process.

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
	"syscall"

	"github.com/Blaise1030/orso/wails/static"
)

// desktopShell marks the page as the macOS desktop shell before the app's scripts run, as
// src-tauri does: the app then leaves room for the traffic lights over its top bar. A mousedown
// on one of the app's drag regions asks Wails' native handler to drag the window.
const desktopShell = `<script>
document.documentElement.dataset.desktop = "macos";
addEventListener("mousedown", (e) => {
  const t = e.target instanceof Element ? e.target : null;
  if (e.button !== 0 || e.detail !== 1 || !t?.closest("[data-tauri-drag-region]")) return;
  if (t.closest("button, a, input, textarea, select, [role=button], [contenteditable]")) return;
  window.webkit?.messageHandlers?.external?.postMessage("drag");
});
</script>`

// sysctl reads a macOS sysctl; tests fake it.
var sysctl = syscall.Sysctl

// machineArch is the Mac's chip, not this build's: hw.optional.arm64 is 1 on Apple silicon, also
// for an Intel build under Rosetta, and missing on Intel Macs. The update prompt links its DMG
// (web/src/app/desktopUpdateCheck.ts); WKWebView's user agent says "Intel" on every Mac.
func machineArch() string {
	if v, err := sysctl("hw.optional.arm64"); err == nil && v != "" && v[0] == 1 {
		return "aarch64"
	}
	return "x86_64"
}

const desktopCookie = "orso_desktop"

// noServiceWorker replaces the PWA worker in the desktop shell: the worker answers page loads
// from its precached index.html, which never carries desktopShell. It removes itself and reloads.
const noServiceWorker = `self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (e) => e.waitUntil(self.registration.unregister()
  .then(() => self.clients.matchAll({ type: "window" }))
  .then((tabs) => tabs.forEach((tab) => tab.navigate(tab.url)))));
`

func isDesktop(r *http.Request) bool {
	c, err := r.Cookie(desktopCookie)
	return err == nil && c.Value == "macos"
}

// fullscreenMarker starts a page loaded in full screen without the traffic-light padding; the
// native observer (trafficlights_darwin.go) keeps it in step after that.
const fullscreenMarker = `<script>document.documentElement.toggleAttribute("data-fullscreen", true);</script>`

// desktopShellHandler wraps the app shell (server.Config.WrapStatic). The splash opens /desktop:
// remember the shell in a cookie so reloads keep desktop mode. web is the embedded web app;
// fullscreen reports whether the window is in full screen.
func desktopShellHandler(web fs.FS, fullscreen func() bool) func(http.Handler) http.Handler {
	archMarker := `<script>document.documentElement.dataset.desktopArch = "` + machineArch() + `";</script>`
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/desktop":
				http.SetCookie(w, &http.Cookie{Name: desktopCookie, Value: "macos", Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode})
				http.Redirect(w, r, "/", http.StatusFound)
			case !isDesktop(r) || r.Method != http.MethodGet:
				next.ServeHTTP(w, r)
			case r.URL.Path == "/sw.js":
				w.Header().Set("Content-Type", "text/javascript")
				w.Header().Set("Cache-Control", "no-cache")
				_, _ = w.Write([]byte(noServiceWorker))
			case isPage(web, r.URL.Path):
				page, err := fs.ReadFile(web, "index.html")
				if err != nil {
					next.ServeHTTP(w, r)
					return
				}
				marker := desktopShell + archMarker
				if fullscreen() {
					marker += fullscreenMarker
				}
				page = []byte(strings.Replace(string(page), "<head>", "<head>"+marker, 1))
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Header().Set("Cache-Control", "no-cache")
				_, _ = w.Write(page)
			default:
				next.ServeHTTP(w, r)
			}
		})
	}
}

// isPage: the SPA answers p with index.html (static.SPA): the root or an extension-less path
// that is no embedded file and no daemon route.
func isPage(web fs.FS, p string) bool {
	if p == "/" || p == "/index.html" {
		return true
	}
	if static.IsDaemonPath(p) || path.Ext(p) != "" {
		return false
	}
	_, err := fs.Stat(web, strings.TrimPrefix(p, "/"))
	return err != nil
}
