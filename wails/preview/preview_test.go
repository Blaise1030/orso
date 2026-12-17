package preview

// Ports of src/preview/mod.rs unit tests and tests/preview/preview.rs: each project's preview
// is a loopback port that reverse-proxies its dev server at `/`, exercised against a fake dev
// server (HTTP + WebSocket) bound to the project's port. No npm or Astro needed.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"os/exec"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

func TestPreviewPortsStayOffThePortsProjectsClaimed(t *testing.T) {
	avoid := map[int]bool{}
	var held []net.Listener
	for range 8 {
		l := must(net.Listen("tcp", "127.0.0.1:0"))
		avoid[l.Addr().(*net.TCPAddr).Port] = true
		held = append(held, l)
	}
	for _, l := range held {
		l.Close() // claimed but not listening, like a stopped project's dev port
	}
	for range 20 {
		l, port, err := bindOutside(avoid)
		if err != nil || avoid[port] {
			t.Fatal(port, err)
		}
		l.Close()
	}
}

func TestTokenQueryIsStripped(t *testing.T) {
	if got := withoutToken("t=abc&y=1&tt=2"); got != "y=1&tt=2" {
		t.Fatal(got)
	}
	if got := withoutToken("t=abc"); got != "" {
		t.Fatal(got)
	}
}

func TestCredentialsAreStripped(t *testing.T) {
	h := http.Header{}
	h.Set("Authorization", "Bearer x")
	h.Set("Cookie", "a=1; wb_session=tok; orso_preview_4000=p; b=2")
	stripCredentials(h)
	if h.Get("Authorization") != "" || h.Get("Cookie") != "a=1; b=2" {
		t.Fatal(h)
	}
	h.Set("Cookie", "wb_session=tok")
	stripCredentials(h)
	if _, ok := h["Cookie"]; ok {
		t.Fatal(h)
	}
}

func TestUpgradeDetection(t *testing.T) {
	h := http.Header{}
	h.Set("Upgrade", "websocket")
	if isUpgrade(h) {
		t.Fatal("no Connection: upgrade")
	}
	h.Set("Connection", "keep-alive, Upgrade")
	if !isUpgrade(h) {
		t.Fatal("not detected")
	}
}

func TestLegacyPaths(t *testing.T) {
	for _, c := range []struct{ in, id, rest string }{
		{"/preview/site", "site", ""}, {"/preview/site/", "site", ""}, {"/preview/site/a/b.js", "site", "a/b.js"},
	} {
		if id, rest, ok := legacyPath(c.in); !ok || id != c.id || rest != c.rest {
			t.Fatal(c.in, id, rest)
		}
	}
	for _, in := range []string{"/preview/", "/other/site"} {
		if _, _, ok := legacyPath(in); ok {
			t.Fatal(in)
		}
	}
}

func TestHostNames(t *testing.T) {
	for in, want := range map[string]string{"orso.localhost:7800": "orso.localhost", "127.0.0.1": "127.0.0.1", "[::1]:7800": "[::1]"} {
		if got := hostName(in); got != want {
			t.Fatal(in, got)
		}
	}
}

func TestAppOriginsCoverLoopbackNamesUIAndHostedApp(t *testing.T) {
	got := AppOrigins(Config{Port: 7800, Hostname: "orso.localhost", UIURL: "http://localhost:5173/", Origin: "https://app.example.com"})
	want := []string{"http://orso.localhost:7800", "http://127.0.0.1:7800", "http://localhost:7800", "http://[::1]:7800",
		"http://localhost:5173", "https://app.example.com"}
	if !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
}

// --- through real sockets ---

// index is deliberately hostile to rewriting: absolute root URLs, odd bytes.
const index = "<!doctype html><html><head>" +
	"<script type=\"module\" src=\"/@vite/client\"></script></head>" +
	"<body data-x='/absolute'><a href=\"/pricing\">héllo  \t wörld</a></body></html>\n"

// testBridge stands in for capture.js and bridge.js (Config.Bridge).
const testBridge = "capture()\nbridge()"

// withBridgePage: from a site with `orso()` in its config, so it carries the bridge already.
const withBridgePage = "<!doctype html><html><head><script>parent.postMessage({type:'orso:preview'})</script></head></html>"

// servedIndex is index as the preview serves it: unchanged but for the bridge after <head>.
func (e *previewEnv) servedIndex() string {
	return strings.Replace(index, "<head>", "<head><script>"+BridgeScript(testBridge, AppOrigins(e.cfg))+"</script>", 1)
}

