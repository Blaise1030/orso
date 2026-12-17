package preview

// A remote preview origin: the preview proxy with a pull request's deployment as its target. The
// deployment's host is fixed when the origin is made (EnsureRemote). Pages get the bridge like
// any preview page, so the frame can screenshot them without sharing the screen.

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

// PrivateDeploymentsEnv set to "1" lets a deployment be on a loopback or private address (tests).
const PrivateDeploymentsEnv = "ORSO_PREVIEW_PRIVATE_DEPLOYMENTS"

// publicAddress says whether ip may be dialled for a deployment: not loopback, private,
// link-local, unspecified or multicast.
func publicAddress(ip string) bool {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	a = a.Unmap()
	if a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() ||
		a.IsInterfaceLocalMulticast() || a.IsMulticast() || a.IsUnspecified() {
		return false
	}
	for _, p := range notPublic {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

// notPublic: special-purpose ranges netip has no test for (IANA registries).
var notPublic = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // carrier-grade NAT, and Tailscale's tailnets
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"), // with 255.255.255.255
	netip.MustParsePrefix("::/96"),       // IPv4-compatible
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("fec0::/10"),
}

// dialPublic refuses a connection to a non-public address. It checks the address dialled, after
// the name is resolved, so a name rebound to 127.0.0.1 is refused too.
func dialPublic(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil || !publicAddress(host) {
		return fmt.Errorf("the deployment's address %s is not public", address)
	}
	return nil
}

// remoteTransport reaches deployments on the internet: public addresses only (unless
// allowPrivate), and limits on a host that stalls.
func remoteTransport(allowPrivate bool) *http.Transport {
	d := &net.Dialer{Timeout: connectTimeout}
	if !allowPrivate {
		d.Control = dialPublic
	}
	return &http.Transport{
		DialContext:           d.DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		IdleConnTimeout:       2 * time.Second,
		DisableCompression:    true, // plain bodies, so the bridge can go into pages
	}
}

// remoteProxy forwards every request to target (scheme and host only) and to nowhere else:
// the request's own host, absolute-form target and forwarding headers are ignored, no redirect
// is followed, and a redirect to another host is refused rather than handed to the browser.
func (o *Origins) remoteProxy(target *url.URL) http.Handler {
	return &httputil.ReverseProxy{
		Transport: o.remote,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL = &url.URL{
				Scheme:   target.Scheme,
				Host:     target.Host,
				Path:     pr.In.URL.Path,
				RawPath:  pr.In.URL.RawPath,
				RawQuery: withoutToken(pr.In.URL.RawQuery),
			}
			pr.Out.Host = target.Host
			// No cookie at all: the browser's cookies for the daemon's host are orso's and the
			// user's local sites', never the deployment's. (Password-protected previews are out.)
			pr.Out.Header.Del("Cookie")
			pr.Out.Header.Del("Authorization")
			for _, h := range []string{"X-Forwarded-Host", "X-Forwarded-For", "X-Forwarded-Proto", "Forwarded"} {
				pr.Out.Header.Del(h)
			}
			// Plain bodies, so the bridge can go into pages.
			pr.Out.Header.Del("Accept-Encoding")
		},
		ModifyResponse: func(res *http.Response) error {
			// Cookies belong to the host, not the port: the deployment may not set or clear the
			// cookies of orso or the user's local sites.
			res.Header.Del("Set-Cookie")
			res.Header.Del("Clear-Site-Data")
			if res.StatusCode >= 300 && res.StatusCode < 400 {
				if err := keepRedirectOnHost(res, target); err != nil {
					return err
				}
			}
			if o.bridge != "" && res.StatusCode == http.StatusOK && wantsBridge(res) { // a refused deployment (401/403) stays bridge-free so screenshots fall back to sharing (F4.5)
				return addBridge(res, o.bridge)
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			platform.Reply(w, 0, nil, platform.DevserverErr(
				fmt.Sprintf("the preview at %s could not be shown: %v", target.Host, err)).WithStatus(http.StatusBadGateway))
		},
	}
}

// keepRedirectOnHost turns a redirect to the deployment's own host into a path on the origin,
// and refuses one to any other host.
func keepRedirectOnHost(res *http.Response, target *url.URL) error {
	loc := res.Header.Get("Location")
	if loc == "" {
		return nil
	}
	u, err := res.Request.URL.Parse(loc)
	if err != nil {
		return fmt.Errorf("redirect to an unreadable address")
	}
	// Same scheme, host and port, or the proxy (fetching target's scheme) would loop or leave.
	if u.Scheme != target.Scheme || !strings.EqualFold(u.Hostname(), target.Hostname()) || portOf(u) != portOf(target) {
		return fmt.Errorf("redirect to %s://%s refused: the preview stays on %s", u.Scheme, u.Host, target)
	}
	u.Scheme, u.Host, u.User = "", "", nil
	res.Header.Set("Location", u.String())
	return nil
}

// portOf is u's port, the scheme's default when it names none.
func portOf(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	if u.Scheme == "https" {
		return "443"
	}
	return "80"
}

// FrameRemote is the address a frame loads for change n's deployment at deployURL: its remote
// preview origin on the host the request reached the daemon by (so it is same-site with the
// app), with the origin's first-load token. "" when deployURL is not an http(s) address.
func (o *Origins) FrameRemote(r *http.Request, projectID string, n uint64, deployURL string) (string, error) {
	target, err := url.Parse(deployURL)
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" || target.User != nil {
		return "", nil
	}
	a, err := o.EnsureRemote(projectID, int(n), target)
	if err != nil {
		return "", err
	}
	host := "127.0.0.1"
	if r.Host != "" {
		host = hostName(r.Host)
	}
	// The deployment's own path too: some are served under one (GitHub Pages' pr-preview).
	u := url.URL{Scheme: "http", Host: fmt.Sprintf("%s:%d", host, a.Port), Path: target.Path, RawPath: target.RawPath}
	if u.Path == "" {
		u.Path = "/"
	}
	if a.Token != nil {
		u.RawQuery = TokenParam + "=" + *a.Token
	}
	return u.String(), nil
}
