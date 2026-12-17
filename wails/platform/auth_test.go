package platform

// Port of the #[cfg(test)] block in src/auth.rs and the auth/Host cases of tests/health.rs,
// run against the two middlewares around a stand-in router (health + an ENOENT fallback).

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHostAllowlist(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost:7800": true, "foo.localhost": true, "127.0.0.1:1": true, "[::1]:7800": true,
		"evil.com": false, "[::ffff:127.0.0.1]": false, "127.0.0.2": true,
	} {
		if hostAllowed(host, "") != want {
			t.Errorf("%s: want %v", host, want)
		}
	}
	if !hostAllowed("app.example.com", "https://app.example.com") || hostAllowed("other.example.com", "https://app.example.com") {
		t.Error("origin")
	}
}

func TestWSOriginAllowlist(t *testing.T) {
	s := func(v string) *string { return &v }
	cfg := "https://app.example.com"
	if !WSOriginAllowed(nil, "") ||
		!WSOriginAllowed(s("http://127.0.0.1:7800"), "") ||
		!WSOriginAllowed(s("http://localhost:5173"), "") ||
		!WSOriginAllowed(s("http://[::1]:7800"), "") ||
		!WSOriginAllowed(s("https://app.example.com"), cfg) ||
		WSOriginAllowed(s("https://evil.com"), cfg) ||
		WSOriginAllowed(s("https://evil.com"), "") ||
		WSOriginAllowed(s("null"), "") {
		t.Fatal("ws origin allowlist")
	}
}

// app mirrors the Rust router's order: Host check, then token auth, then routes.
func app(noAuth bool, token, origin string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		Reply(w, 200, map[string]string{"status": "ok"}, nil)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			w.WriteHeader(200)
			return
		}
		Reply(w, 0, nil, Enoent("no such route"))
	})
	shell := func(method, path string) bool { return method == "GET" && path == "/" }
	return CheckHost(origin, RequireAuth(AuthConfig{Origin: origin, NoAuth: noAuth, Token: token}, shell, mux))
}

func serve(h http.Handler, host, uri string, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", uri, nil)
	r.Host = host
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Add(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func errCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct{ Error struct{ Code string } }
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("%v: %s", err, w.Body)
	}
	return body.Error.Code
}

func TestHealthNeedsNoAuthEvenWhenAuthEnabled(t *testing.T) {
	if w := serve(app(false, "abc123", ""), "localhost:7800", "/api/health"); w.Code != 200 {
		t.Fatal(w.Code)
	}
}

func TestProtectedRouteWithoutTokenIsUnauthEnvelope(t *testing.T) {
	w := serve(app(false, "abc123", ""), "localhost:7800", "/api/nope")
	if w.Code != 401 || errCode(t, w) != "UNAUTH" {
		t.Fatal(w.Code, w.Body)
	}
}

func TestBearerTokenIsAccepted(t *testing.T) {
	// passes auth, then hits the fallback 404
	if w := serve(app(false, "abc123", ""), "localhost", "/api/nope", "Authorization", "Bearer abc123"); w.Code != 404 {
		t.Fatal(w.Code)
	}
}

func TestWrongBearerTokenIsRejected(t *testing.T) {
	if w := serve(app(false, "abc123", ""), "localhost", "/api/nope", "Authorization", "Bearer beef"); w.Code != 401 {
		t.Fatal(w.Code)
	}
}

func TestQueryTokenSetsSessionCookieAndCookieAuthenticates(t *testing.T) {
	h := app(false, "abc123", "")
	w := serve(h, "localhost:7800", "/?t=abc123")
	if c := w.Header().Get("Set-Cookie"); !strings.HasPrefix(c, "wb_session=abc123") {
		t.Fatal(c)
	}
	if w := serve(h, "localhost", "/api/nope", "Cookie", "wb_session=abc123"); w.Code != 404 {
		t.Fatal(w.Code) // authenticated, no such API route
	}
	if w := serve(h, "localhost", "/?t=nope"); w.Code != 200 || w.Header().Get("Set-Cookie") != "" {
		t.Fatal("public shell with a wrong token", w.Code)
	}
}