const daemonToken = "abc123"

// frame is a received message with its frame type (text or binary).
type frame struct {
	kind byte
	data []byte
}

var frames = websocket.Codec{Unmarshal: func(data []byte, kind byte, v any) error {
	*v.(*frame) = frame{kind, append([]byte{}, data...)}
	return nil
}}

func upstream() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("x-upstream", "yes")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, index)
	})
	mux.HandleFunc("GET /no-such-page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, index)
	})
	mux.HandleFunc("GET /with-bridge", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, withBridgePage)
	})
	mux.HandleFunc("GET /@vite/client", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("x-vite", "client")
		io.WriteString(w, "import.meta.hot=true")
	})
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		headers := map[string]string{"host": r.Host}
		for k, v := range r.Header {
			headers[strings.ToLower(k)] = strings.Join(v, ", ")
		}
		json.NewEncoder(w).Encode(map[string]any{"method": r.Method, "uri": r.URL.RequestURI(),
			"headers": headers, "body": string(body)})
	})
	hmr := websocket.Server{
		Handshake: func(c *websocket.Config, r *http.Request) error {
			c.Protocol = []string{"vite-hmr"}
			return nil
		},
		Handler: func(ws *websocket.Conn) {
			r := ws.Request()
			origin, cookie := r.Header.Get("Origin"), r.Header.Get("Cookie")
			if cookie == "" {
				cookie = "-"
			}
			websocket.JSON.Send(ws, map[string]any{"type": "connected", "origin": origin, "cookie": cookie})
			for {
				var msg frame
				if err := frames.Receive(ws, &msg); err != nil {
					return
				}
				if msg.kind == websocket.TextFrame {
					websocket.Message.Send(ws, "echo:"+string(msg.data))
				} else {
					websocket.Message.Send(ws, msg.data)
				}
			}
		},
	}
	mux.Handle("GET /hmr", hmr)
	return mux
}

type previewEnv struct {
	reg     *fakeRegistry
	origins *Origins
	daemon  string // host:port
	preview string // host:port of site's origin
	access  Access
	cfg     Config
}

func (e *previewEnv) cookie() string {
	tok := ""
	if e.access.Token != nil {
		tok = *e.access.Token
	}
	return fmt.Sprintf("Cookie: orso_preview_%d=%s", e.access.Port, tok)
}

// newPreviewEnv: project site with the fake dev server on its port, the daemon routes on a real
// socket and the project's preview origin open. token "" means --no-auth.
func newPreviewEnv(t *testing.T, token string) *previewEnv {
	root := t.TempDir()
	e := &previewEnv{reg: newRegistry(), cfg: Config{Token: token, NoAuth: token == "", Bridge: testBridge}}
	p := e.reg.add(t, root, "site")
	up := &http.Server{Handler: upstream()}
	go up.Serve(must(net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p.Port))))
	t.Cleanup(func() { up.Close() })
	e.origins = NewOrigins(e.cfg, e.reg)
	t.Cleanup(e.origins.Shutdown)
	mux := http.NewServeMux()
	Register(mux, &Service{Config: e.cfg, Projects: e.reg, Origins: e.origins})
	daemon := httptest.NewServer(mux)
	t.Cleanup(daemon.Close)
	e.daemon = strings.TrimPrefix(daemon.URL, "http://")
	e.access = must(e.origins.Ensure("site"))
	e.preview = fmt.Sprintf("127.0.0.1:%d", e.access.Port)
	return e
}

type reply struct {
	status  int
	headers map[string]string
	body    string
}

func (r reply) json() map[string]any {
	var v map[string]any
	_ = json.Unmarshal([]byte(r.body), &v)
	return v
}

// raw is a minimal HTTP/1.1 client: one request, Connection: close, read to EOF.
func raw(t *testing.T, addr, method, path string, extra []string, body string) reply {
	t.Helper()
	host := "Host: localhost\r\n"
	for _, h := range extra {
		if strings.HasPrefix(h, "Host:") {
			host = ""
		}
	}
	req := fmt.Sprintf("%s %s HTTP/1.1\r\n%sConnection: close\r\n", method, path, host)
	for _, h := range extra {
		req += h + "\r\n"
	}
	req += fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body)
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second)) // an upgraded socket never closes by itself
	io.WriteString(c, req)
	buf, _ := io.ReadAll(c)
	head, rest, ok := strings.Cut(string(buf), "\r\n\r\n")
	if !ok {
		t.Fatalf("no reply: %q", buf)
	}
	lines := strings.Split(head, "\r\n")
	status, _ := strconv.Atoi(strings.Fields(lines[0])[1])
	headers := map[string]string{}
	for _, l := range lines[1:] {
		if k, v, ok := strings.Cut(l, ":"); ok {
			headers[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
		}
	}
	if headers["transfer-encoding"] == "chunked" {
		r := bufio.NewReader(strings.NewReader(rest))
		b, _ := io.ReadAll(httputil.NewChunkedReader(r))
		rest = string(b)
	}
	return reply{status, headers, rest}
}

