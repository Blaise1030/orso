package preview

// The preview bridge in every HTML page the preview serves (src/preview/mod.rs bridge_script,
// with_bridge): the same script `orso()` injects in `astro dev`, so a site works with orso
// without adding it to its config. A page that already carries the bridge is left as it is.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
)

// bridgeMark is in every version of bridge.js: a page carrying it (a site with `orso()`) needs
// no second copy.
var bridgeMark = []byte("orso:preview")

// bridgePageLimit: the largest HTML page the preview serves (it reads the page whole to add the
// bridge); a bigger one is a 502.
const bridgePageLimit = 16 << 20

// BridgeScript is `previewBridge` from packages/astro/src/index.js: capture.js then bridge.js
// (sources) in one function, talking only to origins.
func BridgeScript(sources string, origins []string) string {
	if origins == nil {
		origins = []string{}
	}
	list, _ := json.Marshal(origins)
	return "(() => {\nconst __orsoAppOrigins = " + string(list) + ";\n" + sources + "\n})();"
}

// withBridge: html with <script>{script}</script> right after its <head> tag; false when it
// has no <head> or already carries the bridge.
func withBridge(html []byte, script string) ([]byte, bool) {
	if bytes.Contains(html, bridgeMark) {
		return nil, false
	}
	at, ok := afterHeadTag(html)
	if !ok {
		return nil, false
	}
	out := make([]byte, 0, len(html)+len(script)+17)
	out = append(out, html[:at]...)
	out = append(out, "<script>"...)
	out = append(out, script...)
	out = append(out, "</script>"...)
	return append(out, html[at:]...), true
}

// afterHeadTag: the index just past the first <head …> tag (any case; not <header>).
func afterHeadTag(html []byte) (int, bool) {
	lower := bytes.ToLower(html)
	from := 0
	for {
		i := bytes.Index(lower[from:], []byte("<head"))
		if i < 0 {
			return 0, false
		}
		start := from + i
		if start+5 >= len(lower) {
			return 0, false
		}
		switch c := lower[start+5]; {
		case c == '>':
			return start + 6, true
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '/':
			end := bytes.IndexByte(lower[start:], '>')
			if end < 0 {
				return 0, false
			}
			return start + end + 1, true
		}
		from = start + 5
	}
}

// wantsBridge: a full HTML page, a 200 or error (4xx/5xx) HTML answer to a GET that isn't
// compressed. Error pages count: a site's own 404 page is a page the person can see.
func wantsBridge(res *http.Response) bool {
	media, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	ok := res.StatusCode == http.StatusOK || res.StatusCode >= http.StatusBadRequest
	return res.Request != nil && res.Request.Method == http.MethodGet && ok &&
		media == "text/html" && res.Header.Get("Content-Encoding") == ""
}

// addBridge puts the bridge into res's page (see withBridge).
func addBridge(res *http.Response, script string) error {
	body, err := io.ReadAll(io.LimitReader(res.Body, bridgePageLimit+1))
	res.Body.Close()
	if err != nil {
		return fmt.Errorf("preview page could not be read: %w", err)
	}
	if len(body) > bridgePageLimit {
		// The body is partly read by now; say so rather than send a truncated page.
		return fmt.Errorf("preview page is larger than %d bytes", bridgePageLimit)
	}
	if page, ok := withBridge(body, script); ok {
		body = page
	}
	res.Body = io.NopCloser(bytes.NewReader(body))
	res.ContentLength = int64(len(body))
	res.Header.Set("Content-Length", strconv.Itoa(len(body)))
	return nil
}
