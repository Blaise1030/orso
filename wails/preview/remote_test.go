package preview

// A remote preview origin: a pull request's deployment framed through the daemon, so the bridge
// can be added to its pages. The deployment is a real HTTP server on loopback.

import (
	"compress/gzip"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

type remoteEnv struct {
	*previewEnv
	deploy *httptest.Server
	other  *httptest.Server // another host: must never be reached
	hits   atomic.Int32     // requests the other host saw
	remote Access
	addr   string
}

func newRemoteEnv(t *testing.T, daemonTok string) *remoteEnv {
	t.Setenv(PrivateDeploymentsEnv, "1") // the test deployments are on loopback
	e := &remoteEnv{previewEnv: newPreviewEnv(t, daemonTok)}
	e.other = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.hits.Add(1)
	}))
	t.Cleanup(e.other.Close)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		page := `<!doctype html><html><head><link rel="stylesheet" href="style.css"></head><body><img src="/logo.png"></body></html>`
		// Like real hosts (Pages, Netlify, Vercel): compressed whenever the client accepts it.
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			w.Header().Set("Content-Encoding", "gzip")
			gz := gzip.NewWriter(w)
			fmt.Fprint(gz, page)
			gz.Close()
			return
		}
		fmt.Fprint(w, page)
	})
	mux.HandleFunc("GET /about/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><head></head><body>about `+r.URL.RawQuery+`</body></html>`)
	})
	mux.HandleFunc("GET /style.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		fmt.Fprint(w, "<head>body{}")
	})
	mux.HandleFunc("GET /locked", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(401)
		fmt.Fprint(w, "<html><head></head><body>Password required</body></html>")
	})
	mux.HandleFunc("GET /forbidden", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(403)
		fmt.Fprint(w, "<html><head></head><body>Password required</body></html>")
	})
	mux.HandleFunc("GET /to-other", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, e.other.URL+"/landed", http.StatusFound)
	})
	mux.HandleFunc("GET /to-self", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://"+r.Host+"/about/?x=1", http.StatusFound)
	})
	mux.HandleFunc("GET /sets-cookie", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Set-Cookie", "wb_session=x; Path=/")
		w.Header().Set("Clear-Site-Data", `"cookies"`)
		fmt.Fprint(w, "ok")
	})
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "host=%s uri=%s auth=%q cookie=%q xfh=%q", r.Host, r.RequestURI,
			r.Header.Get("Authorization"), r.Header.Get("Cookie"), r.Header.Get("X-Forwarded-Host"))
	})
	e.deploy = httptest.NewServer(mux)
	t.Cleanup(e.deploy.Close)
	e.remote = must(e.origins.EnsureRemote("site", 7, must(url.Parse(e.deploy.URL))))
	if e.remote.Port == 0 {
		t.Fatal("no remote origin was opened")
	}
	e.addr = fmt.Sprintf("127.0.0.1:%d", e.remote.Port)
	return e
}

func (e *remoteEnv) cookieHeader() string {
	if e.remote.Token == nil {
		return ""
	}
	return fmt.Sprintf("Cookie: orso_preview_%d=%s", e.remote.Port, *e.remote.Token)
}

// Catches: a remote origin that is not at the deployment, or pages that reach the frame without
// the bridge (every screenshot would then ask to share the screen).
func TestRemotePreviewForwardsPathsAndAddsTheBridgeToPages(t *testing.T) {
	e := newRemoteEnv(t, "")
	// The browser accepts compressed pages; the bridge still has to go into a plain one.
	home := raw(t, e.addr, "GET", "/", []string{"Accept-Encoding: gzip, deflate, br"}, "")
	if home.status != 200 || home.headers["content-encoding"] != "" || !strings.Contains(home.body, "capture()") ||
		!strings.Contains(home.body, "<head><script>"+BridgeScript(testBridge, AppOrigins(e.cfg))+"</script><link") {
		t.Fatal(home)
	}
	about := raw(t, e.addr, "GET", "/about/?q=1", nil, "")
	if about.status != 200 || !strings.Contains(about.body, "about q=1") || !strings.Contains(about.body, "capture()") {
		t.Fatal(about)
	}
	// Other assets pass untouched, even when their text looks like a <head>.
	css := raw(t, e.addr, "GET", "/style.css", nil, "")
	if css.status != 200 || css.body != "<head>body{}" {
		t.Fatal(css)
	}
}

// Catches: a deployment's 401 or 403 shown with the bridge (the page would claim self-capture
// works on a password page) or rewritten into something else.
func TestRemotePreviewShowsTheDeploymentsRefusalWithoutTheBridge(t *testing.T) {
	e := newRemoteEnv(t, "")
	for path, status := range map[string]int{"/locked": 401, "/forbidden": 403} {
		r := raw(t, e.addr, "GET", path, nil, "")
		if r.status != status || !strings.Contains(r.body, "Password required") || strings.Contains(r.body, "capture()") {
			t.Fatal(path, r)
		}
	}
}

