package updates

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

const day = 24 * time.Hour

// runFor runs s through len(between) waits without waiting: between[i] runs during the i-th one. It
// returns how long each wait was.
func runFor(t *testing.T, s *Service, between ...func()) []time.Duration {
	t.Helper()
	var waits []time.Duration
	s.wait = func(_ context.Context, d time.Duration) bool {
		waits = append(waits, d)
		if f := between[len(waits)-1]; f != nil {
			f()
		}
		return len(waits) < len(between)
	}
	s.Run(t.Context())
	if len(waits) != len(between) {
		t.Fatalf("waited %d times (%v), want %d", len(waits), waits, len(between))
	}
	return waits
}

// recorded collects the events s publishes, as JSON.
func recorded(t *testing.T, s *Service) func() []string {
	var mu sync.Mutex
	var got []string
	s.deps.Emit = func(kind string, fields map[string]any) {
		mu.Lock()
		defer mu.Unlock()
		text, err := json.Marshal(fields)
		if err != nil || kind != platform.UpdateChanged {
			t.Errorf("event %s %v: %v", kind, fields, err)
		}
		got = append(got, string(text))
	}
	return func() []string { mu.Lock(); defer mu.Unlock(); return slices.Clone(got) }
}

func wantStatus(t *testing.T, s *Service, want Status) {
	t.Helper()
	if got := s.Status(); got != want {
		t.Errorf("status = %+v, want %+v", got, want)
	}
}

func offer(state State, version string) Status {
	return Status{State: state, Version: version, Notes: "https://github.com/Blaise1030/orso/releases/tag/v" + version}
}

// F1.1: the first check is straight away, and the next a day after each one that worked.
func TestChecksAtStartAndEveryDay(t *testing.T) {
	r := newRelease(t, "0.1.0", "0.1.0")
	s := newService(t, r.URL)
	waits := runFor(t, s,
		func() {
			if r.calls.Load() != 1 {
				t.Errorf("%d checks before the first wait, want 1", r.calls.Load())
			}
		}, nil,
		func() { r.publish(t, "0.0.9", "0.0.9") }, nil)
	if want := []time.Duration{day, day, day, day}; !slices.Equal(waits, want) {
		t.Fatalf("waits = %v, want %v", waits, want)
	}
	if r.calls.Load() != 4 {
		t.Fatalf("%d checks, want 4", r.calls.Load())
	}
	wantStatus(t, s, Status{State: None})
}

// F1.1: an update that is ready ends the checks.
func TestReadyEndsTheChecks(t *testing.T) {
	onMac(t)
	r := newRelease(t, "0.2.0", "0.2.0")
	s := newService(t, r.URL)
	s.signed = func(string) error { return nil }
	var calls int32
	runFor(t, s, func() { calls = r.calls.Load(); r.publish(t, "0.3.0", "0.3.0") }, nil, nil)
	if got := r.calls.Load(); got != calls {
		t.Fatalf("%d requests once ready, want 0", got-calls)
	}
	wantStatus(t, s, offer(Ready, "0.2.0"))
}

// F1.1: the real wait lasts as long as asked, and ends at once when Orso closes.
func TestSleep(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		began := time.Now()
		if !sleep(t.Context(), day) || time.Since(began) != day {
			t.Errorf("slept %v, want %v", time.Since(began), day)
		}
		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(90*time.Second, cancel)
		began = time.Now()
		if sleep(ctx, day) || time.Since(began) != 90*time.Second {
			t.Errorf("closing Orso ended the wait after %v, want 1m30s", time.Since(began))
		}
	})
}

// F1.2: nothing shows during the download, and Status answers meanwhile.
func TestDownloadIsSilentUntilReady(t *testing.T) {
	onMac(t)
	r := newRelease(t, "0.2.0", "0.2.0")
	s := newService(t, r.URL)
	s.signed = func(string) error { return nil }
	events := recorded(t, s)
	during := func(http.ResponseWriter, *http.Request) {
		wantStatus(t, s, Status{State: None})
		if got := events(); len(got) != 0 {
			t.Errorf("events during the download: %v", got)
		}
	}
	r.onDownload.Store(&during)
	runFor(t, s, nil)
	if r.downloads.Load() != 1 {
		t.Fatalf("%d downloads, want 1", r.downloads.Load())
	}
	want := `{"notesUrl":"https://github.com/Blaise1030/orso/releases/tag/v0.2.0","state":"ready","version":"0.2.0"}`
	if got := events(); !slices.Equal(got, []string{want}) {
		t.Fatalf("events = %v, want only %s", got, want)
	}
}

