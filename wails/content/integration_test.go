package content

// Port of tests/content/content_integration.rs: the /__orso client against a local fake.

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

const testToken = "test-content-token"

type recorded struct {
	method, path string
	header       http.Header
	body         []byte
}

type log struct {
	mu   sync.Mutex
	last *recorded
}

func (l *log) get() *recorded { l.mu.Lock(); defer l.mu.Unlock(); return l.last }

func fakeServer(t *testing.T, respond http.HandlerFunc) (*Endpoint, *log) {
	l := &log{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		l.mu.Lock()
		l.last = &recorded{r.Method, r.URL.Path, r.Header.Clone(), b}
		l.mu.Unlock()
		respond(w, r)
	}))
	t.Cleanup(srv.Close)
	return &Endpoint{URL: srv.URL + "/__orso", Token: testToken}, l
}

func replyJSON(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

func callPatch(ep *Endpoint) error {
	_, err := integrationPatch(ep, "blog", "old", obj("title", "Next"), nil, nil)
	return err
}

func apiErr(t *testing.T, err error) *platform.Error {
	t.Helper()
	var e *platform.Error
	if !errors.As(err, &e) {
		t.Fatalf("not an API error: %v", err)
	}
	return e
}

func (r *recorded) check(t *testing.T, want string) {
	t.Helper()
	if r.method != "POST" || r.path != "/__orso" || r.header.Get("x-orso-content-token") != testToken || r.header.Get("content-type") != "application/json" {
		t.Fatal(r.method, r.path, r.header)
	}
	eqJSON(t, js(string(r.body)), want)
}

func TestPatchPostsTheExactRequestAndReturnsTheSource(t *testing.T) {
	ep, l := fakeServer(t, replyJSON(200, `{"source":"next"}`))
	body := "Body"
	src, err := integrationPatch(ep, "blog", "old", obj("title", "Next"), []string{"draft"}, &body)
	if err != nil || src != "next" {
		t.Fatal(src, err)
	}
	l.get().check(t, `{"op":"patch","collection":"blog","source":"old","fields":{"title":"Next"},"unset":["draft"],"body":"Body"}`)
}

func TestPreviewPathPostsTheExactRequestAndReturnsThePath(t *testing.T) {
	ep, l := fakeServer(t, replyJSON(200, `{"path":"/blog/welcome/"}`))
	p, err := integrationPreviewPath(ep, "blog", "welcome", obj("title", "Next"))
	if err != nil || p != "/blog/welcome/" {
		t.Fatal(p, err)
	}
	l.get().check(t, `{"op":"previewPath","collection":"blog","id":"welcome","fields":{"title":"Next"}}`)
}

func TestPatchOmitsBodyWhenNone(t *testing.T) {
	ep, l := fakeServer(t, replyJSON(200, `{"source":"next"}`))
	if err := callPatch(ep); err != nil {
		t.Fatal(err)
	}
	l.get().check(t, `{"op":"patch","collection":"blog","source":"old","fields":{"title":"Next"},"unset":[]}`)
}

func TestOkWithoutAStringSourceIsADevserverError(t *testing.T) {
	for _, b := range []string{`{}`, `{"source":1}`, `["next"]`} {
		ep, _ := fakeServer(t, replyJSON(200, b))
		if e := apiErr(t, callPatch(ep)); e.Code != "DEVSERVER_ERR" {
			t.Fatal(b, e)
		}
	}
}

func TestOkWithInvalidJsonIsADevserverError(t *testing.T) {
	ep, _ := fakeServer(t, replyJSON(200, "not json"))
	if e := apiErr(t, callPatch(ep)); e.Code != "DEVSERVER_ERR" {
		t.Fatal(e)
	}
}

func TestInvalidSchemaKeepsStatusReasonAndIssues(t *testing.T) {
	issues := `[{"path":["title"],"message":"Required"},{"path":["tags",0],"message":"Expected string"}]`
	ep, _ := fakeServer(t, replyJSON(422, `{"error":"invalid_schema","issues":`+issues+`}`))
	e := apiErr(t, callPatch(ep))
	if e.Code != "BADREQ" || e.Status != 422 || e.Reason != "invalid_schema" {
		t.Fatal(e)
	}
	eqJSON(t, e.Details, issues)
}

func TestBadRequestMessageBecomesBadreq(t *testing.T) {
	ep, _ := fakeServer(t, replyJSON(400, `{"error":"bad_request","message":"source must be a string"}`))
	e := apiErr(t, callPatch(ep))
	if e.Code != "BADREQ" || e.Status != 400 || e.Message != "source must be a string" || e.Reason != "" {
		t.Fatal(e)
	}
}

func TestUnsupportedCollectionBecomesBadreqWithReason(t *testing.T) {
	msg := `Collection "blog" is not in the current manifest`
	for _, status := range []int{404, 400} {
		ep, _ := fakeServer(t, replyJSON(status, toJSON(obj("error", "unsupported_collection", "message", msg), "")))
		e := apiErr(t, callPatch(ep))
		if e.Code != "BADREQ" || e.Message != msg || e.Reason != "unsupported_collection" {
			t.Fatal(status, e)
		}
	}
}

func TestUnauthorizedIsADevserverErrorWithoutTheToken(t *testing.T) {
	ep, _ := fakeServer(t, replyJSON(401, `{"error":"unauthorized"}`))
	e := apiErr(t, callPatch(ep))
	if e.Code != "DEVSERVER_ERR" || !strings.Contains(e.Message, "preview") || strings.Contains(e.Message, testToken) {
		t.Fatal(e)
	}
}

func TestOtherStatusesReportTheStatusAndABoundedExcerpt(t *testing.T) {
	ep, _ := fakeServer(t, replyJSON(500, toJSON(obj("error", "internal", "message", strings.Repeat("x", 10000)), "")))
	e := apiErr(t, callPatch(ep))
	if e.Code != "DEVSERVER_ERR" || !strings.Contains(e.Message, "500") || !strings.Contains(e.Message, "internal") || len(e.Message) >= 1000 {
		t.Fatal(e.Message)
	}
}

func TestUnreachableEndpointIsADevserverError(t *testing.T) {
	l := must(net.Listen("tcp", "127.0.0.1:0"))
	addr := l.Addr().String()
	l.Close()
	e := apiErr(t, callPatch(&Endpoint{URL: "http://" + addr + "/__orso", Token: testToken}))
	if e.Code != "DEVSERVER_ERR" || !strings.Contains(e.Message, "preview") || strings.Contains(e.Message, testToken) {
		t.Fatal(e)
	}
}

func TestNonLoopbackEndpointIsRefusedWithoutARequest(t *testing.T) {
	start := time.Now()
	e := apiErr(t, callPatch(&Endpoint{URL: "http://192.0.2.1/__orso", Token: testToken}))
	if e.Code != "DEVSERVER_ERR" || time.Since(start) > time.Second {
		t.Fatal(e)
	}
}

func TestRequestOverTwoMiBIsRefusedBeforeSending(t *testing.T) {
	ep, l := fakeServer(t, replyJSON(200, `{"source":"next"}`))
	_, err := integrationPatch(ep, "blog", strings.Repeat("x", 2*1024*1024), obj("title", "Next"), nil, nil)
	if e := apiErr(t, err); e.Code != "BADREQ" || e.Status != 413 || l.get() != nil {
		t.Fatal(e)
	}
}

func TestResponseOverTwoMiBIsRejected(t *testing.T) {
	ep, _ := fakeServer(t, replyJSON(200, toJSON(obj("source", strings.Repeat("x", 2*1024*1024)), "")))
	if e := apiErr(t, callPatch(ep)); e.Code != "DEVSERVER_ERR" || !strings.Contains(e.Message, "2 MiB") {
		t.Fatal(e)
	}
}

func TestStreamedResponseOverTwoMiBWithoutLengthIsRejected(t *testing.T) {
	ep, _ := fakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		chunk := []byte(strings.Repeat("x", 1024*1024))
		for range 3 {
			_, _ = w.Write(chunk)
			w.(http.Flusher).Flush()
		}
	})
	if e := apiErr(t, callPatch(ep)); e.Code != "DEVSERVER_ERR" || !strings.Contains(e.Message, "2 MiB") {
		t.Fatal(e)
	}
}

