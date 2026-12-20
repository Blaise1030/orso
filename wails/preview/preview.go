// Package preview is a Go port of src/preview: every preview is served at the root of a
// loopback origin of its own that reverse-proxies the project's dev server, behind a per-origin
// token; plus the dev server supervisor, the file watcher, snapshot builds, canvas pins and
// agent screenshots.
package preview

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

// TokenParam is the query parameter carrying a preview origin's token on first load.
const TokenParam = "t"

// CookiePrefix: browsers scope cookies by host, not port, so the port in the name keeps the
// origins on one host apart.
const CookiePrefix = "orso_preview_"

// SessionCookie is the daemon's own session cookie (src/auth.rs SESSION_COOKIE).
const SessionCookie = "wb_session"

const connectTimeout = 5 * time.Second

// Devserver states (src/projects DevserverStatus).
const (
	Starting   = "starting"
	Ready      = "ready"
	Crashed    = "crashed"
	NeedsSetup = "needsSetup"
)

// Config is the part of the daemon configuration this module reads.
type Config struct {
	Token    string // daemon token; "" when none is configured
	NoAuth   bool
	Origin   string // --origin, the hosted app
	Port     int    // daemon port
	Hostname string // daemon's own host name (orso.localhost)
	UIURL    string // --ui-url, the dev UI
	StateDir string // {projects_dir}/.orso: pins and screenshots live here
	// Bridge: capture.js, a newline, then bridge.js from the embedded integration. Every HTML
	// page the preview serves gets them (BridgeScript); "" adds nothing.
	Bridge string
}

// Project is what this module needs to know about a registered project.
type Project struct {
	ID        string
	Dir       string
	Port      int    // dev-server port
	Devserver string // Starting, Ready, Crashed or NeedsSetup
}

// Registry is the project registry seam (src/projects ProjectRegistry).
type Registry interface {
	Get(id string) (Project, bool)
	List() []Project
	// ClaimedPorts: every port a project holds or has reserved.
	ClaimedPorts() map[int]bool
	// SetDevserver records the runtime status and returns the previous status and port.
	SetDevserver(id, state string) (prevState string, prevPort int, ok bool)
	// EnsureFreePort: the project's port, bindable now; a busy one is replaced (persisted).
	EnsureFreePort(id string) (int, error)
	// SetPort points the project at another dev-server port (persisted).
	SetPort(id string, port int) error
	// Info is the project as GET /api/projects shows it (the restart route's answer).
	Info(id string) (any, error)
}

// Events is the event bus seam (src/events EventBus).
type Events interface {
	Emit(kind string, data map[string]any)
}

// Access is what the app needs to frame a preview origin.
type Access struct {
	Port  int     `json:"port"`
	Token *string `json:"token"`
}

func randomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func ctEq(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

// AppOrigins: the daemon under each loopback name, the dev UI and the hosted app.
func AppOrigins(c Config) []string {
	var out []string
	add := func(o string) {
		for _, have := range out {
			if have == o {
				return
			}
		}
		if o != "" {
			out = append(out, o)
		}
	}
	if c.Port > 0 {
		for _, host := range []string{c.Hostname, "127.0.0.1", "localhost", "[::1]"} {
			if host != "" {
				add(fmt.Sprintf("http://%s:%d", host, c.Port))
			}
		}
	}
	for _, u := range []string{c.UIURL, c.Origin} {
		add(originOf(u))
	}
	return out
}

// originOf: `scheme://authority` of an absolute URL, "" when it has none.
func originOf(u string) string {
	scheme, rest, ok := strings.Cut(strings.TrimSpace(u), "://")
	if !ok {
		return ""
	}
	authority := rest
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		authority = rest[:i]
	}
	if authority == "" {
		return ""
	}
	return strings.ToLower(scheme) + "://" + authority
}

// --- Host checks (src/auth.rs) ---------------------------------------------------------------

func hostOnly(host string) string {
	if rest, ok := strings.CutPrefix(host, "["); ok {
		h, _, _ := strings.Cut(rest, "]")
		return h
	}
	if i := strings.LastIndexByte(host, ':'); i >= 0 {
		return host[:i]
	}
	return host
}

func originHost(origin string) string {
	s := origin
	if _, rest, ok := strings.Cut(origin, "://"); ok {
		s = rest
	}
	s, _, _ = strings.Cut(s, "/")
	return hostOnly(s)
}

