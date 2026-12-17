package preview

// Ports of src/preview/screenshots.rs unit tests and tests/preview/screenshots.rs. The ctl
// route and its hook-token check belong to the ctl/chat port: here "the command" is a goroutine
// calling Screenshots.Request, and the window answers through Register's mux.

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash/crc32"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/Blaise1030/orso/wails/platform"
)

func header(w, h uint32) []byte {
	b := append([]byte{}, pngMagic...)
	b = binary.BigEndian.AppendUint32(b, 13)
	b = append(b, "IHDR"...)
	b = binary.BigEndian.AppendUint32(b, w)
	return binary.BigEndian.AppendUint32(b, h)
}

func TestTheSizeIsReadFromTheHeader(t *testing.T) {
	w, h, err := pngSize(header(1600, 1000))
	if err != nil || w != 1600 || h != 1000 {
		t.Fatal(w, h, err)
	}
}

func TestACutOrEmptyHeaderIsNotAPNG(t *testing.T) {
	for _, b := range [][]byte{header(1, 1)[:20], header(0, 5), pngMagic, []byte("not a png at all, no, really not.")} {
		if _, _, err := pngSize(b); err == nil {
			t.Fatal(b)
		}
	}
}

func TestACommandWaits9SecondsInsideTheClis10(t *testing.T) {
	if s := NewScreenshots("", nil); s.wait != 9*time.Second {
		t.Fatal(s.wait)
	}
}

func TestOneRequestPerProjectAndOnlyItsOwnIDTakesIt(t *testing.T) {
	reg := NewScreenshots("", nil)
	a := must2(reg.begin("a"))
	if _, _, err := reg.begin("a"); err == nil {
		t.Fatal("second request")
	}
	must2(reg.begin("b"))
	if _, ok := reg.take("b", a.requestID); ok {
		t.Fatal("b took a's id")
	}
	if _, ok := reg.take("a", "other"); ok {
		t.Fatal("other id")
	}
	if _, ok := reg.take("a", a.requestID); !ok {
		t.Fatal("own id")
	}
	must2(reg.begin("a"))
}

func must2(s slot, _ time.Duration, err error) slot { return must(s, err) }

// --- through the routes ---

const noWindow = "No orso window took the screenshot. Open this project in orso, then try again."

type shotEnv struct {
	root, project string
	reg           *fakeRegistry
	events        *fakeEvents
	shots         *Screenshots
	mux           *http.ServeMux
}

func newShotEnv(t *testing.T) *shotEnv {
	root := t.TempDir()
	e := &shotEnv{root: root, reg: newRegistry(), events: &fakeEvents{}}
	e.project = e.reg.add(t, root, "site").ID
	cfg := Config{Token: "daemon-secret", StateDir: filepath.Join(root, ".orso")}
	e.shots = NewScreenshots(cfg.StateDir, e.events)
	e.mux = http.NewServeMux()
	Register(e.mux, &Service{Config: cfg, Projects: e.reg, Origins: NewOrigins(cfg, e.reg), Screenshots: e.shots})
	return e
}

func (e *shotEnv) shotsDir(project string) string {
	return filepath.Join(e.root, ".orso", project, "screenshots")
}

func (e *shotEnv) saved(project string) []string {
	var out []string
	entries, _ := os.ReadDir(e.shotsDir(project))
	for _, d := range entries {
		out = append(out, d.Name())
	}
	return out
}

// png: a signature, an IHDR for w × h and an IEND; the daemon reads only the header.
func png(w, h uint32) []byte {
	chunk := func(out []byte, kind string, data []byte) []byte {
		out = binary.BigEndian.AppendUint32(out, uint32(len(data)))
		out = append(out, kind...)
		out = append(out, data...)
		return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(append([]byte(kind), data...)))
	}
	ihdr := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, w), h)
	ihdr = append(ihdr, 8, 6, 0, 0, 0)
	out := chunk(append([]byte{}, pngMagic...), "IHDR", ihdr)
	return chunk(out, "IEND", nil)
}

func (e *shotEnv) answer(project, id, contentType string, body []byte) (int, map[string]any) {
	r := httptest.NewRequest("POST", "/api/projects/"+project+"/screenshots/"+id, bytes.NewReader(body))
	r.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	e.mux.ServeHTTP(w, r)
	var v map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	return w.Code, v
}