func TestHTMLIsForwardedByteForByteAtTheOriginRootWithTheBridgeAdded(t *testing.T) {
	e := newPreviewEnv(t, "")
	if e.access.Token != nil {
		t.Fatal("token without auth")
	}
	// The site needs no `orso()`: the bridge, for this daemon's app origins, follows <head>.
	r := raw(t, e.preview, "GET", "/", nil, "")
	if r.status != 200 || r.headers["x-upstream"] != "yes" || !strings.HasPrefix(r.headers["content-type"], "text/html") || r.body != e.servedIndex() {
		t.Fatal(r)
	}
	r = raw(t, e.preview, "GET", "/@vite/client", nil, "")
	if r.status != 200 || r.headers["x-vite"] != "client" {
		t.Fatal(r)
	}
	if _, ok := r.headers["set-cookie"]; ok {
		t.Fatal(r)
	}
}

// The site's own 404 page gets the bridge too, so it can still be captured and commented on.
func TestAnHTMLErrorPageGetsTheBridgeAndKeepsItsStatus(t *testing.T) {
	e := newPreviewEnv(t, "")
	if r := raw(t, e.preview, "GET", "/no-such-page", nil, ""); r.status != 404 || r.body != e.servedIndex() {
		t.Fatal(r)
	}
}

func TestAPageWithTheBridgeAlreadyGetsNoSecondOne(t *testing.T) {
	e := newPreviewEnv(t, "")
	if r := raw(t, e.preview, "GET", "/with-bridge", nil, ""); r.status != 200 || r.body != withBridgePage {
		t.Fatal(r)
	}
}

func TestTheDevServerIsNeverAskedForCompressedBodies(t *testing.T) {
	e := newPreviewEnv(t, "")
	r := raw(t, e.preview, "GET", "/echo", []string{"Accept-Encoding: gzip, br"}, "")
	if h := r.json()["headers"].(map[string]any); r.status != 200 || h["accept-encoding"] != nil {
		t.Fatal(r)
	}
}

var wsHeaders = []string{"Upgrade: websocket", "Connection: Upgrade", "Sec-WebSocket-Version: 13",
	"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ=="}

func TestUnauthenticatedRequestsAreRefused(t *testing.T) {
	e := newPreviewEnv(t, daemonToken)
	token := *e.access.Token
	if token == daemonToken {
		t.Fatal("each origin has a token of its own")
	}
	for _, c := range []struct {
		path  string
		extra []string
		want  int
	}{
		{"/", nil, 401},
		{"/?t=wrong", nil, 401},
		{"/", []string{"Cookie: orso_preview_1=" + token}, 401}, // another origin's cookie
		{"/hmr", wsHeaders, 401},
		{"/", []string{"Host: evil.example", e.cookie()}, 403}, // DNS rebinding
		// A page on another port of the host (another preview origin, maybe a pull request
		// author's deployment): browsers send the host's cookies along, so the Origin decides.
		{"/", []string{e.cookie(), "Origin: http://localhost:4999"}, 401},
		{"/", []string{"Cookie: wb_session=" + daemonToken, "Origin: http://localhost:4999"}, 401},
		{"/hmr", append([]string{e.cookie(), "Origin: http://localhost:4999"}, wsHeaders...), 401},
		{"/", []string{e.cookie(), "Origin: http://localhost"}, 200}, // its own page
		// The app's page details show the preview's favicon and OG image with the cookie.
		{"/", []string{e.cookie(), "Sec-Fetch-Site: same-site", "Sec-Fetch-Mode: no-cors", "Sec-Fetch-Dest: image"}, 200},
		{"/", []string{e.cookie(), "Sec-Fetch-Site: same-site", "Sec-Fetch-Mode: no-cors", "Sec-Fetch-Dest: script"}, 401},
		// The app frames its preview from another port: that framed load keeps the cookie.
		{"/", []string{e.cookie(), "Sec-Fetch-Site: same-site", "Sec-Fetch-Mode: navigate", "Sec-Fetch-Dest: iframe"}, 200},
	} {
		if r := raw(t, e.preview, "GET", c.path, c.extra, ""); r.status != c.want {
			t.Errorf("%s %v: %d", c.path, c.extra, r.status)
		}
	}
}