func hostAllowed(host, origin string) bool {
	h := strings.ToLower(hostOnly(host))
	if h == "localhost" || strings.HasSuffix(h, ".localhost") || h == "127.0.0.1" || h == "::1" {
		return true
	}
	if ip, err := netip.ParseAddr(h); err == nil && ip.IsLoopback() {
		return true
	}
	return origin != "" && strings.EqualFold(originHost(origin), h)
}

// wsOriginAllowed: a missing Origin (non-browser client) is allowed; it still needs a token.
func wsOriginAllowed(origin, configured string) bool {
	if origin == "" {
		return true
	}
	s := origin
	if _, rest, ok := strings.Cut(origin, "://"); ok {
		s = rest
	}
	s, _, _ = strings.Cut(s, "/")
	return hostAllowed(s, configured)
}

// --- One origin --------------------------------------------------------------------------------

// bindOutside listens on a free loopback port that isn't in avoid. Rejected listeners stay open
// until a port is found, so the OS doesn't offer the same one again.
func bindOutside(avoid map[int]bool) (net.Listener, int, error) {
	var rejected []net.Listener
	defer func() {
		for _, l := range rejected {
			l.Close()
		}
	}()
	for range 32 {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return nil, 0, err
		}
		port := l.Addr().(*net.TCPAddr).Port
		if !avoid[port] {
			return l, port, nil
		}
		rejected = append(rejected, l)
	}
	return nil, 0, errors.New("no free preview port outside the projects' ports")
}

// OriginServer serves an app at the root of its own loopback origin, behind the gate.
type OriginServer struct {
	port   int
	token  string
	noAuth bool
	srv    *http.Server
	done   chan struct{}
	target string // a remote origin's deployment (scheme://host), "" for a dev server's
	host   string // a remote origin's own host name (<random>.localhost), "" for a dev server's
}

// BindOrigin serves app on a free 127.0.0.1 port outside avoid, behind the preview gate.
func BindOrigin(c Config, app http.Handler, avoid map[int]bool) (*OriginServer, error) {
	l, port, err := bindOutside(avoid)
	if err != nil {
		return nil, err
	}
	o := &OriginServer{port: port, token: randomToken(), noAuth: c.NoAuth, done: make(chan struct{})}
	g := &gate{config: c, token: o.token, cookie: CookiePrefix + strconv.Itoa(port), next: app}
	o.srv = &http.Server{Handler: g}
	go func() {
		defer close(o.done)
		if err := o.srv.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
			fmt.Printf("orso: preview origin on port %d stopped: %v\n", port, err)
		}
	}()
	return o, nil
}

func (o *OriginServer) Port() int { return o.port }

func (o *OriginServer) Access() Access {
	a := Access{Port: o.port}
	if !o.noAuth {
		t := o.token
		a.Token = &t
	}
	return a
}

// Close stops serving and returns once the listener is closed. Tunnelled (hijacked)
// connections run on until either side hangs up.
func (o *OriginServer) Close() {
	_ = o.srv.Close()
	<-o.done
}

type gate struct {
	config Config
	token  string
	cookie string
	next   http.Handler
}

