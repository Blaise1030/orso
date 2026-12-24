package updates

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

// reopen is Orso's next start, as version, with the same preferences and the same GitHub as s.
func reopen(t *testing.T, s *Service, version string) *Service {
	t.Helper()
	deps := *s.deps
	deps.Version, deps.Quit = version, func() { t.Error("Orso quit") }
	next, err := New(&deps)
	if err != nil {
		t.Fatal(err)
	}
	next.signed, next.able, next.wait = s.signed, s.able, s.wait
	next.swap = func() error { t.Error("the swap started"); return nil }
	return next
}

// installs clicks Restart to update, with an installer that starts.
func installs(t *testing.T, s *Service, url string) {
	t.Helper()
	s.swap = func() error { return nil }
	s.deps.Quit = func() {}
	if code, body := restart(t, url); code != http.StatusAccepted {
		t.Fatalf("restart = %d %s, want 202", code, body)
	}
}

// F2.3: the old version coming back means the swap failed. It says so before it has asked GitHub, at
// every start, and doesn't download that version again; a newer one it does.
func TestFailedSwapIsSaidAndNotDownloadedAgain(t *testing.T) {
	s, url := readyService(t)
	s.deps.Quit = func() {}
	s.swap = func() error {
		// Saved first: the app may not get to do anything after this.
		if got := platform.UpdateAttempt(s.deps.PrefsDir); got != "0.2.0" {
			t.Errorf("attempt saved before the swap = %q, want 0.2.0", got)
		}
		return nil
	}
	if code, body := restart(t, url); code != http.StatusAccepted {
		t.Fatalf("restart = %d %s, want 202", code, body)
	}

	r := newRelease(t, "0.2.0", "0.2.0")
	s.deps.APIBase = r.URL
	for range 2 {
		s = reopen(t, s, "0.1.0")
		if got, want := getStatus(t, serve(t, s)), `{"state":"swap_failed","version":"0.2.0"}`; got != want {
			t.Fatalf("status = %s, want %s", got, want)
		}
		runFor(t, s, nil, nil)
		wantStatus(t, s, offer(SwapFailed, "0.2.0"))
	}
	if n := r.downloads.Load(); n != 0 {
		t.Errorf("%d downloads of the version that failed, want 0", n)
	}
	r.publish(t, "0.3.0", "0.3.0")
	runFor(t, s, nil)
	wantStatus(t, s, offer(Ready, "0.3.0"))
}

// F2.3: which saved attempts count as failed, and which are over.
func TestWhichAttemptsFailed(t *testing.T) {
	failed := Status{State: SwapFailed, Version: "0.10.0"}
	none := Status{State: None}
	for name, c := range map[string]struct {
		attempt, running string
		headless         bool
		want             Status
		saved            string // the attempt remembered afterwards
	}{
		"the old version is back":       {"0.10.0", "0.9.0", false, failed, "0.10.0"},
		"the update worked":             {"0.10.0", "0.10.0", false, none, ""},
		"a newer one installed by hand": {"0.9.0", "0.10.0", false, none, ""},
		"an unstamped build":            {"0.10.0", "dev", false, none, "0.10.0"},
		"no window":                     {"0.10.0", "0.9.0", true, none, "0.10.0"},
		"not a version":                 {"<b>", "0.9.0", false, none, "<b>"},
		"no attempt":                    {"", "0.9.0", false, none, ""},
	} {
		t.Run(name, func(t *testing.T) {
			deps := &Deps{Version: c.running, Arch: "aarch64", Quit: func() {}, Emit: func(string, map[string]any) {}, PrefsDir: t.TempDir()}
			if c.headless {
				deps.Quit = nil
			}
			if err := platform.SaveUpdateAttempt(deps.PrefsDir, c.attempt); err != nil {
				t.Fatal(err)
			}
			s, err := New(deps)
			if err != nil {
				t.Fatal(err)
			}
			wantStatus(t, s, c.want)
			if got := platform.UpdateAttempt(deps.PrefsDir); got != c.saved {
				t.Errorf("attempt = %q, want %q", got, c.saved)
			}
		})
	}
}