// Catches: a deployment address that is, or later resolves to (DNS rebinding), a loopback or
// private address: the proxy would hand a pull request author's page the reviewer's local and
// LAN services.
func TestRemotePreviewRefusesLoopbackAndPrivateAddresses(t *testing.T) {
	e := newPreviewEnv(t, "")
	var hits atomic.Int32
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	t.Cleanup(local.Close)
	a := must(e.origins.EnsureRemote("site", 7, must(url.Parse(local.URL))))
	r := raw(t, fmt.Sprintf("127.0.0.1:%d", a.Port), "GET", "/", nil, "")
	if r.status != 502 || hits.Load() != 0 {
		t.Fatal(r, hits.Load())
	}
	for _, ip := range []string{"127.0.0.1", "::1", "10.0.0.5", "192.168.1.1", "172.16.0.1", "169.254.169.254", "0.0.0.0", "fd00::1", "::ffff:127.0.0.1",
		"100.100.100.100", "0.1.2.3", "192.0.0.8", "198.18.0.1", "240.0.0.1", "255.255.255.255",
		"::127.0.0.1", "64:ff9b::a00:1", "fec0::1"} {
		if publicAddress(ip) {
			t.Errorf("%s counted as public", ip)
		}
	}
	for _, ip := range []string{"104.16.0.1", "2606:4700::1"} {
		if !publicAddress(ip) {
			t.Errorf("%s counted as private", ip)
		}
	}
}

// Catches: a proxy that dials an https deployment over plain http, or sends it the wrong Host
// (real pull request previews are https, on a shared host that routes by name).
func TestRemotePreviewReachesAnHTTPSDeploymentByItsName(t *testing.T) {
	e := newRemoteEnv(t, "")
	tls := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "tls=%v host=%s", r.TLS != nil, r.Host)
	}))
	t.Cleanup(tls.Close)
	e.origins.remote.TLSClientConfig = tls.Client().Transport.(*http.Transport).TLSClientConfig
	target := must(url.Parse(tls.URL))
	a := must(e.origins.EnsureRemote("site", 9, target))
	r := raw(t, fmt.Sprintf("127.0.0.1:%d", a.Port), "GET", "/", nil, "")
	if r.status != 200 || r.body != "tls=true host="+target.Host {
		t.Fatal(r)
	}
}

// Catches: SSRF past the fixed host, through a request line naming another host or a Host header.
func TestRemotePreviewOnlyEverReachesTheHostItWasMadeFor(t *testing.T) {
	e := newRemoteEnv(t, "")
	otherHost := strings.TrimPrefix(e.other.URL, "http://")
	deployHost := strings.TrimPrefix(e.deploy.URL, "http://")
	for _, c := range []struct {
		path  string
		extra []string
	}{
		{e.other.URL + "/echo", nil},              // absolute-form request target
		{"/echo", []string{"Host: " + otherHost}}, // a Host header naming it
		{"/echo", []string{"X-Forwarded-Host: " + otherHost}},
	} {
		r := raw(t, e.addr, "GET", c.path, c.extra, "")
		if r.status == 200 && !strings.HasPrefix(r.body, "host="+deployHost+" ") {
			t.Errorf("%s %v went elsewhere: %s", c.path, c.extra, r.body)
		}
	}
	if n := e.hits.Load(); n != 0 {
		t.Fatalf("the other host was reached %d times", n)
	}
}

// Catches: following a redirect to another host (or handing it to the browser to follow in the
// orso origin's name), and a same-host redirect that leaves the proxy.
func TestRemotePreviewFollowsNoRedirectToAnotherHost(t *testing.T) {
	e := newRemoteEnv(t, "")
	r := raw(t, e.addr, "GET", "/to-other", nil, "")
	if r.status != 502 || r.headers["location"] != "" || e.hits.Load() != 0 {
		t.Fatal(r, e.hits.Load())
	}
	// Its own host stays on the proxy: the Location is rewritten to the same path.
	r = raw(t, e.addr, "GET", "/to-self", nil, "")
	if r.status != 302 || r.headers["location"] != "/about/?x=1" {
		t.Fatal(r)
	}
}

// Catches: orso's token, or any cookie the browser holds for the preview's host, reaching the
// deployment, which any pull request author can point at a server of their own; the deployment
// setting or clearing cookies; and a remote origin asking for a token its frame can't keep (#425).
func TestRemotePreviewForwardsNoCookieOrTokenAndSetsNone(t *testing.T) {
	e := newRemoteEnv(t, daemonToken)
	if e.remote.Token != nil {
		t.Fatal("a remote origin has a token")
	}
	cookies := fmt.Sprintf("Cookie: sess=local-app; wb_session=%s; orso_preview_9=x", daemonToken)
	r := raw(t, e.addr, "GET", "/echo?keep=1", []string{"Authorization: Bearer " + daemonToken, cookies}, "")
	for _, secret := range []string{daemonToken, "orso_preview", "wb_session", "local-app"} {
		if strings.Contains(r.body, secret) {
			t.Fatalf("%q reached the deployment: %s", secret, r.body)
		}
	}
	if r.status != 200 || !strings.Contains(r.body, `cookie=""`) || !strings.Contains(r.body, "uri=/echo?keep=1") {
		t.Fatal(r)
	}
	set := raw(t, e.addr, "GET", "/sets-cookie", []string{cookies}, "")
	if set.status != 200 || set.headers["set-cookie"] != "" || set.headers["clear-site-data"] != "" {
		t.Fatal(set)
	}
}

