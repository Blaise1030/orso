package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"testing/fstest"
)

func TestDesktopMarker(t *testing.T) {
	web := fstest.MapFS{"index.html": {Data: []byte("<html><head></head></html>")}, "assets/a.js": {Data: []byte("js")}}
	shell := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "shell "+r.URL.Path) })
	full := false
	srv := httptest.NewServer(desktopShellHandler(web, func() bool { return full })(shell))
	defer srv.Close()
	read := func(path string, cookie bool) string {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		if cookie {
			req.AddCookie(&http.Cookie{Name: desktopCookie, Value: "macos"})
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return string(b)
	}
	if got := read("/p/demo", false); got != "shell /p/demo" {
		t.Errorf("browser got %q", got)
	}
	if page := read("/p/demo", true); !strings.Contains(page, `dataset.desktop = "macos"`) || strings.Contains(page, "data-fullscreen") {
		t.Error("desktop shell missed the marker, or marked a windowed page full screen")
	}
	full = true
	if !strings.Contains(read("/p/demo", true), `toggleAttribute("data-fullscreen", true)`) {
		t.Error("a page loaded in full screen kept the traffic-light padding")
	}
	full = false
	if got := read("/assets/a.js", true); got != "shell /assets/a.js" {
		t.Errorf("asset: %q", got)
	}
	if got := read("/api/projects", true); got != "shell /api/projects" {
		t.Errorf("daemon path: %q", got)
	}
	if !strings.Contains(read("/sw.js", true), "unregister") {
		t.Error("service worker not replaced")
	}
	res, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Get(srv.URL + "/desktop")
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusFound || len(res.Cookies()) != 1 || res.Cookies()[0].Name != desktopCookie {
		t.Errorf("/desktop: %d %v", res.StatusCode, res.Cookies())
	}
}

func TestLaunchPathLeadsWithHomebrewAndEndsWithTheSystem(t *testing.T) {
	got := launchPath("/Users/me/bin:/usr/bin::/opt/homebrew/bin")
	want := "/opt/homebrew/bin:/usr/local/bin:/Users/me/bin:/usr/bin:/bin:/usr/sbin:/sbin"
	if got != want {
		t.Fatalf("got %q", got)
	}
}

func TestListenFallsBackToAFreePortWhenTaken(t *testing.T) {
	taken, err := listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	ln, err := listen(taken.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if ln.Addr().String() == taken.Addr().String() {
		t.Fatal("bound the taken port")
	}
}

// The update prompt links orso-<desktopArch>-apple-darwin.dmg (web/src/app/desktopUpdateCheck.ts),
// so the shell must name the Mac's chip from the hardware, not from this build's GOARCH.
func TestDesktopShellMarksTheHardwareChip(t *testing.T) {
	// sysctl's int32 1, its last NUL trimmed; any other name is missing.
	answers := func(set ...string) func(string) (string, error) {
		return func(name string) (string, error) {
			for _, s := range set {
				if s == name {
					return "\x01\x00\x00", nil
				}
			}
			return "", syscall.ENOENT
		}
	}
	for _, c := range []struct {
		name   string
		sysctl func(string) (string, error)
		want   string
	}{
		{"Apple silicon, native build", answers("hw.optional.arm64"), "aarch64"},
		{"Intel build under Rosetta on Apple silicon", answers("hw.optional.arm64", "sysctl.proc_translated"), "aarch64"},
		{"Intel Mac, which has no hw.optional.arm64", answers(), "x86_64"},
		{"hw.optional.arm64 present but 0", func(string) (string, error) { return "\x00\x00\x00", nil }, "x86_64"},
	} {
		t.Run(c.name, func(t *testing.T) {
			defer func(old func(string) (string, error)) { sysctl = old }(sysctl)
			sysctl = c.sysctl
			web := fstest.MapFS{"index.html": {Data: []byte("<html><head></head></html>")}}
			h := desktopShellHandler(web, func() bool { return false })(http.NotFoundHandler())
			req := httptest.NewRequest("GET", "/", nil)
			req.AddCookie(&http.Cookie{Name: desktopCookie, Value: "macos"})
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if want := `document.documentElement.dataset.desktopArch = "` + c.want + `";`; !strings.Contains(rec.Body.String(), want) {
				t.Errorf("page lacks %s:\n%s", want, rec.Body.String())
			}
		})
	}
}

// The real probe decodes this Mac's sysctl answer as the sysctl tool does (the cases above fake it).
func TestMachineArchReadsTheRealHardware(t *testing.T) {
	out, err := exec.Command("/usr/sbin/sysctl", "-n", "hw.optional.arm64").Output()
	want := "x86_64"
	if err == nil && strings.TrimSpace(string(out)) == "1" {
		want = "aarch64"
	}
	if got := machineArch(); got != want {
		t.Fatalf("machineArch() = %q, sysctl says %q", got, want)
	}
}