type cmdResult struct {
	shot Shot
	err  error
}

// command runs `orso ctl screenshot` for the project in the background.
func (e *shotEnv) command(ctx context.Context) chan cmdResult {
	out := make(chan cmdResult, 1)
	go func() {
		s, err := e.shots.Request(ctx, e.project, "/", "desktop")
		out <- cmdResult{s, err}
	}()
	return out
}

func nextCapture(t *testing.T, ch chan map[string]any) map[string]any {
	t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case ev := <-ch:
			if ev["type"] == "preview.capture" {
				return ev
			}
		case <-deadline:
			t.Fatal("no preview.capture")
		}
	}
}

// window: a fake orso window that answers the next capture with png, as the app does.
func (e *shotEnv) window(t *testing.T, png []byte) chan map[string]any {
	ch := e.events.subscribe()
	out := make(chan map[string]any, 1)
	go func() {
		ev := nextCapture(t, ch)
		if s, v := e.answer(e.project, ev["requestId"].(string), "image/png", png); s != 200 {
			t.Errorf("answer: %d %v", s, v)
		}
		out <- ev
	}()
	return out
}

func status(err error) int {
	var e *platform.Error
	if errors.As(err, &e) {
		return e.Status
	}
	if err == nil {
		return 200
	}
	return 500
}

func TestAnAnsweredRequestGetsTheSavedPNGPathAndItsSize(t *testing.T) {
	e := newShotEnv(t)
	window := e.window(t, png(1440, 900))
	res := <-e.command(context.Background())
	if res.err != nil {
		t.Fatal(res.err)
	}
	ev := <-window
	if ev["projectId"] != e.project || ev["path"] != "/" || ev["device"] != "desktop" {
		t.Fatal(ev)
	}
	if !filepath.IsAbs(res.shot.Path) || filepath.Dir(res.shot.Path) != e.shotsDir(e.project) {
		t.Fatal(res.shot.Path)
	}
	if !bytes.Equal(must(os.ReadFile(res.shot.Path)), png(1440, 900)) || res.shot.Width != 1440 || res.shot.Height != 900 {
		t.Fatal(res.shot)
	}
}

func TestTheFileIsNamedByTheDaemonNeverByTheRequestID(t *testing.T) {
	e := newShotEnv(t)
	window := e.window(t, png(10, 10))
	if res := <-e.command(context.Background()); res.err != nil {
		t.Fatal(res.err)
	}
	id := (<-window)["requestId"].(string)
	saved := e.saved(e.project)
	if len(saved) != 1 || !strings.HasSuffix(saved[0], ".png") || strings.Contains(saved[0], id) {
		t.Fatal(saved, id)
	}
}

func TestAScreenshotLeavesTheProjectCheckoutUntouched(t *testing.T) {
	e := newShotEnv(t)
	dir := filepath.Join(e.root, e.project)
	before := gitStatus(t, dir, "--ignored")
	for range 3 {
		window := e.window(t, png(1440, 900))
		if res := <-e.command(context.Background()); res.err != nil {
			t.Fatal(res.err)
		}
		<-window
	}
	if len(e.saved(e.project)) != 3 || strings.HasPrefix(e.shotsDir(e.project), dir+"/") {
		t.Fatal(e.saved(e.project))
	}
	if gitStatus(t, dir, "--ignored") != before {
		t.Fatal("git status changed")
	}
}

func TestWithNoWindowAnsweringItFailsInTimeAndALateAnswerIsRefused(t *testing.T) {
	e := newShotEnv(t)
	e.shots.SetWait(100 * time.Millisecond)
	ch := e.events.subscribe()
	started := time.Now()
	res := <-e.command(context.Background())
	if time.Since(started) > 5*time.Second || status(res.err) != 504 || res.err.Error() != noWindow {
		t.Fatal(res.err)
	}
	id := nextCapture(t, ch)["requestId"].(string)
	if s, _ := e.answer(e.project, id, "image/png", png(1440, 900)); s != 404 {
		t.Fatal(s)
	}
	if len(e.saved(e.project)) != 0 {
		t.Fatal("saved")
	}
	e.shots.SetWait(9 * time.Second)
	window := e.window(t, png(10, 10))
	if res := <-e.command(context.Background()); res.err != nil {
		t.Fatal(res.err)
	}
	<-window
}