func TestFirstLoadTokenBecomesACookieAndLeavesTheAddress(t *testing.T) {
	e := newPreviewEnv(t, daemonToken)
	token := *e.access.Token
	r := raw(t, e.preview, "GET", "/about/?x=1&t="+token+"#top", nil, "")
	if r.status != 302 || r.headers["location"] != "/about/?x=1" {
		t.Fatal(r)
	}
	c := r.headers["set-cookie"]
	if !strings.HasPrefix(c, fmt.Sprintf("orso_preview_%d=%s;", e.access.Port, token)) || !strings.Contains(c, "HttpOnly") || !strings.Contains(c, "SameSite=Lax") {
		t.Fatal(c)
	}
	if r := raw(t, e.preview, "GET", "/", []string{e.cookie()}, ""); r.status != 200 || r.body != e.servedIndex() {
		t.Fatal(r)
	}
}

func TestDaemonCredentialsAlsoOpenThePreview(t *testing.T) {
	e := newPreviewEnv(t, daemonToken)
	for _, h := range []string{"Authorization: Bearer " + daemonToken, "Cookie: wb_session=" + daemonToken} {
		if r := raw(t, e.preview, "GET", "/", []string{h}, ""); r.status != 200 {
			t.Fatal(h, r.status)
		}
	}
}

func TestRequestIsForwardedWithPathQueryAndBodyButWithoutCredentials(t *testing.T) {
	e := newPreviewEnv(t, daemonToken)
	token := *e.access.Token
	// POST is not redirected: it is forwarded with the token removed.
	r := raw(t, e.preview, "POST", "/echo?y=1&t="+token, []string{
		"Authorization: Bearer " + daemonToken,
		fmt.Sprintf("Cookie: a=1; wb_session=%s; orso_preview_%d=%s; orso_preview_9=x", daemonToken, e.access.Port, token),
		"Content-Type: text/plain",
	}, "payload")
	if r.status != 200 {
		t.Fatal(r)
	}
	v := r.json()
	h := v["headers"].(map[string]any)
	p, _ := e.reg.Get("site")
	if v["method"] != "POST" || v["uri"] != "/echo?y=1" || v["body"] != "payload" {
		t.Fatal(v)
	}
	if _, ok := h["authorization"]; ok || h["cookie"] != "a=1" || h["host"] != fmt.Sprintf("127.0.0.1:%d", p.Port) || h["x-forwarded-host"] != "localhost" {
		t.Fatal(h)
	}
}

func TestWebsocketHMRIsTunnelledWithSubprotocol(t *testing.T) {
	e := newPreviewEnv(t, daemonToken)
	cfg := must(websocket.NewConfig("ws://"+e.preview+"/hmr", "http://"+e.preview))
	cfg.Protocol = []string{"vite-hmr"}
	cfg.Header = http.Header{"Cookie": {strings.TrimPrefix(e.cookie(), "Cookie: ") + "; keep=1"}}
	ws := must(websocket.DialConfig(cfg))
	defer ws.Close()
	if ws.Config().Protocol[0] != "vite-hmr" {
		t.Fatal(ws.Config().Protocol)
	}
	var hello map[string]any
	if err := websocket.JSON.Receive(ws, &hello); err != nil {
		t.Fatal(err)
	}
	// Origin reaches the dev server untouched; the preview cookie does not.
	if hello["type"] != "connected" || hello["origin"] != "http://"+e.preview || hello["cookie"] != "keep=1" {
		t.Fatal(hello)
	}
	websocket.Message.Send(ws, "ping")
	var text string
	if websocket.Message.Receive(ws, &text); text != "echo:ping" {
		t.Fatal(text)
	}
	websocket.Message.Send(ws, []byte{0, 1, 2, 255})
	var bin []byte
	if websocket.Message.Receive(ws, &bin); !reflect.DeepEqual(bin, []byte{0, 1, 2, 255}) {
		t.Fatal(bin)
	}
}

