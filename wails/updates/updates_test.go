package updates

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// release is a fake api.github.com with one release, v<version>, whose Apple Silicon zip holds an
// unsigned orso.app that says it is version inside.
type release struct {
	*httptest.Server
	calls, downloads atomic.Int32
	latest           atomic.Pointer[published]
	apiStatus        atomic.Int32 // what the API answers instead, when set
	needs            string       // the oldest macOS the app opens on; 11.0 when empty
	noZip            atomic.Bool  // this chip's zip isn't uploaded yet
	failDownload     atomic.Bool
	onDownload       atomic.Pointer[func(http.ResponseWriter, *http.Request)] // runs before the zip is sent
}

type published struct {
	version string
	zip     []byte
}

// publish makes version the latest release, with an app that says it is inside.
func (r *release) publish(t *testing.T, version, inside string) {
	t.Helper()
	var app bytes.Buffer
	z := zip.NewWriter(&app)
	for name, text := range map[string]string{
		"orso.app/Contents/Info.plist": `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict>` +
			`<key>CFBundleExecutable</key><string>orso</string>` +
			`<key>LSMinimumSystemVersion</key><string>` + cmp.Or(r.needs, "11.0") + `</string>` +
			`<key>CFBundleShortVersionString</key><string>` + inside + `</string></dict></plist>`,
		"orso.app/Contents/MacOS/orso": "#!/bin/sh\n",
	} {
		h := &zip.FileHeader{Name: name}
		h.SetMode(0o755)
		w, err := z.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(w, text)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	r.latest.Store(&published{version, app.Bytes()})
}

func newRelease(t *testing.T, version, inside string) *release {
	t.Helper()
	r := &release{}
	r.start(t, version, inside)
	return r
}

func (r *release) start(t *testing.T, version, inside string) {
	t.Helper()
	r.publish(t, version, inside)
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.calls.Add(1)
		latest := r.latest.Load()
		switch req.URL.Path {
		case "/repos/Blaise1030/orso/releases/latest":
			if code := r.apiStatus.Load(); code != 0 {
				w.WriteHeader(int(code))
				return
			}
			var assets []map[string]any
			// The DMG comes first: the package can't install one, so picking it must fail the test.
			for _, name := range []string{"orso-aarch64-apple-darwin.dmg", "orso-x86_64-apple-darwin.app.zip", "orso-aarch64-apple-darwin.app.zip"} {
				if r.noZip.Load() && name == "orso-aarch64-apple-darwin.app.zip" {
					continue
				}
				assets = append(assets, map[string]any{"name": name, "url": r.URL + "/asset/" + name})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": "v" + latest.version,
				"html_url": "https://github.com/Blaise1030/orso/releases/tag/v" + latest.version, "assets": assets})
		case "/asset/orso-aarch64-apple-darwin.app.zip":
			r.downloads.Add(1)
			if f := r.onDownload.Load(); f != nil {
				(*f)(w, req)
			}
			if r.failDownload.Load() {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_, _ = w.Write(latest.zip)
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(r.Close)
}

// onMac skips a test that needs Apple's tools; CI runs them in its macOS job.
func onMac(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "darwin" {
		t.Skip("needs codesign and plutil")
	}
}

// staged lists the downloaded copies beside the running program (here, the test binary).
func staged(t *testing.T) []string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		t.Fatal(err)
	}
	dirs, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), "wails-update-*"))
	return dirs
}