// waiting starts a command and returns it with the request id the app is asked to answer.
func (e *shotEnv) waiting(t *testing.T) (chan cmdResult, string) {
	ch := e.events.subscribe()
	cmd := e.command(context.Background())
	return cmd, nextCapture(t, ch)["requestId"].(string)
}

func TestAnAnswerThatIsNotAWholePNGOrIsTooBigSavesNothing(t *testing.T) {
	e := newShotEnv(t)
	cmd, id := e.waiting(t)
	zero := png(10, 10)
	copy(zero[16:20], []byte{0, 0, 0, 0})
	tooBig := append(png(10, 10), make([]byte, MaxPNGBytes+1-len(png(10, 10)))...)
	justFits := append(png(10, 10), make([]byte, MaxPNGBytes-len(png(10, 10)))...)
	for _, c := range []struct {
		what, ct string
		body     []byte
		want     int
	}{
		{"a JPEG", "image/png", []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 0}, 400},
		{"a GIF", "image/png", []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;"), 400},
		{"a WebP", "image/png", []byte("RIFF\x04\x00\x00\x00WEBPVP8 "), 400},
		{"text", "image/png", []byte("<svg onload=alert(1)>"), 400},
		{"only the signature", "image/png", png(10, 10)[:8], 400},
		{"a header cut short", "image/png", png(10, 10)[:20], 400},
		{"a 0 px image", "image/png", zero, 400},
		{"a PNG sent as text", "text/plain", png(10, 10), 400},
		{"over 4 MiB", "image/png", tooBig, 413},
	} {
		if s, v := e.answer(e.project, id, c.ct, c.body); s != c.want {
			t.Errorf("%s: %d %v", c.what, s, v)
		}
		if len(e.saved(e.project)) != 0 {
			t.Fatalf("%s was saved", c.what)
		}
	}
	if s, v := e.answer(e.project, id, "image/png", justFits); s != 200 {
		t.Fatal(s, v)
	}
	if res := <-cmd; res.err != nil || len(e.saved(e.project)) != 1 {
		t.Fatal(res.err)
	}
}

func TestARequestIDOfAnotherProjectOrAnUnknownOneIsA404(t *testing.T) {
	e := newShotEnv(t)
	other := e.reg.add(t, e.root, "other").ID
	cmd, id := e.waiting(t)
	for _, c := range [][2]string{{other, id}, {e.project, "nope"}} {
		if s, _ := e.answer(c[0], c[1], "image/png", png(10, 10)); s != 404 {
			t.Fatal(c, s)
		}
		if len(e.saved(c[0])) != 0 {
			t.Fatal("saved")
		}
	}
	if s, _ := e.answer(e.project, id, "image/png", png(10, 10)); s != 200 {
		t.Fatal(s)
	}
	if res := <-cmd; res.err != nil {
		t.Fatal(res.err)
	}
}

func TestAWindowThatCannotTakeItFailsTheCommandWithItsMessage(t *testing.T) {
	e := newShotEnv(t)
	cmd, id := e.waiting(t)
	body := must(json.Marshal(map[string]any{"error": "The page took too long to capture."}))
	if s, _ := e.answer(e.project, id, "application/json", body); s != 200 {
		t.Fatal(s)
	}
	res := <-cmd
	if res.err == nil || res.err.Error() != "The page took too long to capture." || len(e.saved(e.project)) != 0 {
		t.Fatal(res.err)
	}
}

func TestAWindowsMessageReachesTheAgentShortAndOnOneLine(t *testing.T) {
	e := newShotEnv(t)
	cmd, id := e.waiting(t)
	hostile := "boom\n\x1b[31m\u202e\u200b\U000e0041" + strings.Repeat("x", 2000)
	if s, _ := e.answer(e.project, id, "application/json", must(json.Marshal(map[string]any{"error": hostile}))); s != 200 {
		t.Fatal(s)
	}
	msg := (<-cmd).err.Error()
	if !strings.HasPrefix(msg, "boom") || utf8.RuneCountInString(msg) > 300 || strings.ContainsAny(msg, "\n\x1b\u202e\u200b\U000e0041") {
		t.Fatalf("%q", msg)
	}
}