// F2.3: having closed "v0.2.0 is ready" doesn't hide that installing v0.2.0 failed. Closing that does.
func TestFailedSwapShowsAfterTheReadyNoticeWasClosed(t *testing.T) {
	s, url := readyService(t)
	if code, _ := dismiss(t, url, `{"version":"0.2.0"}`); code != http.StatusNoContent {
		t.Fatalf("dismiss = %d, want 204", code)
	}
	installs(t, s, url)

	s = reopen(t, s, "0.1.0")
	want := Status{State: SwapFailed, Version: "0.2.0"}
	wantStatus(t, s, want)
	if code, _ := dismiss(t, serve(t, s), `{"version":"0.2.0"}`); code != http.StatusNoContent {
		t.Fatalf("dismiss = %d, want 204", code)
	}
	want.Dismissed = true
	wantStatus(t, reopen(t, s, "0.1.0"), want)
}

// F2.3: an attempt that can't be remembered isn't made, or a failing one would be repeated for ever.
func TestNoSwapWhenTheAttemptCannotBeSaved(t *testing.T) {
	s, url := readyService(t) // its swap and Quit fail the test when called
	s.deps.PrefsDir = filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(s.deps.PrefsDir, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, body := restart(t, url); code != http.StatusInternalServerError || !strings.Contains(body, `"IO"`) {
		t.Fatalf("restart = %d %s, want 500 IO", code, body)
	}
	if got := getStatus(t, url); got != manualJSON {
		t.Fatalf("status = %s, want %s", got, manualJSON)
	}
}

// F2.7: an installer that can't start is no failed swap at the next start. Orso stays open with the
// download link, even if the ready notice was closed, and doesn't keep a copy nobody can install.
func TestInstallerThatCannotStartIsNotAFailedSwap(t *testing.T) {
	s, url := readyService(t) // its Quit fails the test when called
	if code, _ := dismiss(t, url, `{"version":"0.2.0"}`); code != http.StatusNoContent {
		t.Fatalf("dismiss = %d, want 204", code)
	}
	s.swap = func() error { return errors.New("no helper") }
	if code, _ := restart(t, url); code != http.StatusInternalServerError {
		t.Fatalf("restart = %d, want 500", code)
	}
	if got := getStatus(t, url); got != manualJSON {
		t.Errorf("status = %s, want %s", got, manualJSON)
	}
	if dirs := staged(t); len(dirs) != 0 {
		t.Errorf("the copy is still there: %v", dirs)
	}
	wantStatus(t, reopen(t, s, "0.1.0"), Status{State: None})
}

// running starts s.Run as the daemon does, and returns what closing Orso does: Run ends.
func running(t *testing.T, s *Service) (quit func()) {
	t.Helper()
	s.wait = sleep
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan struct{})
	go func() { defer close(stopped); s.Run(ctx) }()
	return func() {
		t.Helper()
		cancel()
		select {
		case <-stopped:
		case <-time.After(10 * time.Second):
			t.Fatal("Run still runs 10 seconds after Orso closed")
		}
	}
}

// F2.5: closing Orso deletes the copy, unless it closes to install it.
func TestClosingDeletesTheCopyUnlessItIsBeingInstalled(t *testing.T) {
	for name, c := range map[string]struct {
		before func(t *testing.T, s *Service, url string)
		copies int
	}{
		"without restarting": {func(*testing.T, *Service, string) {}, 0},
		"to install":         {installs, 1},
	} {
		t.Run(name, func(t *testing.T) {
			s, url := readyService(t)
			quit := running(t, s)
			c.before(t, s, url)
			quit()
			if dirs := staged(t); len(dirs) != c.copies {
				t.Errorf("copies after closing: %v, want %d", dirs, c.copies)
			}
		})
	}
}

// F2.5: the installer can take seconds to start; closing Orso meanwhile keeps the copy for it.
func TestClosingWhileTheInstallerStartsKeepsTheCopy(t *testing.T) {
	s, url := readyService(t)
	s.deps.Quit = func() {}
	quit := running(t, s)
	starting, started := make(chan struct{}), make(chan struct{})
	s.swap = func() error { close(starting); <-started; return nil }
	answer := make(chan int, 1)
	go func() { code, _ := restart(t, url); answer <- code }()
	<-starting
	quit()
	close(started)
	if code := <-answer; code != http.StatusAccepted {
		t.Errorf("restart = %d, want 202", code)
	}
	if dirs := staged(t); len(dirs) != 1 {
		t.Errorf("copies after closing: %v, want 1", dirs)
	}
}

