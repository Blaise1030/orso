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
			// The gate already did this; the proxy must hold even if mounted without it.
			stripCredentials(pr.Out.Header)
			for _, h := range []string{"X-Forwarded-Host", "X-Forwarded-For", "X-Forwarded-Proto", "Forwarded"} {
				pr.Out.Header.Del(h)
			}
			// Plain bodies, so the bridge can go into pages.
			pr.Out.Header.Del("Accept-Encoding")
		},
		ModifyResponse: func(res *http.Response) error {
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