func TestASecondRequestWhileOneWaitsIsRefusedAndTheFirstIsNotDisturbed(t *testing.T) {
	e := newShotEnv(t)
	first, id := e.waiting(t)
	if res := <-e.command(context.Background()); status(res.err) != 409 || res.err.Error() != "A screenshot is already being taken, try again." {
		t.Fatal(res.err)
	}
	if s, _ := e.answer(e.project, id, "image/png", png(10, 10)); s != 200 {
		t.Fatal(s)
	}
	if res := <-first; res.err != nil {
		t.Fatal(res.err)
	}
}

func TestTheSizeReportedIsThePNGsOwn(t *testing.T) {
	e := newShotEnv(t)
	window := e.window(t, png(1000, 625))
	res := <-e.command(context.Background())
	<-window
	if res.err != nil || res.shot.Width != 1000 || res.shot.Height != 625 {
		t.Fatal(res)
	}
}

func TestAPNGSignatureWithoutAHeaderChunkOrAJSONAnswerWithoutAMessageIsRefused(t *testing.T) {
	e := newShotEnv(t)
	cmd, id := e.waiting(t)
	wrong := png(10, 10)
	copy(wrong[12:16], "IDAT")
	for _, c := range []struct {
		what, ct string
		body     []byte
	}{
		{"a PNG whose first chunk is not IHDR", "image/png", wrong},
		{"JSON without an error", "application/json", []byte("{}")},
		{"JSON with an empty error", "application/json", []byte(`{"error": "  "}`)},
		{"JSON that is not JSON", "application/json", []byte("nope")},
	} {
		if s, v := e.answer(e.project, id, c.ct, c.body); s != 400 {
			t.Errorf("%s: %d %v", c.what, s, v)
		}
	}
	if len(e.saved(e.project)) != 0 {
		t.Fatal("saved")
	}
	if s, _ := e.answer(e.project, id, "image/png", png(10, 10)); s != 200 {
		t.Fatal(s)
	}
	if res := <-cmd; res.err != nil {
		t.Fatal(res.err)
	}
}

func TestWhenTwoWindowsAnswerTheFirstWinsAndOneFileIsSaved(t *testing.T) {
	e := newShotEnv(t)
	cmd, id := e.waiting(t)
	if s, _ := e.answer(e.project, id, "image/png", png(10, 10)); s != 200 {
		t.Fatal(s)
	}
	if s, _ := e.answer(e.project, id, "image/png", png(20, 20)); s != 404 {
		t.Fatal(s)
	}
	if res := <-cmd; res.err != nil || res.shot.Width != 10 || len(e.saved(e.project)) != 1 {
		t.Fatal(res)
	}
}

// F3.5: a window that can't take it, answering first, wins too: a later PNG is refused and saves nothing.
func TestWhenAWindowsReasonComesFirstALaterPNGIsRefused(t *testing.T) {
	e := newShotEnv(t)
	cmd, id := e.waiting(t)
	if s, _ := e.answer(e.project, id, "application/json", must(json.Marshal(map[string]any{"error": "no bridge"}))); s != 200 {
		t.Fatal(s)
	}
	if s, _ := e.answer(e.project, id, "image/png", png(10, 10)); s != 404 {
		t.Fatal(s)
	}
	if res := <-cmd; res.err == nil || res.err.Error() != "no bridge" || len(e.saved(e.project)) != 0 {
		t.Fatal(res, e.saved(e.project))
	}
}

func TestACommandThatGoesAwayFreesTheProjectForTheNextOne(t *testing.T) {
	e := newShotEnv(t)
	ch := e.events.subscribe()
	ctx, cancel := context.WithCancel(context.Background())
	first := e.command(ctx)
	id := nextCapture(t, ch)["requestId"].(string)
	cancel()
	<-first
	if s, _ := e.answer(e.project, id, "image/png", png(10, 10)); s != 404 {
		t.Fatal(s)
	}
	window := e.window(t, png(10, 10))
	if res := <-e.command(context.Background()); res.err != nil {
		t.Fatal(res.err)
	}
	<-window
}