// F1.5: the download is for the Mac's chip, whatever this build is for.
func TestDownloadsTheBuildForTheChip(t *testing.T) {
	for _, arch := range []string{"aarch64", "x86_64"} {
		r := newRelease(t, "0.2.0", "0.2.0")
		s, err := New(&Deps{Version: "0.1.0", Arch: arch, APIBase: r.URL, Quit: func() {}, Emit: func(string, map[string]any) {}, PrefsDir: t.TempDir()})
		if err != nil {
			t.Fatal(err)
		}
		s.able = func() error { return nil }
		var asked []string
		s.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			if name, ok := strings.CutPrefix(req.URL.Path, "/asset/"); ok {
				asked = append(asked, name)
				if limit, ok := req.Context().Deadline(); ok { // F1.6: a slow download may take as long as it needs
					t.Errorf("the download has to end by %v", limit)
				}
				return nil, errors.New("enough")
			}
			return http.DefaultTransport.RoundTrip(req)
		})
		runFor(t, s, nil)
		if want := []string{"orso-" + arch + "-apple-darwin.app.zip"}; !slices.Equal(asked, want) {
			t.Errorf("on %s: downloaded %v, want %v", arch, asked, want)
		}
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type reader func([]byte) (int, error)

func (f reader) Read(p []byte) (int, error) { return f(p) }

const zipType = "application/octet-stream"

// download gets a file through the real client, limits included, from a server whose body is read.
func download(t *testing.T, accept string, read func(ctx context.Context) reader) (int64, error) {
	t.Helper()
	s := newService(t, "")
	client := s.http
	g := client.Transport.(guard)
	g.next = roundTrip(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Request: r, Body: io.NopCloser(read(r.Context()))}, nil
	})
	client.Transport = g
	req, _ := http.NewRequest("GET", "http://github.test/orso.zip", nil)
	req.Header.Set("Accept", accept) // as the updater package does
	res, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	return io.Copy(io.Discard, res.Body)
}

// F1.6: a slow download carries on for as long as bytes arrive.
func TestSlowDownloadCarriesOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		began, left := time.Now(), 100
		n, err := download(t, zipType, func(ctx context.Context) reader {
			return func(p []byte) (int, error) {
				if left == 0 {
					return 0, io.EOF
				}
				left--
				select {
				case <-ctx.Done():
					return 0, ctx.Err()
				case <-time.After(59 * time.Second):
					return 1, nil
				}
			}
		})
		if n != 100 || err != nil {
			t.Fatalf("got %d bytes in %v: %v; want 100", n, time.Since(began), err)
		}
	})
}

// F1.6: it is dropped after 60 seconds without a byte, whether it stops halfway or never answers.
func TestStalledDownloadIsDropped(t *testing.T) {
	stall := func(ctx context.Context) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Hour):
			return errors.New("still waiting after an hour")
		}
	}
	synctest.Test(t, func(t *testing.T) {
		began, sent := time.Now(), false
		_, err := download(t, zipType, func(ctx context.Context) reader {
			return func(p []byte) (int, error) {
				if !sent {
					sent = true
					return 1, nil
				}
				return 0, stall(ctx)
			}
		})
		if took := time.Since(began); err == nil || took != time.Minute {
			t.Errorf("halfway: dropped after %v (%v), want 1m", took, err)
		}
	})
	synctest.Test(t, func(t *testing.T) {
		began := time.Now()
		s := newService(t, "")
		client := s.http
		g := client.Transport.(guard)
		g.next = roundTrip(func(r *http.Request) (*http.Response, error) { return nil, stall(r.Context()) })
		client.Transport = g
		_, err := client.Get("http://github.test/orso.zip")
		if took := time.Since(began); err == nil || took != time.Minute {
			t.Errorf("no answer: dropped after %v (%v), want 1m", took, err)
		}
	})
}

