package server

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/updates"
)

// F1.4: a running daemon announces the update and its dismissal on the events bus, and a new daemon on
// another port still knows the notice was closed.
func TestUpdateNoticeIsAnnouncedAndStaysClosed(t *testing.T) {
	github := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"tag_name":"v0.2.0","assets":[{"name":"orso-aarch64-apple-darwin.app.zip","url":"http://127.0.0.1:1/zip"}]}`))
	}))
	defer github.Close()
	runtimeDir := t.TempDir() + "/runtime"
	start := func() (d *Daemon, url string, next func() string) {
		d = newDaemon(t, func(c *Config) {
			t.Setenv("ORSO_RUNTIME_DIR", runtimeDir) // the same person's preferences for both daemons
			c.Updates = &updates.Deps{Version: "0.1.0", Arch: "aarch64", APIBase: github.URL}
		})
		d.git.target = "" // the system git: a Mac would download its own into the test's folder
		events, unsubscribe := d.events.Subscribe()
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		ctx, stop := context.WithCancel(t.Context())
		served := make(chan error, 1)
		go func() { served <- d.Serve(ctx, ln) }()
		t.Cleanup(func() {
			stop()
			if err := <-served; err != nil {
				t.Errorf("Serve: %v", err)
			}
			unsubscribe()
		})
		return d, "http://" + ln.Addr().String(), func() string {
			t.Helper()
			for timeout := time.After(10 * time.Second); ; {
				select {
				case text := <-events:
					if strings.Contains(text, `"type":"update.changed"`) {
						return text
					}
				case <-timeout:
					t.Fatal("no update.changed event within 10 seconds")
				}
			}
		}
	}
	want := func(text, state string, dismissed bool) {
		t.Helper()
		var got updates.Status
		if err := json.Unmarshal([]byte(text), &got); err != nil {
			t.Fatal(err)
		}
		if string(got.State) != state || got.Version != "0.2.0" || got.Dismissed != dismissed {
			t.Fatalf("%s: want state %s, version 0.2.0, dismissed %v", text, state, dismissed)
		}
	}

	_, url, next := start()
	want(next(), "manual", false)
	req, _ := http.NewRequest("POST", url+"/api/updates/dismiss", strings.NewReader(`{"version":"0.2.0"}`))
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("dismiss = %d, want 204", res.StatusCode)
	}
	want(next(), "manual", true)

	_, _, next = start()
	want(next(), "manual", true)
}
