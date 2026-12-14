package main

import "C"

import (
	"log"
	"net/url"
	"os/exec"
)

// The daemon's origin and token, set before the window opens (see main).
var daemonOrigin, daemonToken string

// externalURL is what the OS gets for a link the app hands off, or "" to drop it: http(s) and
// mailto only, and a daemon page carries the token, since the browser has no session with the
// daemon (src-tauri's open_external and with_daemon_token).
func externalURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	switch u.Scheme {
	case "http", "https", "mailto":
	default:
		return ""
	}
	if daemonOrigin != "" && u.Scheme+"://"+u.Host == daemonOrigin {
		q := u.Query()
		if !q.Has("t") {
			q.Set("t", daemonToken)
			u.RawQuery = q.Encode()
		}
	}
	return u.String()
}

//export goOpenExternal
func goOpenExternal(raw *C.char) {
	target := externalURL(C.GoString(raw))
	if target == "" {
		log.Printf("orso-wails: not opening %q: unsupported scheme", C.GoString(raw))
		return
	}
	go func() {
		if err := exec.Command("open", target).Run(); err != nil {
			log.Printf("orso-wails: could not open %s: %v", target, err)
		}
	}()
}