// A broken server can't fill the disk, or the memory: the release's description is decoded whole.
func TestEndlessAnswerIsDropped(t *testing.T) {
	for accept, enough := range map[string]int{zipType: 1 << 30, "application/vnd.github+json": 20 << 20} {
		sent := 0
		_, err := download(t, accept, func(context.Context) reader {
			return func(p []byte) (int, error) {
				if sent >= enough {
					return 0, io.EOF
				}
				sent += len(p)
				return len(p), nil
			}
		})
		if err == nil || sent >= enough {
			t.Errorf("%s: took %d bytes: %v; want it dropped before %d", accept, sent, err, enough)
		}
	}
}

// F5.1, F5.4: an app that can't replace itself offers the link, and downloads nothing. It keeps looking
// for a newer one.
func TestCannotSelfUpdateOffersTheLink(t *testing.T) {
	local := filepath.Join(t.TempDir(), "orso.app")
	if err := os.MkdirAll(filepath.Join(local, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(s *Service){
		"can't be replaced": func(s *Service) { s.able = func() error { return errors.New("on a DMG") } },
		"local build": func(s *Service) {
			s.able = func() error { return replaceable(filepath.Join(local, "Contents/MacOS/orso"), signedByOrso) }
		},
		"no window": func(s *Service) { s.deps.Quit = nil },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRelease(t, "0.2.0", "0.2.0")
			s := newService(t, r.URL)
			change(s)
			waits := runFor(t, s, func() {
				wantStatus(t, s, offer(Manual, "0.2.0"))
				r.publish(t, "0.3.0", "0.3.0")
			}, func() { r.publish(t, "0.1.0", "0.1.0") }, nil)
			if want := []time.Duration{day, day, day}; !slices.Equal(waits, want) {
				t.Errorf("waits = %v, want %v", waits, want)
			}
			if r.downloads.Load() != 0 {
				t.Errorf("%d downloads, want 0", r.downloads.Load())
			}
			wantStatus(t, s, Status{State: None}) // v0.3.0 was withdrawn
		})
	}
}

// F5.1: what "can self-update" means, apart from the window.
func TestReplaceable(t *testing.T) {
	genuine := func(string) error { return nil }
	app := func(parts ...string) string {
		exe := filepath.Join(append(append([]string{t.TempDir()}, parts...), "orso.app/Contents/MacOS/orso")...)
		if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
			t.Fatal(err)
		}
		return exe
	}
	var asked string
	exe := app()
	if err := replaceable(exe, func(a string) error { asked = a; return nil }); err != nil {
		t.Errorf("a genuine app in a writable folder: %v", err)
	}
	if want := strings.TrimSuffix(exe, "/Contents/MacOS/orso"); asked != want {
		t.Errorf("checked the signature of %q, want %q", asked, want)
	}
	if replaceable(app(), func(string) error { return errors.New("not signed by Orso") }) == nil {
		t.Error("an app without Orso's signature can be replaced")
	}
	if replaceable(app("my.app"), genuine) == nil {
		t.Error("an app inside another .app folder can be replaced")
	}
	if replaceable(app("AppTranslocation/1B2C/d"), genuine) == nil {
		t.Error("macOS's quarantine copy can be replaced")
	}
	if replaceable(filepath.Join(t.TempDir(), "orso"), genuine) == nil {
		t.Error("a program outside an .app can be replaced")
	}
	if os.Getuid() == 0 {
		return // root can write anywhere
	}
	locked := app()
	folder := strings.TrimSuffix(locked, "/orso.app/Contents/MacOS/orso")
	if err := os.Chmod(folder, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o755) })
	if replaceable(locked, genuine) == nil {
		t.Error("an app in a read-only folder can be replaced")
	}
}

