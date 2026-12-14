package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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