// ServeHTTP: Host allowlist, then auth, then credential stripping.
func (g *gate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !hostAllowed(r.Host, g.config.Origin) {
		platform.Reply(w, 0, nil, platform.Unauth("host not allowed").WithStatus(403))
		return
	}
	dropFragment(r)
	t, has := queryValue(r.URL.RawQuery, TokenParam)
	viaQuery := has && ctEq(t, g.token)
	// Cookies only from this origin's own pages: another port of the host (another preview
	// origin, maybe a pull request author's deployment) gets them sent along too.
	cookies := r.Header
	// An image may come with them too: the app shows a preview's favicon and OG image, and another
	// page learns no more from an image than its size.
	image := r.Method == http.MethodGet && r.Header.Get("Origin") == "" && r.Header.Get("Sec-Fetch-Dest") == "image"
	if !image && !platform.CookieOriginAllowed(r, g.config.Origin) {
		cookies = http.Header{"Authorization": r.Header.Values("Authorization")}
	}
	ok := g.config.NoAuth || viaQuery || daemonCredentials(cookies, g.config.Token)
	for _, c := range cookieValues(cookies, g.cookie) {
		ok = ok || ctEq(c, g.token)
	}
	if !ok {
		platform.Reply(w, 0, nil, platform.Unauth("missing or invalid preview token"))
		return
	}
	cookie := ""
	if viaQuery {
		cookie = fmt.Sprintf("%s=%s; Path=/; HttpOnly; SameSite=Lax", g.cookie, g.token)
	}
	clean := withoutToken(r.URL.RawQuery)
	// A page load that carried the token is sent on without it, so the site never sees it.
	if viaQuery && (r.Method == http.MethodGet || r.Method == http.MethodHead) && !isUpgrade(r.Header) {
		location := r.URL.EscapedPath()
		if location == "" {
			location = "/"
		}
		if clean != "" {
			location += "?" + clean
		}
		w.Header().Set("Location", location)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Add("Set-Cookie", cookie)
		w.WriteHeader(http.StatusFound)
		return
	}
	r.URL.RawQuery = clean
	r.RequestURI = ""
	stripCredentials(r.Header)
	if cookie != "" {
		w.Header().Add("Set-Cookie", cookie)
	}
	g.next.ServeHTTP(w, r)
}

// dropFragment: Go leaves a `#fragment` in the raw request target; hyper drops it.
func dropFragment(r *http.Request) {
	if i := strings.IndexByte(r.URL.RawQuery, '#'); i >= 0 {
		r.URL.RawQuery = r.URL.RawQuery[:i]
	}
}

// daemonCredentials: a valid daemon token as `Authorization: Bearer` or the session cookie.
func daemonCredentials(h http.Header, expected string) bool {
	if expected == "" {
		return false
	}
	if t, ok := strings.CutPrefix(h.Get("Authorization"), "Bearer "); ok && ctEq(t, expected) {
		return true
	}
	for _, c := range cookieValues(h, SessionCookie) {
		if ctEq(c, expected) {
			return true
		}
	}
	return false
}

func queryValue(rawQuery, name string) (string, bool) {
	if rawQuery == "" {
		return "", false
	}
	for _, kv := range strings.Split(rawQuery, "&") {
		if k, v, ok := strings.Cut(kv, "="); ok && k == name {
			return v, true
		}
	}
	return "", false
}

func cookieValues(h http.Header, name string) []string {
	var out []string
	for _, line := range h.Values("Cookie") {
		for _, c := range strings.Split(line, ";") {
			if k, v, ok := strings.Cut(strings.TrimSpace(c), "="); ok && k == name {
				out = append(out, v)
			}
		}
	}
	return out
}

// withoutToken: the raw query without `t=` (other parameters keep their order).
func withoutToken(rawQuery string) string {
	if rawQuery == "" {
		return ""
	}
	var kept []string
	for _, kv := range strings.Split(rawQuery, "&") {
		if !strings.HasPrefix(kv, TokenParam+"=") && kv != TokenParam {
			kept = append(kept, kv)
		}
	}
	return strings.Join(kept, "&")
}

func isUpgrade(h http.Header) bool {
	if h.Get("Upgrade") == "" {
		return false
	}
	for _, v := range h.Values("Connection") {
		for _, t := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(t), "upgrade") {
				return true
			}
		}
	}
	return false
}

// stripCredentials removes the daemon's and every preview origin's auth material.
func stripCredentials(h http.Header) {
	h.Del("Authorization")
	var kept []string
	for _, line := range h.Values("Cookie") {
		for _, c := range strings.Split(line, ";") {
			c = strings.TrimSpace(c)
			if c != "" && !strings.HasPrefix(c, SessionCookie+"=") && !strings.HasPrefix(c, CookiePrefix) {
				kept = append(kept, c)
			}
		}
	}
	h.Del("Cookie")
	if len(kept) > 0 {
		h.Set("Cookie", strings.Join(kept, "; "))
	}
}

// --- Dev-server origins ------------------------------------------------------------------------

// Origins holds the preview origin of each project whose dev server orso supervises. An origin
// lives from the first Ensure until supervision stops for good, so restarts keep the address.
type Origins struct {
	config    Config
	projects  Registry
	transport *http.Transport
	remote    *http.Transport // to pull request deployments
	bridge    string          // BridgeScript for this daemon's app origins; "" adds none

	mu   sync.Mutex
	live map[string]*OriginServer
}