// F5.4: the same for the app as New makes it: this test isn't in an .app signed by Orso.
func TestNewChecksThatTheAppCanBeReplaced(t *testing.T) {
	r := newRelease(t, "0.2.0", "0.2.0")
	s, err := New(&Deps{Version: "0.1.0", Arch: "aarch64", APIBase: r.URL, Quit: func() {}, Emit: func(string, map[string]any) {}, PrefsDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	runFor(t, s, nil)
	if r.downloads.Load() != 0 {
		t.Errorf("%d downloads, want 0", r.downloads.Load())
	}
	wantStatus(t, s, offer(Manual, "0.2.0"))
}

// F5.2: the third failed download, an hour apart, gives up on that version; a newer one starts afresh.
func TestGivesUpAfterThreeFailedDownloads(t *testing.T) {
	onMac(t)
	r := newRelease(t, "0.2.0", "0.2.0")
	r.failDownload.Store(true)
	s := newService(t, r.URL)
	s.signed = func(string) error { return nil }
	silent := func() { wantStatus(t, s, Status{State: None}) }
	waits := runFor(t, s, silent, silent,
		func() { wantStatus(t, s, offer(Manual, "0.2.0")) },
		func() {
			if r.downloads.Load() != 3 {
				t.Errorf("%d downloads of v0.2.0, want 3", r.downloads.Load())
			}
			wantStatus(t, s, offer(Manual, "0.2.0"))
			r.publish(t, "0.3.0", "0.3.0")
		},
		func() { silent(); r.failDownload.Store(false) },
		func() { wantStatus(t, s, offer(Ready, "0.3.0")) })
	if want := []time.Duration{time.Hour, time.Hour, time.Hour, day, time.Hour}; !slices.Equal(waits[:5], want) {
		t.Fatalf("waits = %v, want %v, then any", waits, want)
	}
}

// F5.2: restarting Orso starts afresh, also for a version it gave up on.
func TestRestartingOrsoTriesAgain(t *testing.T) {
	onMac(t)
	r := newRelease(t, "0.2.0", "0.1.9") // refused: another version inside
	first := newService(t, r.URL)
	first.signed = func(string) error { return nil }
	runFor(t, first, nil)
	wantStatus(t, first, offer(Manual, "0.2.0"))

	r.publish(t, "0.2.0", "0.2.0")
	second := reopened(t, first)
	runFor(t, second, nil)
	wantStatus(t, second, offer(Ready, "0.2.0"))
}

// reopened is s after Orso was closed and opened again: only its preferences are left.
func reopened(t *testing.T, s *Service) *Service {
	t.Helper()
	next, err := New(s.deps)
	if err != nil {
		t.Fatal(err)
	}
	next.signed, next.able = s.signed, s.able
	return next
}

// F5.2: a refused copy isn't downloaded again; a newer release is.
func TestRefusedUpdateIsNotDownloadedAgain(t *testing.T) {
	onMac(t)
	r := newRelease(t, "0.2.0", "0.1.9")
	s := newService(t, r.URL)
	s.signed = func(string) error { return nil }
	waits := runFor(t, s,
		func() { wantStatus(t, s, offer(Manual, "0.2.0")) },
		func() {
			if r.downloads.Load() != 1 {
				t.Errorf("%d downloads of the refused v0.2.0, want 1", r.downloads.Load())
			}
			wantStatus(t, s, offer(Manual, "0.2.0"))
			r.publish(t, "0.3.0", "0.3.0")
		},
		func() { wantStatus(t, s, offer(Ready, "0.3.0")) })
	if want := []time.Duration{day, day, day}; !slices.Equal(waits, want) {
		t.Fatalf("waits = %v, want %v", waits, want)
	}
}

// F5.2: the same goes for a copy refused at the click.
func TestUpdateRefusedAtTheClickIsNotDownloadedAgain(t *testing.T) {
	onMac(t)
	r := newRelease(t, "0.2.0", "0.2.0")
	s := newService(t, r.URL)
	genuine := func(string) error { return nil }
	s.signed = genuine
	events := recorded(t, s)
	runFor(t, s,
		func() {
			s.signed = signedByOrso // the copy is unsigned
			if err := s.prepareRestart(false); err == nil {
				t.Error("the restart went ahead")
			}
			wantStatus(t, s, offer(Manual, "0.2.0"))
			if got := events(); len(got) != 2 || !strings.Contains(got[1], `"state":"manual"`) {
				t.Errorf("events = %v, want ready, then manual", got)
			}
			s.signed = genuine
		},
		func() {
			if r.downloads.Load() != 1 {
				t.Errorf("%d downloads of the refused v0.2.0, want 1", r.downloads.Load())
			}
			r.publish(t, "0.3.0", "0.3.0")
		},
		func() { wantStatus(t, s, offer(Ready, "0.3.0")) })
}

// F5.3: a check that fails shows nothing new and is tried again in an hour. An app that only shows the
// link waits for the release's files too: its DMG is uploaded with the zip.
func TestFailedCheckIsSilentAndRetried(t *testing.T) {
	for name, fail := range map[string]func(r *release, s *Service){
		"offline":       func(_ *release, s *Service) { s.http.Transport = toServer("http://127.0.0.1:1") },
		"GitHub fails":  func(r *release, _ *Service) { r.apiStatus.Store(500) },
		"not found":     func(r *release, _ *Service) { r.apiStatus.Store(404) },
		"files missing": func(r *release, _ *Service) { r.noZip.Store(true) },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRelease(t, "0.2.0", "0.2.0")
			s := newService(t, r.URL)
			s.able = func() error { return errors.New("on a DMG") }
			events := recorded(t, s)
			working := s.http.Transport
			fail(r, s)
			waits := runFor(t, s,
				func() {
					wantStatus(t, s, Status{State: None})
					if got := events(); len(got) != 0 {
						t.Errorf("events = %v, want none", got)
					}
					s.http.Transport = working
					r.apiStatus.Store(0)
					r.noZip.Store(false)
				},
				func() { wantStatus(t, s, offer(Manual, "0.2.0")); fail(r, s) },
				func() { wantStatus(t, s, offer(Manual, "0.2.0")) }) // what is already shown stays
			if want := []time.Duration{time.Hour, day, time.Hour}; !slices.Equal(waits, want) {
				t.Fatalf("waits = %v, want %v", waits, want)
			}
		})
	}
}

