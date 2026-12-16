package content

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// Port of tests/content/content_integration.rs::timeout_after_ten_seconds_is_a_devserver_error.
func TestTimeoutAfterTenSecondsIsADevserverError(t *testing.T) {
	if testing.Short() {
		t.Skip("waits 10 seconds")
	}
	hang := make(chan struct{})
	ep, _ := fakeServer(t, func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-hang:
		case <-r.Context().Done():
		}
	})
	t.Cleanup(func() { close(hang) }) // runs before fakeServer's srv.Close
	start := time.Now()
	e := apiErr(t, callPatch(ep))
	elapsed := time.Since(start)
	if e.Code != "DEVSERVER_ERR" || !strings.Contains(e.Message, "preview") {
		t.Fatal(e)
	}
	if elapsed < 10*time.Second || elapsed >= 15*time.Second {
		t.Fatal(elapsed)
	}
}