func NewOrigins(c Config, projects Registry) *Origins {
	bridge := ""
	if c.Bridge != "" {
		bridge = BridgeScript(c.Bridge, AppOrigins(c))
	}
	return &Origins{
		config:   c,
		projects: projects,
		bridge:   bridge,
		transport: &http.Transport{
			DialContext:        (&net.Dialer{Timeout: connectTimeout}).DialContext,
			IdleConnTimeout:    2 * time.Second,
			DisableCompression: true, // bytes pass through as the dev server sent them
		},
		remote: remoteTransport(os.Getenv(PrivateDeploymentsEnv) == "1"),
		live:   map[string]*OriginServer{},
	}
}

// Ensure returns the project's preview origin, opened on first use.
func (o *Origins) Ensure(id string) (Access, error) {
	if _, ok := o.projects.Get(id); !ok {
		return Access{}, platform.Enoent("no such project: " + id)
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if s, ok := o.live[id]; ok {
		return s.Access(), nil
	}
	s, err := BindOrigin(o.config, o.proxy(id), o.projects.ClaimedPorts())
	if err != nil {
		return Access{}, platform.IOErr("cannot open a preview port: " + err.Error())
	}
	o.live[id] = s
	return s.Access(), nil
}

// shortcut: a pull request's origin stays open until the project's Release or daemon shutdown,
// even after the pull request closes; close it on platform.ChangeMerged or when idle if ports pile up.
// EnsureRemote returns the preview origin of pull request pr's deployment at target, opened on
// first use. The origin forwards to target's host alone, fixed here: a new head's deployment at
// another host gets a new origin and the old one closes.
func (o *Origins) EnsureRemote(projectID string, pr int, target *url.URL) (Access, error) {
	s, err := o.ensureRemote(projectID, pr, target)
	if err != nil {
		return Access{}, err
	}
	return s.Access(), nil
}

// ensureRemote is EnsureRemote returning the origin itself. A remote origin has no token: it
// serves a public deployment, and is framed from its own site (FrameRemote), where a preview
// cookie would be a third-party one.
func (o *Origins) ensureRemote(projectID string, pr int, target *url.URL) (*OriginServer, error) {
	if (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" || target.User != nil {
		return nil, platform.BadReq("a preview needs an http(s) address without credentials")
	}
	if _, ok := o.projects.Get(projectID); !ok {
		return nil, platform.Enoent("no such project: " + projectID)
	}
	key := remoteKey(projectID, pr)
	base := &url.URL{Scheme: target.Scheme, Host: target.Host}
	o.mu.Lock()
	defer o.mu.Unlock()
	if s, ok := o.live[key]; ok {
		if s.target == base.String() {
			return s, nil
		}
		s.Close()
		delete(o.live, key)
	}
	c := o.config
	c.NoAuth = true
	s, err := BindOrigin(c, o.remoteProxy(base), o.projects.ClaimedPorts())
	if err != nil {
		return nil, platform.IOErr("cannot open a preview port: " + err.Error())
	}
	s.target = base.String()
	// Its own host, so its own cookie jar: browsers share cookies across ports (#425).
	s.host = randomToken()[:20] + ".localhost"
	o.live[key] = s
	return s, nil
}

// remoteKey keys a pull request's origin; a project id has no '#', so it never meets a project's.
func remoteKey(projectID string, pr int) string { return projectID + "#" + strconv.Itoa(pr) }

// Port is the project's preview port, 0 when its origin isn't open.
func (o *Origins) Port(id string) int {
	o.mu.Lock()
	defer o.mu.Unlock()
	if s, ok := o.live[id]; ok {
		return s.Port()
	}
	return 0
}

// Release closes the project's origin and frees its port.
func (o *Origins) Release(id string) {
	o.mu.Lock()
	var closing []*OriginServer
	for k, s := range o.live {
		if k == id || strings.HasPrefix(k, id+"#") {
			closing = append(closing, s)
			delete(o.live, k)
		}
	}
	o.mu.Unlock()
	for _, s := range closing {
		s.Close()
	}
}

// Shutdown closes every origin.
func (o *Origins) Shutdown() {
	o.mu.Lock()
	all := o.live
	o.live = map[string]*OriginServer{}
	o.mu.Unlock()
	for _, s := range all {
		s.Close()
	}
}

type ctxKey struct{}

// proxy forwards every request (or upgrade) to the project's dev server, path and query as sent.
// httputil.ReverseProxy drops hop-by-hop headers and splices upgraded connections byte for byte.
func (o *Origins) proxy(id string) http.Handler {
	rp := &httputil.ReverseProxy{
		Transport: o.transport,
		Rewrite: func(pr *httputil.ProxyRequest) {
			p := pr.In.Context().Value(ctxKey{}).(Project)
			pr.Out.URL.Scheme = "http"
			pr.Out.URL.Host = fmt.Sprintf("127.0.0.1:%d", p.Port)
			pr.Out.URL.RawQuery = withoutToken(pr.In.URL.RawQuery)
			// The dev server sees itself as the origin (its host check accepts loopback only).
			pr.Out.Host = pr.Out.URL.Host
			if pr.In.Host != "" {
				pr.Out.Header.Set("X-Forwarded-Host", pr.In.Host)
			}
			// The gate already did this; the proxy must hold even if mounted without it.
			stripCredentials(pr.Out.Header)
			// Plain bodies, so the bridge can go into pages (loopback: compression buys nothing).
			pr.Out.Header.Del("Accept-Encoding")
		},
		ModifyResponse: func(res *http.Response) error {
			if res.StatusCode == http.StatusServiceUnavailable && res.Header.Get("Retry-After") == "" {
				res.Header.Set("Retry-After", "1")
			}
			if o.bridge != "" && wantsBridge(res) {
				return addBridge(res, o.bridge)
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			status := http.StatusBadGateway
			// While (re)starting the preview is expected to come up shortly.
			if cur, ok := o.projects.Get(id); ok && cur.Devserver == Starting {
				status = http.StatusServiceUnavailable
			}
			platform.Reply(w, 0, nil, platform.DevserverErr(
				fmt.Sprintf("dev server for %s is not reachable: %v", id, err)).WithStatus(status))
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := o.projects.Get(id)
		if !ok {
			platform.Reply(w, 0, nil, platform.Enoent("no such project: "+id))
			return
		}
		if isUpgrade(r.Header) && !wsOriginAllowed(r.Header.Get("Origin"), o.config.Origin) {
			// Cross-site WebSocket hijacking protection, as for /ws/events.
			platform.Reply(w, 0, nil, platform.Unauth("origin not allowed").WithStatus(403))
			return
		}
		rp.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, p)))
	})
}