// F5.3: failed checks aren't failed downloads, so no number of them makes the app give up on updating itself.
func TestFailedChecksNeverGiveUp(t *testing.T) {
	onMac(t)
	r := newRelease(t, "0.2.0", "0.2.0")
	r.noZip.Store(true)
	s := newService(t, r.URL)
	s.signed = func(string) error { return nil }
	silent := func() { wantStatus(t, s, Status{State: None}) }
	waits := runFor(t, s, silent, silent, silent,
		func() { silent(); r.noZip.Store(false) },
		func() { wantStatus(t, s, offer(Ready, "0.2.0")) })
	if want := []time.Duration{time.Hour, time.Hour, time.Hour, time.Hour, day}; !slices.Equal(waits, want) {
		t.Fatalf("waits = %v, want %v", waits, want)
	}
}

// from is s asking a server whose newest release is tag, with link as its page.
func from(s *Service, tag, link string) {
	s.able = func() error { return errors.New("on a DMG") }
	s.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		body, _ := json.Marshal(map[string]any{"tag_name": tag, "html_url": link,
			"assets": []map[string]any{{"name": "orso-aarch64-apple-darwin.app.zip", "url": "http://github.test/zip"}}})
		return &http.Response{StatusCode: http.StatusOK, Request: r, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
	})
}

// The page opens this link, so the server can't choose it.
func TestNotesLinkIsOnlyOrsosReleasePage(t *testing.T) {
	for _, link := range []string{
		"https://github.com/Blaise1030/orso/../../evil/orso/releases", // a browser opens evil/orso
		"https://evil.test/", "javascript:alert(1)", "",
	} {
		s := newService(t, "http://github.test")
		from(s, "v0.2.0", link)
		runFor(t, s, nil)
		wantStatus(t, s, offer(Manual, "0.2.0"))
	}
}

// Orso's releases are always digits.digits.digits, and dismiss takes nothing else.
func TestOddVersionIsAFailedCheck(t *testing.T) {
	s := newService(t, "http://github.test")
	from(s, "v0.2.0-call.555", "")
	if waits := runFor(t, s, nil); waits[0] != time.Hour {
		t.Errorf("waited %v, want 1h", waits[0])
	}
	wantStatus(t, s, Status{State: None})
}

