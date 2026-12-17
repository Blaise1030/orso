package preview

// A remote preview origin: the preview proxy with a pull request's deployment as its target. The
// deployment's host is fixed when the origin is made (EnsureRemote). Pages get the bridge like
// any preview page, so the frame can screenshot them without sharing the screen.

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/Blaise1030/orso/wails/platform"
)

// remoteProxy forwards every request to target (scheme and host only) and to nowhere else:
// the request's own host, absolute-form target and forwarding headers are ignored, no redirect
// is followed, and a redirect to another host is refused rather than handed to the browser.
func (o *Origins) remoteProxy(target *url.URL) http.Handler {
	return &httputil.ReverseProxy{
		Transport: o.transport,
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
			if o.bridge != "" && wantsBridge(res) {
				return addBridge(res, o.bridge)
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			platform.Reply(w, 0, nil, platform.DevserverErr(
				fmt.Sprintf("the preview at %s did not answer: %v", target.Host, err)).WithStatus(http.StatusBadGateway))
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
	if !strings.EqualFold(u.Host, target.Host) {
		return fmt.Errorf("redirect to %s refused: it is not %s", u.Host, target.Host)
	}
	u.Scheme, u.Host, u.User = "", "", nil
	res.Header.Set("Location", u.String())
	return nil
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
	u := fmt.Sprintf("http://%s:%d/", host, a.Port)
	if a.Token != nil {
		u += "?" + TokenParam + "=" + *a.Token
	}
	return u, nil
}