// newService is v0.1.0 of an app that can be replaced; its Run checks once.
func newService(t *testing.T, api string) *Service {
	t.Helper()
	s, err := New(&Deps{Version: "0.1.0", Arch: "aarch64", APIBase: api, Quit: func() { t.Error("Orso quit") },
		Emit: func(string, map[string]any) {}, PrefsDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	s.swap = func() error { t.Error("the swap started"); return nil }
	s.able = func() error { return nil }
	s.wait = func(context.Context, time.Duration) bool { return false }
	t.Cleanup(func() {
		for _, dir := range staged(t) {
			_ = os.RemoveAll(dir)
		}
	})
	return s
}

func serve(t *testing.T, s *Service) string {
	t.Helper()
	mux := http.NewServeMux()
	Register(mux, s)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv.URL
}

func getStatus(t *testing.T, url string) string {
	t.Helper()
	res, err := http.Get(url + "/api/updates")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return strings.TrimSpace(string(body))
}

func restart(t *testing.T, url string) (int, string) {
	t.Helper()
	res, err := http.Post(url+"/api/updates/restart", "application/json", strings.NewReader(`{"force":false}`))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(body)
}

const (
	notes      = `"version":"0.2.0","notesUrl":"https://github.com/Blaise1030/orso/releases/tag/v0.2.0"}`
	readyJSON  = `{"state":"ready",` + notes
	manualJSON = `{"state":"manual",` + notes
	noneJSON   = `{"state":"none"}`
)

// readyService has v0.2.0 downloaded and ready, with the signature check replaced by one that passes.
func readyService(t *testing.T) (*Service, string) {
	t.Helper()
	onMac(t)
	s := newService(t, newRelease(t, "0.2.0", "0.2.0").URL)
	s.signed = func(string) error { return nil }
	url := serve(t, s)
	s.Run(t.Context())
	if got := getStatus(t, url); got != readyJSON {
		t.Fatalf("status = %s, want %s", got, readyJSON)
	}
	if n := len(staged(t)); n != 1 {
		t.Fatalf("%d downloaded copies, want 1", n)
	}
	return s, url
}

// F2.1: Orso answers the request, then quits. Quit waits here for the answer to arrive, so quitting
// first would time out.
func TestRestartAnswersBeforeQuitting(t *testing.T) {
	s, url := readyService(t)
	answered, quit := make(chan struct{}), make(chan error, 1)
	swaps := 0
	s.swap = func() error { swaps++; return nil }
	s.deps.Quit = func() {
		select {
		case <-answered:
			quit <- nil
		case <-time.After(5 * time.Second):
			quit <- fmt.Errorf("Orso quit before the 202 arrived")
		}
	}
	res, err := http.Post(url+"/api/updates/restart", "application/json", strings.NewReader(`{"force":false}`))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	close(answered)
	if res.StatusCode != http.StatusAccepted {
		t.Fatalf("restart = %d, want 202", res.StatusCode)
	}
	select {
	case err := <-quit:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Orso never quit")
	}
	if swaps != 1 {
		t.Fatalf("the swap started %d times, want 1", swaps)
	}
	// Orso is closing: a second click must not start a second swap or touch the copy being installed.
	if code, body := restart(t, url); code != http.StatusConflict || !strings.Contains(body, `"not_ready"`) {
		t.Fatalf("second restart = %d %s, want 409 not_ready", code, body)
	}
	if swaps != 1 || len(staged(t)) != 1 {
		t.Fatalf("after a second restart: %d swaps, %d copies; want 1 and 1", swaps, len(staged(t)))
	}
}

// F2.1: when the swap can't start, quitting would close Orso without updating it.
func TestRestartStaysOpenWhenTheSwapCannotStart(t *testing.T) {
	s, url := readyService(t) // its Quit fails the test when called
	s.swap = func() error { return errors.New("no helper") }
	if code, _ := restart(t, url); code != http.StatusInternalServerError {
		t.Fatalf("restart = %d, want 500", code)
	}
	if got := getStatus(t, url); got != manualJSON {
		t.Fatalf("status = %s, want %s", got, manualJSON)
	}
}

// Starting the installer can take up to 30 seconds; the page must still get an answer meanwhile.
func TestStatusAnswersWhileTheSwapStarts(t *testing.T) {
	s, url := readyService(t)
	swapping, release := make(chan struct{}), make(chan struct{})
	s.swap = func() error { close(swapping); <-release; return errors.New("no helper") }
	done := make(chan struct{})
	go func() { defer close(done); restart(t, url) }()
	<-swapping
	client := http.Client{Timeout: 10 * time.Second}
	res, err := client.Get(url + "/api/updates")
	close(release)
	<-done
	if err != nil {
		t.Fatalf("GET /api/updates hung: %v", err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Errorf("GET /api/updates = %d, want 200", res.StatusCode)
	}
}

// F2.1: with nothing downloaded there is nothing to restart into.
func TestRestartWithoutAnUpdateIsRefused(t *testing.T) {
	url := serve(t, newService(t, ""))
	if code, body := restart(t, url); code != http.StatusConflict || !strings.Contains(body, `"not_ready"`) {
		t.Fatalf("restart = %d %s, want 409 not_ready", code, body)
	}
}

// F4.1, end to end: an unsigned app is deleted and never offered.
func TestUnsignedAppIsDeletedAndNotOffered(t *testing.T) {
	onMac(t)
	r := newRelease(t, "0.2.0", "0.2.0")
	s := newService(t, r.URL)
	url := serve(t, s)
	s.Run(t.Context())
	if r.downloads.Load() != 1 {
		t.Fatalf("%d downloads, want 1", r.downloads.Load())
	}
	if got := getStatus(t, url); got != manualJSON {
		t.Fatalf("status = %s, want %s", got, manualJSON)
	}
	if dirs := staged(t); len(dirs) != 0 {
		t.Fatalf("the refused copy is still there: %v", dirs)
	}
	if code, _ := restart(t, url); code != http.StatusConflict {
		t.Fatalf("restart = %d, want 409", code)
	}
}

// F4.1: another developer's app is refused for its team alone. Asked for its own identifier, it fails
// with Orso's team and passes with its own, so each half of the requirement is known to count.
func TestAppSignedByAnotherTeamIsRefused(t *testing.T) {
	onMac(t)
	verify := func(app, requirement string) error {
		return exec.Command("/usr/bin/codesign", "--verify", "-R", requirement, app).Run()
	}
	signature := regexp.MustCompile(`(?s)Identifier=(\S+).*TeamIdentifier=([A-Z0-9]{10})\n`)
	apps, _ := filepath.Glob("/Applications/*.app")
	for _, app := range apps {
		out, _ := exec.Command("/usr/bin/codesign", "-dv", app).CombinedOutput()
		m := signature.FindStringSubmatch(string(out))
		if m == nil || m[2] == "AXS6M3D9AK" {
			continue
		}
		sameID := strings.Replace(orsoSignature, "io.github.blaise1030.orso", m[1], 1)
		if verify(app, strings.Replace(sameID, "AXS6M3D9AK", m[2], 1)) != nil {
			continue // damaged, or from the App Store, whose certificate names Apple instead of the team
		}
		if err := signedByOrso(app); err == nil {
			t.Fatalf("%s was accepted", app)
		}
		if verify(app, sameID) == nil {
			t.Fatalf("%s: the requirement doesn't check the team", app)
		}
		return
	}
	t.Skip("needs an app from another developer in /Applications, as on GitHub's macOS runners")
}

// F4.1: only a Developer ID certificate, the kind releases use, is accepted. Calculator is validly
// signed by Apple with another kind, so without the team it must still be refused.
func TestAppWithoutADeveloperIDCertificateIsRefused(t *testing.T) {
	onMac(t)
	const app = "/System/Applications/Calculator.app"
	anyTeam := strings.Replace(orsoSignature, ` and certificate leaf[subject.OU] = "AXS6M3D9AK"`, "", 1)
	anyTeam = strings.Replace(anyTeam, "io.github.blaise1030.orso", "com.apple.calculator", 1)
	if err := exec.Command("/usr/bin/codesign", "--verify", "-R", `=anchor apple generic and identifier "com.apple.calculator"`, app).Run(); err != nil {
		t.Fatalf("Calculator should be validly signed: %v", err)
	}
	if exec.Command("/usr/bin/codesign", "--verify", "-R", anyTeam, app).Run() == nil {
		t.Fatal("the requirement doesn't check the kind of certificate")
	}
}

// F2.1: the package replaces the outermost .app folder, which must be Orso itself.
func TestInsideAnotherAppFolder(t *testing.T) {
	for exe, want := range map[string]bool{
		"/Applications/orso.app/Contents/MacOS/orso":          false,
		"/Users/me/my.app/orso.app/Contents/MacOS/orso":       true,
		"/Users/me/my.app/build/orso.app/Contents/MacOS/orso": true,
		"/Users/me/my.apps/orso.app/Contents/MacOS/orso":      false,
		"/usr/local/bin/orso":                                 false,
	} {
		if got := insideAnotherApp(exe); got != want {
			t.Errorf("insideAnotherApp(%s) = %v, want %v", exe, got, want)
		}
	}
}

// F4.2: a genuine build of any other version is refused.
func TestOtherVersionInsideIsRefused(t *testing.T) {
	onMac(t)
	for _, inside := range []string{"0.1.9", "0.3.0"} {
		t.Run(inside, func(t *testing.T) {
			s := newService(t, newRelease(t, "0.2.0", inside).URL)
			s.signed = func(string) error { return nil } // only the version can fail it
			url := serve(t, s)
			s.Run(t.Context())
			if got := getStatus(t, url); got != manualJSON {
				t.Fatalf("status = %s, want %s", got, manualJSON)
			}
			if dirs := staged(t); len(dirs) != 0 {
				t.Fatalf("the refused copy is still there: %v", dirs)
			}
		})
	}
}

// F4.3: both checks run again at the click. A failure leaves Orso open with the download link.
func TestRestartChecksTheCopyAgain(t *testing.T) {
	for name, spoil := range map[string]func(t *testing.T, s *Service){
		"signature": func(_ *testing.T, s *Service) { s.signed = signedByOrso },
		"version": func(t *testing.T, _ *Service) {
			plist := filepath.Join(staged(t)[0], "orso.app/Contents/Info.plist")
			text, err := os.ReadFile(plist)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(plist, bytes.ReplaceAll(text, []byte("0.2.0"), []byte("0.1.9")), 0o644); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, url := readyService(t) // its swap and Quit fail the test when called
			spoil(t, s)
			if code, body := restart(t, url); code != http.StatusConflict || !strings.Contains(body, `"not_ready"`) {
				t.Fatalf("restart = %d %s, want 409 not_ready", code, body)
			}
			if got := getStatus(t, url); got != manualJSON {
				t.Fatalf("status = %s, want %s", got, manualJSON)
			}
			if dirs := staged(t); len(dirs) != 0 {
				t.Fatalf("the refused copy is still there: %v", dirs)
			}
		})
	}
}

// A version this Mac can't open would replace one that works, and nothing would bring it back: Wails' helper
// only sees that the new app was asked to open.
func TestAppForANewerMacOSIsRefused(t *testing.T) {
	onMac(t)
	for needs, want := range map[string]State{"99.0": Manual, "10.9": Ready, "soon": Manual} {
		t.Run(needs, func(t *testing.T) {
			r := &release{needs: needs}
			r.start(t, "0.2.0", "0.2.0")
			s := newService(t, r.URL)
			s.signed = func(string) error { return nil }
			runFor(t, s, nil)
			wantStatus(t, s, offer(want, "0.2.0"))
			if dirs := staged(t); want == Manual && len(dirs) != 0 {
				t.Errorf("the refused copy is still there: %v", dirs)
			}
		})
	}
}

// A released app gets its updates from api.github.com, with nothing to set.
func TestReleasedAppUpdatesFromGitHub(t *testing.T) {
	onMac(t)
	r := newRelease(t, "0.2.0", "0.2.0")
	s := newService(t, "")
	var hosts []string
	s.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		hosts = append(hosts, req.URL.Scheme+"://"+req.URL.Host)
		return toServer(r.URL).RoundTrip(req) // api.github.com is the fake
	})
	s.signed = func(string) error { return nil }
	runFor(t, s, nil)
	wantStatus(t, s, offer(Ready, "0.2.0"))
	if len(hosts) == 0 || hosts[0] != "https://api.github.com" {
		t.Errorf("asked %v, want https://api.github.com first", hosts)
	}
}

// Outside the Mac app there are no Deps: the routes answer, and nothing can update.
func TestOutsideTheMacApp(t *testing.T) {
	s, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	url := serve(t, s)
	s.Run(t.Context())
	if got := getStatus(t, url); got != noneJSON {
		t.Fatalf("status = %s, want %s", got, noneJSON)
	}
	if code, _ := restart(t, url); code != http.StatusConflict {
		t.Fatalf("restart = %d, want 409", code)
	}
}

// toServer sends every request to the server at base.
func toServer(base string) http.RoundTripper {
	return rewrite(strings.TrimPrefix(base, "http://"))
}

type rewrite string

func (host rewrite) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Scheme, r.URL.Host = "http", string(host)
	return http.DefaultTransport.RoundTrip(r)
}
