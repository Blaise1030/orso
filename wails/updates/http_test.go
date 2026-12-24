package updates

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func postRestart(t *testing.T, url, body string) (int, string) {
	t.Helper()
	res, err := http.Post(url+"/api/updates/restart", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	text, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(text)
}

// F3.1, F3.2: while an agent works, only an explicit force restarts. A refusal starts nothing and leaves
// the update ready.
func TestRestartWhileAnAgentWorksNeedsForce(t *testing.T) {
	s, url := readyService(t) // its swap and Quit fail the test when called
	s.deps.Busy = func() bool { return true }
	for _, body := range []string{`{"force":false}`, ``, `{}`, `{"force":"true"}`, `{"force":true,"force":1}`, `force`} {
		code, answer := postRestart(t, url, body)
		if code != http.StatusConflict || !strings.Contains(answer, `"CONFLICT"`) || !strings.Contains(answer, `"agent_running"`) {
			t.Fatalf("restart with %q = %d %s, want 409 CONFLICT agent_running", body, code, answer)
		}
		if got := s.Status(); got.State != Ready || len(staged(t)) != 1 {
			t.Fatalf("after %q: %+v with %d copies, want it still ready", body, got, len(staged(t)))
		}
	}

	swaps, quit := 0, make(chan struct{})
	s.swap = func() error { swaps++; return nil }
	s.deps.Quit = func() { close(quit) }
	if code, answer := postRestart(t, url, `{"force":true}`); code != http.StatusAccepted {
		t.Fatalf("forced restart = %d %s, want 202", code, answer)
	}
	select {
	case <-quit:
	case <-time.After(10 * time.Second):
		t.Fatal("Orso didn't quit")
	}
	if swaps != 1 {
		t.Fatalf("the swap started %d times, want 1", swaps)
	}
}

// Force answers for the agent only: it can't install what isn't ready, or isn't genuine any more.
func TestForceSkipsOnlyTheAgentCheck(t *testing.T) {
	idle := newService(t, "")
	idle.deps.Busy = func() bool { return true }
	for _, body := range []string{`{"force":true}`, `{"force":false}`} {
		if code, answer := postRestart(t, serve(t, idle), body); code != http.StatusConflict || !strings.Contains(answer, `"not_ready"`) {
			t.Fatalf("restart with %s and nothing ready = %d %s, want 409 not_ready", body, code, answer)
		}
	}

	s, url := readyService(t)
	s.deps.Busy = func() bool { return true }
	s.signed = func(string) error { return errors.New("altered") }
	if code, answer := postRestart(t, url, `{"force":true}`); code != http.StatusConflict || !strings.Contains(answer, `"not_ready"`) {
		t.Fatalf("forced restart of an altered copy = %d %s, want 409 not_ready", code, answer)
	}
	if got := s.Status(); got.State != Manual {
		t.Fatalf("status = %+v, want manual", got)
	}
}

// F3.4: a page with unsaved edits asks before it sends a restart, so the status says whether an agent works.
func TestStatusSaysWhetherAnAgentWorks(t *testing.T) {
	s := newService(t, "")
	url := serve(t, s)
	working := true
	s.deps.Busy = func() bool { return working }
	if got, want := getStatus(t, url), `{"state":"none","agentRunning":true}`; got != want {
		t.Fatalf("status = %s, want %s", got, want)
	}
	working = false
	if got := getStatus(t, url); got != noneJSON {
		t.Fatalf("status = %s, want %s", got, noneJSON)
	}
}
