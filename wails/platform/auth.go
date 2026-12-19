package platform

// Port of src/auth.rs: token auth and the Host-header allowlist.
//
// REST: "Authorization: Bearer <token>" or the wb_session cookie.
// WS / first visit: ?t=<token> (also sets the wb_session cookie).
// GET /api/health and the hook-token /api/ctl routes are exempt from token auth.

import (
	"crypto/subtle"
	"net"
	"net/http"
	"slices"
	"strings"
)

const SessionCookie = "wb_session"

const healthPath = "/api/health"

// hookPaths check the live chat's hook token themselves, not the daemon token.
var hookPaths = []string{
	"/api/ctl/preview-status",
	"/api/ctl/restart-preview",
	"/api/ctl/change-status",
	"/api/ctl/refresh-preview",
	"/api/ctl/refresh-content",
	"/api/ctl/screenshot",
	"/api/ctl/click",
	"/api/ctl/navigate",
	"/api/ctl/hover",
	"/api/ctl/type",
}

// ctEq is constant-time string equality (length is not hidden).
func ctEq(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

func hostOnly(host string) string {
	// Strip the port; handle bracketed IPv6.
	if rest, ok := strings.CutPrefix(host, "["); ok {
		h, _, _ := strings.Cut(rest, "]")
		return h
	}
	if i := strings.LastIndexByte(host, ':'); i >= 0 {
		return host[:i]
	}
	return host
}

// authority is what follows the first "://" (or all of s) up to the first "/".
func authority(s string) string {
	if parts := strings.SplitN(s, "://", 3); len(parts) > 1 {
		s = parts[1]
	}
	a, _, _ := strings.Cut(s, "/")
	return a
}

func hostAllowed(host, origin string) bool {
	h := asciiLower(hostOnly(host))
	if h == "localhost" || strings.HasSuffix(h, ".localhost") || h == "127.0.0.1" || h == "::1" {
		return true
	}
	// Rust's Ipv6Addr::is_loopback is ::1 only, so an IPv4-mapped v6 address is not loopback.
	if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() && (ip.To4() == nil || !strings.Contains(h, ":")) {
		return true
	}
	return origin != "" && asciiLower(hostOnly(authority(origin))) == h
}

// WSOriginAllowed is cross-site WebSocket hijacking protection: a browser's Origin on a WS
// upgrade must be the daemon itself, a loopback page, or the configured app origin. No Origin
// (a non-browser client) is allowed; it still needs the token.
func WSOriginAllowed(origin *string, configured string) bool {
	if origin == nil {
		return true
	}
	return hostAllowed(authority(*origin), configured)
}

// headerText is the header as text, like http::HeaderValue::to_str (visible ASCII and tab only).
func headerText(v string) (string, bool) {
	for i := 0; i < len(v); i++ {
		if c := v[i]; c != '\t' && (c < 0x20 || c > 0x7e) {
			return "", false
		}
	}
	return v, true
}

// CheckHost is DNS-rebinding protection: unknown, missing or malformed Host headers get a 403
// (fail closed).
func CheckHost(origin string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, ok := headerText(r.Host)
		if !ok || host == "" || !hostAllowed(host, origin) {
			e := Unauth("host not allowed")
			e.Status = http.StatusForbidden
			Reply(w, 0, nil, e)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func queryToken(r *http.Request) (string, bool) {
	for _, kv := range strings.Split(r.URL.RawQuery, "&") {
		if t, ok := strings.CutPrefix(kv, "t="); ok {
			return t, true
		}
	}
	return "", false
}

func bearerToken(r *http.Request) (string, bool) {
	v, ok := headerText(r.Header.Get("Authorization"))
	if !ok {
		return "", false
	}
	return strings.CutPrefix(v, "Bearer ")
}

// cookieTokens is every session cookie r carries: another page of the host may have set one
// with a narrower path, which the browser sends first.
func cookieTokens(r *http.Request) []string {
	var out []string
	for _, v := range r.Header.Values("Cookie") {
		if _, ok := headerText(v); !ok {
			continue
		}
		for _, c := range strings.Split(v, ";") {
			if t, ok := strings.CutPrefix(strings.TrimSpace(c), SessionCookie+"="); ok {
				out = append(out, t)
			}
		}
	}
	return out
}

// CookieOriginAllowed says whether a cookie may authenticate r: a browser request from
// another origin can't use it. Browsers ignore the port for SameSite, so a page on another port
// of the daemon's host (a preview origin) would otherwise send the cookie along.
func CookieOriginAllowed(r *http.Request, configured string) bool {
	vals := r.Header.Values("Origin")
	if len(vals) == 0 {
		// A GET has no Origin; Fetch Metadata tells another site's subresource from a navigation.
		site := r.Header.Get("Sec-Fetch-Site")
		return (site != "same-site" && site != "cross-site") || r.Header.Get("Sec-Fetch-Mode") == "navigate"
	}
	o := vals[0]
	if configured != "" && o == strings.TrimRight(configured, "/") {
		return true
	}
	return (strings.HasPrefix(o, "http://") || strings.HasPrefix(o, "https://")) && strings.EqualFold(authority(o), r.Host)
}

// framedByAnotherSite says whether another site is loading r as a frame. The app refuses its
// cookie then, so a page on another port (a pull request's preview) can't trick clicks onto it.
// Previews keep CookieOriginAllowed alone: the app frames them from another port on purpose.
func framedByAnotherSite(r *http.Request) bool {
	site := r.Header.Get("Sec-Fetch-Site")
	if site != "same-site" && site != "cross-site" {
		return false
	}
	switch r.Header.Get("Sec-Fetch-Dest") {
	case "iframe", "frame", "embed", "object":
		return true
	}
	return false
}

// RequireAuth is the token middleware; it passes everything through with NoAuth.
// isPublicShell says which static app-shell requests need no token (src/static.rs
// is_public_shell_request; they carry no data). A valid ?t= still mints the session cookie.
func RequireAuth(cfg AuthConfig, isPublicShell func(method, path string) bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if cfg.NoAuth || path == healthPath || slices.Contains(hookPaths, path) {
			next.ServeHTTP(w, r)
			return
		}
		if cfg.Token == "" {
			Reply(w, 0, nil, Unauth("auth token not configured"))
			return
		}
		match := func(t string, ok bool) bool { return ok && ctEq(t, cfg.Token) }
		viaQuery := match(queryToken(r))
		ok := viaQuery || match(bearerToken(r)) || (CookieOriginAllowed(r, cfg.Origin) && !framedByAnotherSite(r) && slices.ContainsFunc(cookieTokens(r), func(t string) bool { return ctEq(t, cfg.Token) }))
		if !ok && (isPublicShell == nil || !isPublicShell(r.Method, path)) {
			Reply(w, 0, nil, Unauth("missing or invalid token"))
			return
		}
		if viaQuery {
			w.Header().Add("Set-Cookie", SessionCookie+"="+cfg.Token+"; Path=/; HttpOnly; SameSite=Lax")
		}
		next.ServeHTTP(w, r)
	})
}