// --- Old links ---------------------------------------------------------------------------------

// redirectLegacy: `/preview/{id}/…` on the daemon port, where previews used to live, redirects
// to the same page on the project's own origin (with its token for the first load).
func (o *Origins) redirectLegacy(w http.ResponseWriter, r *http.Request) {
	id, rest, ok := legacyPath(r.URL.EscapedPath())
	if !ok {
		platform.Reply(w, 0, nil, platform.Enoent("no such project"))
		return
	}
	access, err := o.Ensure(id)
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	host := "127.0.0.1"
	if r.Host != "" {
		host = hostName(r.Host)
	}
	dropFragment(r)
	var query []string
	if q := withoutToken(r.URL.RawQuery); q != "" {
		query = strings.Split(q, "&")
	}
	if access.Token != nil {
		query = append(query, TokenParam+"="+*access.Token)
	}
	location := fmt.Sprintf("http://%s:%d/%s", host, access.Port, rest)
	if len(query) > 0 {
		location += "?" + strings.Join(query, "&")
	}
	w.Header().Set("Location", location)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusFound)
}

// legacyPath: `/preview/{id}[/rest]` → (id, rest).
func legacyPath(path string) (string, string, bool) {
	rest, ok := strings.CutPrefix(path, "/preview/")
	if !ok {
		return "", "", false
	}
	id, rest, _ := strings.Cut(rest, "/")
	return id, rest, id != ""
}

// hostName: a Host header without its port (`[::1]` keeps its brackets).
func hostName(host string) string {
	if strings.HasPrefix(host, "[") {
		if i := strings.IndexByte(host, ']'); i >= 0 {
			return host[:i+1]
		}
		return host
	}
	if i := strings.LastIndexByte(host, ':'); i >= 0 {
		return host[:i]
	}
	return host
}