func TestTimeoutAfterTenSecondsIsADevserverError(t *testing.T) {
	t.Skip("10 second timeout (ignored in Rust too)")
}

// tests/content/content_endpoint.rs: the save path against the fake dev server's real /__orso.
func TestFakeDevServerPatchesThroughTheIntegrationEndpoint(t *testing.T) {
	ep := fakeEndpoint(t)
	const source = "---\ntitle: Old\ndescription: Desc\npubDate: 2024-01-02\n---\n\nOriginal body.\n"
	src, err := integrationPatch(ep, "blog", source, obj("title", "New"), nil, nil)
	if err != nil || !strings.Contains(src, "title: New") || strings.Contains(src, "title: Old") || !strings.Contains(src, "\nOriginal body.\n") {
		t.Fatal(src, err)
	}
	_, err = integrationPatch(ep, "blog", source, obj("pubDate", "2024-02-30"), nil, nil)
	e := apiErr(t, err)
	if e.Status != 422 || e.Reason != "invalid_schema" || toJSON(dig(arr(wire(e.Details))[0], "path"), "") != `["pubDate"]` {
		t.Fatal(e, wire(e.Details))
	}
}

// tests/content/content_e2e.rs needs npm, the network and the projects/devserver modules.
func TestRealAstroSavesContentThroughTheIntegration(t *testing.T) {
	t.Skip("needs network + npm and the projects/devserver modules (ignored in Rust too)")
}