func dismiss(t *testing.T, url, body string) (int, string) {
	t.Helper()
	res, err := http.Post(url+"/api/updates/dismiss", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	text, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(text)
}

// F1.4: a closed notice stays closed for that version only, also after a restart.
func TestDismissedNoticeStaysDismissed(t *testing.T) {
	r := newRelease(t, "0.2.0", "0.2.0")
	first := newService(t, r.URL)
	first.deps.Quit = nil // manual, so this runs without a Mac
	events := recorded(t, first)
	url := serve(t, first)
	runFor(t, first, nil)
	for range 2 { // closing it in a second window changes nothing
		if code, body := dismiss(t, url, `{"version":"0.2.0"}`); code != http.StatusNoContent || body != "" {
			t.Fatalf("dismiss = %d %q, want 204", code, body)
		}
	}
	want := strings.TrimSuffix(manualJSON, "}") + `,"dismissed":true}`
	if got := getStatus(t, url); got != want {
		t.Fatalf("status = %s, want %s", got, want)
	}
	if got := events(); len(got) != 2 || !strings.Contains(got[1], `"dismissed":true`) {
		t.Fatalf("events = %v, want the update, then its dismissal", got)
	}

	second := newService(t, r.URL)
	second.deps.Quit = nil
	second, err := New(&Deps{Version: "0.1.0", Arch: "aarch64", APIBase: r.URL, Emit: second.deps.Emit, PrefsDir: first.deps.PrefsDir})
	if err != nil {
		t.Fatal(err)
	}
	dismissed := offer(Manual, "0.2.0")
	dismissed.Dismissed = true
	runFor(t, second,
		func() { wantStatus(t, second, dismissed); r.publish(t, "0.3.0", "0.3.0") },
		func() { wantStatus(t, second, offer(Manual, "0.3.0")) })
}

// F1.4: About offers a closed version again once it has downloaded.
func TestClosedNoticeStillGetsTheUpdateReady(t *testing.T) {
	onMac(t)
	r := newRelease(t, "0.2.0", "0.2.0")
	first := newService(t, r.URL)
	first.signed = func(string) error { return nil }
	if err := first.dismiss("0.2.0"); err != nil {
		t.Fatal(err)
	}
	second := reopened(t, first)
	runFor(t, second, nil)
	want := offer(Ready, "0.2.0")
	want.Dismissed = true
	wantStatus(t, second, want)
}

func TestDismissNeedsAVersion(t *testing.T) {
	s := newService(t, "")
	url := serve(t, s)
	for _, body := range []string{``, `{}`, `{"version":""}`, `{"version":"v0.2.0"}`, `{"version":"0.2"}`, `{"version":"0.2.0\n"}`, `{"version":"0.2.0-beta"}`} {
		if code, text := dismiss(t, url, body); code != http.StatusBadRequest || !strings.Contains(text, `"BADREQ"`) {
			t.Errorf("dismiss %s = %d %s, want 400 BADREQ", body, code, text)
		}
	}
	if got := platform.DismissedUpdate(s.deps.PrefsDir); got != "" {
		t.Errorf("remembered %q, want nothing", got)
	}
}

// Closing Orso during a download drops it at once and leaves nothing beside the app.
func TestClosingOrsoStopsTheDownload(t *testing.T) {
	r := newRelease(t, "0.2.0", "0.2.0")
	s := newService(t, r.URL)
	s.wait = sleep
	started, dropped := make(chan struct{}), make(chan struct{})
	hang := func(w http.ResponseWriter, req *http.Request) {
		_, _ = io.WriteString(w, "PK")
		_ = http.NewResponseController(w).Flush()
		close(started)
		<-req.Context().Done()
		close(dropped)
	}
	r.onDownload.Store(&hang)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stopped := make(chan struct{})
	go func() { defer close(stopped); s.Run(ctx) }()
	soon := func(what string, ch chan struct{}) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: not within 10 seconds", what)
		}
	}
	soon("the download started", started)
	cancel()
	soon("Run returned", stopped)
	soon("the connection closed", dropped)
	if dirs := staged(t); len(dirs) != 0 {
		t.Errorf("a partial download is still there: %v", dirs)
	}
	wantStatus(t, s, Status{State: None})
}

// An unstamped build has no version to compare with, so every release would look newer.
func TestDevBuildLooksForNothing(t *testing.T) {
	r := newRelease(t, "0.2.0", "0.2.0")
	s := newService(t, r.URL)
	s.deps.Version = "dev"
	s.wait = func(context.Context, time.Duration) bool { t.Error("waiting for another check"); return false }
	s.Run(t.Context())
	if r.calls.Load() != 0 {
		t.Errorf("%d checks, want 0", r.calls.Load())
	}
	wantStatus(t, s, Status{State: None})
}