func TestWebsocketWithForeignOriginIsRefused(t *testing.T) {
	e := newPreviewEnv(t, "")
	if r := raw(t, e.preview, "GET", "/hmr", append(wsHeaders, "Origin: https://evil.example"), ""); r.status != 403 {
		t.Fatal(r.status)
	}
}

// The 401 half (only an authenticated app gets the token) is the daemon's auth middleware.
func TestTheAppLearnsTheOriginFromTheAPI(t *testing.T) {
	e := newPreviewEnv(t, daemonToken)
	r := raw(t, e.daemon, "GET", "/api/projects/site/preview", []string{"Authorization: Bearer " + daemonToken}, "")
	if r.status != 200 || r.json()["port"] != float64(e.access.Port) || r.json()["token"] != *e.access.Token {
		t.Fatal(r)
	}
	if r := raw(t, e.daemon, "GET", "/api/projects/nope/preview", nil, ""); r.status != 404 {
		t.Fatal(r.status)
	}
}

// The 401 half (the redirect hands out a token, so it needs auth) is the daemon's middleware.
func TestOldPreviewLinksRedirectToTheOrigin(t *testing.T) {
	e := newPreviewEnv(t, daemonToken)
	r := raw(t, e.daemon, "GET", "/preview/site/about/?x=1&t="+daemonToken, []string{"Host: orso.localhost:7800"}, "")
	want := fmt.Sprintf("http://orso.localhost:%d/about/?x=1&t=%s", e.access.Port, *e.access.Token)
	if r.status != 302 || r.headers["location"] != want {
		t.Fatal(r, want)
	}
	if r := raw(t, e.daemon, "GET", "/preview/nope/", nil, ""); r.status != 404 {
		t.Fatal(r.status)
	}
}

func TestDeadDevServerIs503WhileStartingThen502(t *testing.T) {
	e := newPreviewEnv(t, "")
	e.reg.add(t, t.TempDir(), "down") // nothing listens on its port
	down := must(e.origins.Ensure("down"))
	addr := fmt.Sprintf("127.0.0.1:%d", down.Port)
	if r := raw(t, addr, "GET", "/", nil, ""); r.status != 503 || r.json()["error"].(map[string]any)["code"] != "DEVSERVER_ERR" {
		t.Fatal(r)
	}
	e.reg.SetDevserver("down", Crashed)
	if r := raw(t, addr, "GET", "/x.js", nil, ""); r.status != 502 || r.json()["error"].(map[string]any)["code"] != "DEVSERVER_ERR" {
		t.Fatal(r)
	}
}

func TestLargeRequestBodySurvivesTheProxy(t *testing.T) {
	e := newPreviewEnv(t, "")
	payload := strings.Repeat("x", 300_000)
	r := raw(t, e.preview, "POST", "/echo", nil, payload)
	if r.status != 200 || len(r.json()["body"].(string)) != len(payload) {
		t.Fatal(r.status)
	}
}

func TestReleasingAnOriginFreesItsPort(t *testing.T) {
	e := newPreviewEnv(t, "")
	if a := must(e.origins.Ensure("site")); a.Port != e.access.Port {
		t.Fatal("ensure did not reuse the open origin")
	}
	e.origins.Release("site")
	if e.origins.Port("site") != 0 {
		t.Fatal("still open")
	}
	l, err := net.Listen("tcp", e.preview)
	if err != nil {
		t.Fatal(err)
	}
	l.Close()
}

func TestSupervisionOpensTheOriginAndStoppingClosesIt(t *testing.T) {
	root := t.TempDir()
	reg, events := newRegistry(), &fakeEvents{}
	cfg := Config{Token: daemonToken}
	site := reg.add(t, root, "site")
	origins := NewOrigins(cfg, reg)
	opts := CustomOptions(func(LaunchSpec) *exec.Cmd { return exec.Command("sleep", "30") })
	d := NewDevServers(reg, events, fakeSettings{}, opts, origins)
	// Without a settings file the preview waits for setup instead of starting.
	writeFile(t, site.Dir+"/orso.yml", "{}\n")
	if err := d.Start("site"); err != nil {
		t.Fatal(err)
	}
	port := origins.Port("site")
	if port == 0 {
		t.Fatal("origin not open")
	}
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	if r := raw(t, addr, "GET", "/", nil, ""); r.status != 401 {
		t.Fatal(r.status)
	}
	d.Stop("site")
	if origins.Port("site") != 0 {
		t.Fatal("still open")
	}
	if c, err := net.Dial("tcp", addr); err == nil {
		c.Close()
		t.Fatal("port still open")
	}
}