// Catches: a target that is not a plain http(s) host, a second origin per pull request, and an
// origin that keeps the old deployment's host when the head moves.
func TestEnsureRemoteChecksTheTargetAndReusesOrReplacesTheOrigin(t *testing.T) {
	e := newRemoteEnv(t, "")
	for _, bad := range []string{"file:///etc/passwd", "javascript:alert(1)", "http://", "http://u:p@example.com/", "//example.com"} {
		if _, err := e.origins.EnsureRemote("site", 8, must(url.Parse(bad))); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, err := e.origins.EnsureRemote("nope", 7, must(url.Parse(e.deploy.URL))); err == nil {
		t.Error("unknown project accepted")
	}
	// Same deployment, same origin (any path on it).
	if a := must(e.origins.EnsureRemote("site", 7, must(url.Parse(e.deploy.URL+"/x")))); a.Port != e.remote.Port {
		t.Fatal("not reused")
	}
	// A new head's deployment lives elsewhere: a new origin, and the old one is closed.
	a := must(e.origins.EnsureRemote("site", 7, must(url.Parse(e.other.URL))))
	if a.Port == 0 || a.Port == e.remote.Port {
		t.Fatal("old origin kept")
	}
	if r := raw(t, fmt.Sprintf("127.0.0.1:%d", a.Port), "GET", "/echo", nil, ""); e.hits.Load() != 1 || r.status != 200 {
		t.Fatal(r, e.hits.Load())
	}
	// Releasing the project closes its pull request origins too.
	e.origins.Release("site")
	if _, err := raw2(a.Port); err == nil {
		t.Fatal("remote origin still open after Release")
	}
}

// Catches: a same-host redirect refused for naming the default port, and an http deployment's
// upgrade to https rewritten to a path (the proxy would fetch over http again: a redirect loop).
func TestKeepRedirectOnHostComparesSchemeAndPort(t *testing.T) {
	target := must(url.Parse("https://pr-7.site.test"))
	for loc, want := range map[string]string{
		"https://pr-7.site.test:443/x?y=1": "/x?y=1",
		"https://PR-7.site.test/x":         "/x",
		"/x":                               "/x",
		"http://pr-7.site.test/x":          "",
		"https://pr-7.site.test:8443/x":    "",
		"https://other.test/x":             "",
	} {
		res := &http.Response{Header: http.Header{"Location": {loc}}, Request: &http.Request{URL: must(url.Parse("https://pr-7.site.test/a"))}}
		err := keepRedirectOnHost(res, target)
		if got := res.Header.Get("Location"); (want == "") != (err != nil) || (want != "" && got != want) {
			t.Errorf("%s: %q, %v; want %q", loc, got, err, want)
		}
	}
}

func raw2(port int) (*http.Response, error) {
	return http.Get(fmt.Sprintf("http://127.0.0.1:%d/", port))
}

// Catches: a frame address on the app's host (the pull request's script would share the cookie
// jar of every app on it, #425), a host shared by two pull requests, a first-load token, a
// deployment's path dropped, or a non-http deployment URL getting an origin.
func TestFrameRemoteAddressesTheOriginOnAHostOfItsOwn(t *testing.T) {
	e := newRemoteEnv(t, daemonToken)
	req := httptest.NewRequest("GET", "http://orso.localhost:7800/api/x", nil)
	got := must(url.Parse(must(e.origins.FrameRemote(req, "site", 7, e.deploy.URL))))
	if !strings.HasSuffix(got.Hostname(), ".localhost") || got.Hostname() == "orso.localhost" ||
		got.Port() != strconv.Itoa(e.remote.Port) || got.Path != "/" || got.RawQuery != "" {
		t.Fatal(got)
	}
	// It serves under that name: hostAllowed takes any *.localhost one.
	if r := raw(t, e.addr, "GET", "/about/", []string{"Host: " + got.Host}, ""); r.status != 200 {
		t.Fatal(r)
	}
	other := must(url.Parse(must(e.origins.FrameRemote(req, "site", 8, e.deploy.URL))))
	if other.Hostname() == got.Hostname() {
		t.Fatal("two pull requests share a host:", other.Hostname())
	}
	// A deployment served under a path (GitHub Pages' pr-preview, say) opens at that path.
	if p := must(url.Parse(must(e.origins.FrameRemote(req, "site", 7, e.deploy.URL+"/sites/pr-3/")))); p.Host != got.Host || p.Path != "/sites/pr-3/" {
		t.Fatal(p)
	}
	if got := must(e.origins.FrameRemote(req, "site", 7, "javascript:alert(1)")); got != "" {
		t.Fatal(got)
	}
}