func TestAScreenshotThatCannotBeSavedSaysSoInsteadOfBlamingTheWindows(t *testing.T) {
	e := newShotEnv(t)
	blocker := e.shotsDir(e.project)
	os.MkdirAll(filepath.Dir(blocker), 0o755)
	os.WriteFile(blocker, []byte("in the way"), 0o644)
	cmd, id := e.waiting(t)
	if s, _ := e.answer(e.project, id, "image/png", png(10, 10)); s != 500 {
		t.Fatal(s)
	}
	res := <-cmd
	if status(res.err) == 504 || res.err.Error() != "The screenshot couldn't be saved." {
		t.Fatal(res.err)
	}
}

func TestShotTargetKeepsPathsOnThePreviewAndKnowsThreeDevices(t *testing.T) {
	for _, ok := range [][2]string{{"/", "desktop"}, {"/about", "tablet"}, {"/posts/a?x=1&y=%20#top", "mobile"}, {"/@x/y:z", "desktop"}} {
		if p, d, err := ShotTarget(ok[0], ok[1]); err != nil || p != ok[0] || d != ok[1] {
			t.Fatal(ok, p, d, err)
		}
	}
	if p, d, err := ShotTarget("", ""); err != nil || p != "/" || d != "desktop" {
		t.Fatal(p, d, err)
	}
	for _, bad := range []string{"about", "https://x.test/", "//x.test", `/\x.test`, "/a b", "/a\tb", "/" + strings.Repeat("a", 2048)} {
		if _, _, err := ShotTarget(bad, "desktop"); status(err) != 400 {
			t.Fatal(bad, err)
		}
	}
	for _, bad := range []string{"tv", "Desktop", " mobile"} {
		if _, _, err := ShotTarget("/", bad); status(err) != 400 || err.Error() != `--device must be desktop, tablet or mobile, not "`+bad+`"` {
			t.Fatal(bad, err)
		}
	}
}

// F4.2: saving a screenshot deletes the oldest PNGs, by modified time, until 10 remain.
func TestOnlyTheNewest10ScreenshotsAreKept(t *testing.T) {
	e := newShotEnv(t)
	dir := e.shotsDir(e.project)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	put := func(name string, ageMinutes int) {
		p := filepath.Join(dir, name)
		at := time.Now().Add(-time.Duration(ageMinutes) * time.Minute)
		if err := os.WriteFile(p, png(10, 10), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	// 13 earlier screenshots, their names and ages in no particular order. The new one makes 14,
	// so the 4 oldest (ages 13, 12, 11, 10) go.
	ages := map[string]int{"m": 5, "a": 13, "k": 1, "c": 9, "z": 12, "b": 7, "y": 2, "d": 11,
		"x": 6, "e": 3, "w": 10, "f": 8, "v": 4}
	for name, age := range ages {
		put(name+".png", age)
	}
	put("notes.txt", 60) // not a screenshot: left alone however old it is
	window := e.window(t, png(10, 10))
	res := <-e.command(context.Background())
	<-window
	if res.err != nil {
		t.Fatal(res.err)
	}
	got := e.saved(e.project)
	want := []string{filepath.Base(res.shot.Path), "b.png", "c.png", "e.png", "f.png", "k.png",
		"m.png", "notes.txt", "v.png", "x.png", "y.png"}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("kept %v, want %v", got, want)
	}
}

// F4.2 boundary: with 10 PNGs after a save, nothing is deleted.
func TestTenScreenshotsAreAllKept(t *testing.T) {
	e := newShotEnv(t)
	dir := e.shotsDir(e.project)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var want []string
	for i := range 9 {
		p := filepath.Join(dir, string(rune('a'+i))+".png")
		at := time.Now().Add(-time.Duration(i+1) * time.Minute)
		if err := os.WriteFile(p, png(10, 10), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
		want = append(want, filepath.Base(p))
	}
	window := e.window(t, png(10, 10))
	res := <-e.command(context.Background())
	<-window
	if res.err != nil {
		t.Fatal(res.err)
	}
	want = append(want, filepath.Base(res.shot.Path))
	slices.Sort(want)
	if got := e.saved(e.project); !slices.Equal(got, want) {
		t.Fatalf("kept %v, want %v", got, want)
	}
}