// Catches: a page on another port of the same host (a preview origin, whose page may be a pull
// request author's deployment) riding the session cookie into the API: browsers ignore the port
// for SameSite, so only the Origin tells it apart.
func TestSessionCookieIsRefusedFromAnotherOrigin(t *testing.T) {
	h := app(false, "abc123", "https://app.example.com")
	for _, c := range []struct {
		host, origin string
		want         int
	}{
		{"127.0.0.1:7800", "http://127.0.0.1:5999", 401}, // a preview origin of the daemon's host
		{"127.0.0.1:7800", "http://localhost:7800", 401},
		{"127.0.0.1:7800", "null", 401},
		{"127.0.0.1:7800", "http://127.0.0.1:7800", 404},   // the app itself: authenticated
		{"localhost:5173", "http://localhost:5173", 404},   // the dev server's proxy keeps the Host
		{"127.0.0.1:7800", "https://app.example.com", 404}, // the configured hosted app
	} {
		w := serve(h, c.host, "/api/nope", "Cookie", "wb_session=abc123", "Origin", c.origin)
		if w.Code != c.want {
			t.Errorf("%s from %s: %d, want %d", c.host, c.origin, w.Code, c.want)
		}
	}
	// A GET carries no Origin; Fetch Metadata still tells another site's <img> from a navigation.
	if w := serve(h, "127.0.0.1:7800", "/api/nope", "Cookie", "wb_session=abc123", "Sec-Fetch-Site", "same-site", "Sec-Fetch-Mode", "no-cors"); w.Code != 401 {
		t.Fatal("same-site image", w.Code)
	}
	if w := serve(h, "127.0.0.1:7800", "/api/nope", "Cookie", "wb_session=abc123", "Sec-Fetch-Site", "same-site", "Sec-Fetch-Mode", "navigate"); w.Code != 404 {
		t.Fatal("navigation", w.Code)
	}
	// A page on another port framing the app (clickjacking) is a navigation too, but not a top-level one.
	for _, dest := range []string{"iframe", "frame", "embed", "object"} {
		if w := serve(h, "127.0.0.1:7800", "/api/nope", "Cookie", "wb_session=abc123", "Sec-Fetch-Site", "same-site", "Sec-Fetch-Mode", "navigate", "Sec-Fetch-Dest", dest); w.Code != 401 {
			t.Fatal("framed by another site", dest, w.Code)
		}
	}
	if w := serve(h, "127.0.0.1:7800", "/api/nope", "Cookie", "wb_session=abc123", "Sec-Fetch-Site", "same-origin", "Sec-Fetch-Mode", "navigate", "Sec-Fetch-Dest", "iframe"); w.Code == 401 {
		t.Fatal("framed by the app itself", w.Code)
	}
	// The token itself is no cookie a page gets for free: it still works from anywhere.
	if w := serve(h, "127.0.0.1:7800", "/api/nope", "Authorization", "Bearer abc123", "Origin", "http://127.0.0.1:5999"); w.Code != 404 {
		t.Fatal(w.Code)
	}
}

// Catches: a page on another port of the host setting "wb_session=x; Path=/api", which the
// browser then sends first, logging the user out of the API.
func TestASecondSessionCookieDoesNotShadowTheRealOne(t *testing.T) {
	h := app(false, "abc123", "")
	if w := serve(h, "localhost", "/api/nope", "Cookie", "wb_session=x; wb_session=abc123"); w.Code != 404 {
		t.Fatal(w.Code)
	}
}

func assertForbiddenUnauth(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code != 403 || errCode(t, w) != "UNAUTH" {
		t.Fatal(w.Code, w.Body)
	}
}

func TestForeignHostHeaderIsRejected(t *testing.T) {
	assertForbiddenUnauth(t, serve(app(true, "", ""), "evil.example.com", "/api/health"))
}

func TestConfiguredOriginHostIsAllowed(t *testing.T) {
	if w := serve(app(true, "", "https://app.example.com"), "app.example.com", "/api/health"); w.Code != 200 {
		t.Fatal(w.Code)
	}
}

func TestMissingHostIsRejectedEvenForHealth(t *testing.T) {
	assertForbiddenUnauth(t, serve(app(true, "", ""), "", "/api/health"))
	assertForbiddenUnauth(t, serve(app(false, "abc123", ""), "", "/api/health"))
}

func TestNonUTF8HostIsRejected(t *testing.T) {
	assertForbiddenUnauth(t, serve(app(true, "", ""), "local\xffhost", "/api/health"))
}

func TestMalformedHostsAreRejected(t *testing.T) {
	for _, host := range []string{"", "localhost.evil.com", "localhost@evil.com", "evil.com:7800", "127.0.0.1.evil.com"} {
		assertForbiddenUnauth(t, serve(app(true, "", ""), host, "/api/health"))
	}
}

func TestHookPathsSkipTheDaemonToken(t *testing.T) {
	if w := serve(app(false, "abc123", ""), "localhost", "/api/ctl/screenshot"); w.Code != 404 {
		t.Fatal(w.Code)
	}
}

func TestUpstreamErrorsAre502WithTheirCode(t *testing.T) {
	for code, e := range map[string]*Error{"AGENT_ERR": AgentErr("a"), "DEVSERVER_ERR": DevserverErr("d"), "GITHUB_ERR": GithubErr("g")} {
		if e.Status != 502 || e.Code != code {
			t.Fatal(code, e)
		}
	}
}