// F2.6: a copy can be ready for days. Opening the old Orso while the installer works must not delete it.
func TestStartingOrsoMidInstallKeepsTheCopy(t *testing.T) {
	s, url := readyService(t)
	s.deps.Quit = func() {}
	copies := staged(t)
	age(t, copies[0], 48*time.Hour)
	s.swap = func() error {
		deleteLeftovers(filepath.Join(filepath.Dir(copies[0]), "orso.app")) // as another start does
		return nil
	}
	if code, body := restart(t, url); code != http.StatusAccepted {
		t.Fatalf("restart = %d %s, want 202", code, body)
	}
	if left := staged(t); len(left) != 1 {
		t.Errorf("copies while the installer works: %v, want 1", left)
	}
}

// F2.5: a copy deleted on closing is downloaded again at the next start.
func TestDeletedCopyIsDownloadedAgain(t *testing.T) {
	onMac(t)
	r := newRelease(t, "0.2.0", "0.2.0")
	s := newService(t, r.URL)
	s.signed = func(string) error { return nil }
	runFor(t, s, nil)
	wantStatus(t, s, offer(Ready, "0.2.0"))
	running(t, s)()
	s = reopen(t, s, "0.1.0")
	runFor(t, s, nil)
	wantStatus(t, s, offer(Ready, "0.2.0"))
	if n := r.downloads.Load(); n != 2 {
		t.Errorf("%d downloads, want 2", n)
	}
}

// F2.5: closing Orso while a click is still checking the copy cancels that click. An installer started
// now would find no copy, and the next start would call it a failed swap.
func TestClosingDuringTheLastCheckInstallsNothing(t *testing.T) {
	s, url := readyService(t) // its swap and Quit fail the test when called
	quit := running(t, s)
	checking, closed := make(chan struct{}), make(chan struct{})
	s.signed = func(string) error { close(checking); <-closed; return nil }
	answer := make(chan int, 1)
	go func() { code, _ := restart(t, url); answer <- code }()
	<-checking
	quit()
	if dirs := staged(t); len(dirs) != 0 {
		t.Errorf("the copy is still there: %v", dirs)
	}
	close(closed)
	if code := <-answer; code != http.StatusConflict {
		t.Errorf("restart = %d, want 409", code)
	}
	if got := platform.UpdateAttempt(s.deps.PrefsDir); got != "" {
		t.Errorf("attempt = %q, want none", got)
	}
}

// F2.5: the same when Orso closes between that check and the installer's start.
func TestNoInstallerStartsOnceOrsoIsClosing(t *testing.T) {
	s, _ := readyService(t) // its swap fails the test when called
	running(t, s)()
	if err := s.install("0.2.0"); err == nil {
		t.Error("the install went ahead")
	}
	if got := platform.UpdateAttempt(s.deps.PrefsDir); got != "" {
		t.Errorf("attempt = %q, want none", got)
	}
}

// F2.5: after an installer that couldn't start, a newer copy is deleted on closing like any other.
func TestClosingDeletesTheCopyAfterAnInstallerFailed(t *testing.T) {
	s, url := readyService(t)
	s.swap = func() error { return errors.New("no helper") }
	if code, _ := restart(t, url); code != http.StatusInternalServerError {
		t.Fatalf("restart = %d, want 500", code)
	}
	r := newRelease(t, "0.3.0", "0.3.0")
	s.http.Transport = toServer(r.URL)
	runFor(t, s, nil)
	wantStatus(t, s, offer(Ready, "0.3.0"))
	running(t, s)()
	if dirs := staged(t); len(dirs) != 0 {
		t.Errorf("the copy is still there: %v", dirs)
	}
}

// F2.5: a download that ends as Orso closes is deleted too, without checking it first.
func TestClosingAsTheDownloadEndsDeletesIt(t *testing.T) {
	r := newRelease(t, "0.2.0", "0.2.0")
	s := newService(t, r.URL)
	ctx, cancel := context.WithCancel(t.Context())
	s.wait = sleep
	s.signed = func(string) error { t.Error("checked the copy after Orso closed"); return nil }
	// The last read has the whole zip, so the package goes on to unpack it.
	s.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		res, err := http.DefaultTransport.RoundTrip(req)
		if err == nil && strings.HasPrefix(req.URL.Path, "/asset/") {
			zip, _ := io.ReadAll(res.Body)
			res.Body.Close()
			left := bytes.NewReader(zip)
			res.Body = io.NopCloser(reader(func(p []byte) (int, error) {
				if left.Len() == 0 {
					cancel()
				}
				return left.Read(p)
			}))
		}
		return res, err
	})
	s.Run(ctx)
	if dirs := staged(t); len(dirs) != 0 {
		t.Errorf("the copy is still there: %v", dirs)
	}
}
