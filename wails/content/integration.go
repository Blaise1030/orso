package content

// The client for the `POST /__orso` endpoint the orso Astro integration mounts on a project's
// dev server (src/content/integration.rs).

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Blaise1030/orso/wails/platform"
)

// Endpoint is where to reach a project's running integration. Token authenticates the daemon
// to the dev server, so it never goes into an error message.
type Endpoint struct {
	URL   string
	Token string
}

const (
	tokenHeader     = "x-orso-content-token"
	endpointTimeout = 10 * time.Second
	// maxEndpointBody is the endpoint's own request cap; responses are held to the same bound.
	maxEndpointBody = 2 * 1024 * 1024
	excerptChars    = 200
)

func devserverErr(message string) *platform.Error {
	return &platform.Error{Status: http.StatusBadGateway, Code: "DEVSERVER_ERR", Message: message}
}

// integrationPatch validates the merged candidate and returns the source-preserving patched
// text. Schema issues become `invalid_schema` with `[{path, message}]` details.
func integrationPatch(ep *Endpoint, collection, source string, fields *Obj, unset []string, body *string) (string, error) {
	if fields == nil {
		fields = NewObj()
	}
	list := make([]any, len(unset))
	for i, u := range unset {
		list[i] = u
	}
	req := obj("op", "patch", "collection", collection, "source", source, "fields", fields, "unset", list)
	if body != nil {
		req.Set("body", *body)
	}
	resp, err := integrationPost(ep, req)
	if err != nil {
		return "", err
	}
	v, _ := parseJSON(resp)
	if s, ok := asStr(asObj(v).V("source")); ok {
		return s, nil
	}
	return "", devserverErr("The preview returned no patched source")
}

// integrationPreviewPath asks the running preview for the entry's site-relative path.
func integrationPreviewPath(ep *Endpoint, collection, id string, fields *Obj) (string, error) {
	if fields == nil {
		fields = NewObj()
	}
	resp, err := integrationPost(ep, obj("op", "previewPath", "collection", collection, "id", id, "fields", fields))
	if err != nil {
		return "", err
	}
	v, _ := parseJSON(resp)
	if s, ok := asStr(asObj(v).V("path")); ok && s != "" {
		return s, nil
	}
	return "", devserverErr("The preview returned no path")
}

// integrationPost makes one attempt, no retry: a save must not be applied twice.
func integrationPost(ep *Endpoint, request *Obj) ([]byte, error) {
	u, err := loopbackURL(ep.URL)
	if err != nil {
		return nil, err
	}
	payload := toJSON(request, "")
	if len(payload) > maxEndpointBody {
		e := platform.BadReq("Content exceeds 2 MiB")
		e.Status = http.StatusRequestEntityTooLarge
		return nil, e
	}
	// No proxy and no redirects: the token header must only ever reach the loopback dev server.
	client := &http.Client{
		Timeout:       endpointTimeout,
		Transport:     &http.Transport{Proxy: nil},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequest(http.MethodPost, u.String(), strings.NewReader(payload))
	if err != nil {
		return nil, devserverErr(PreviewSaveReason)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(tokenHeader, ep.Token)
	resp, err := client.Do(req)
	if err != nil {
		return nil, transportErr(err)
	}
	defer resp.Body.Close()
	tooLarge := devserverErr("The preview's response exceeds 2 MiB")
	if resp.ContentLength > maxEndpointBody {
		return nil, tooLarge
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxEndpointBody+1))
	if err != nil {
		return nil, transportErr(err)
	}
	if len(body) > maxEndpointBody {
		return nil, tooLarge
	}
	if resp.StatusCode == http.StatusOK {
		return body, nil
	}
	return nil, statusErr(resp.StatusCode, body)
}

func loopbackURL(raw string) (*url.URL, error) {
	refused := devserverErr("The preview endpoint is not on loopback")
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" {
		return nil, refused
	}
	host := u.Hostname()
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if host == "localhost" || (ip != nil && ip.IsLoopback()) {
		return u, nil
	}
	return nil, refused
}

func statusErr(status int, body []byte) error {
	v, _ := parseJSON(body)
	m := asObj(v)
	message := excerpt(strings.ToValidUTF8(string(body), "�"))
	if s, ok := asStr(m.V("message")); ok {
		message = excerpt(s)
	}
	unsupported := m.V("error") == "unsupported_collection"
	switch {
	case status == http.StatusUnprocessableEntity:
		issues := m.V("issues")
		if _, ok := asArr(issues); !ok {
			issues = []any{}
		}
		e := platform.BadReq("Content does not match the collection schema").WithReason("invalid_schema").WithDetails(issues)
		e.Status = http.StatusUnprocessableEntity
		return e
	case (status == http.StatusBadRequest || status == http.StatusNotFound) && unsupported:
		return platform.BadReq(message).WithReason("unsupported_collection")
	case status == http.StatusBadRequest:
		return platform.BadReq(message)
	case status == http.StatusUnauthorized:
		return devserverErr("The preview session changed; restart the preview to save content")
	}
	return devserverErr(fmt.Sprintf("The preview returned %d %s: %s", status, http.StatusText(status),
		excerpt(strings.ToValidUTF8(string(body), "�"))))
}

func transportErr(err error) error {
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return devserverErr("The preview did not respond within 10 seconds; restart the preview")
	}
	return devserverErr(PreviewSaveReason)
}

// excerpt keeps at most excerptChars characters, so an error never carries a whole response.
func excerpt(text string) string {
	if utf8.RuneCountInString(text) <= excerptChars {
		return text
	}
	return string([]rune(text)[:excerptChars]) + "…"
}
