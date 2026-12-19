package files

// Ports of the /api/tree and /api/file tests in tests/checkpoints/checkpoints.rs.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

const welcome = "src/content/posts/hello-orso.md"

// project stands in for the scaffolded starter: a git repo at <tmp>/site with a few files.
func project(t *testing.T) (http.Handler, string, string) {
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "site")
	for name, body := range map[string]string{welcome: "# Hello orso\n", "package.json": "{}\n", "AGENTS.md": "agents\n"} {
		os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755)
		os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644)
	}
	cmd := exec.Command("git", "init", "-q", "-b", "main")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	mux := http.NewServeMux()
	Register(mux, platform.ProjectMap{"site": {Dir: dir}})
	return mux, dir, tmp
}

func raw(app http.Handler, method, uri string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest(method, uri, nil))
	return w
}

func call(app http.Handler, method, uri string) (int, map[string]any) {
	w := raw(app, method, uri)
	var v map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	return w.Code, v
}

func code(v map[string]any) any {
	e, _ := v["error"].(map[string]any)
	return e["code"]
}

func names(v map[string]any) []string {
	var out []string
	for _, e := range v["entries"].([]any) {
		out = append(out, e.(map[string]any)["name"].(string))
	}
	return out
}

func TestTreeAndFileReads(t *testing.T) {
	app, dir, _ := project(t)
	os.WriteFile(filepath.Join(dir, "blob.bin"), []byte{0xff, 0xfe, 0, 1}, 0o644)
	os.WriteFile(filepath.Join(dir, "pic.svg"), []byte("<svg/>"), 0o644)

	s, v := call(app, "GET", "/api/tree?project=site")
	if s != 200 {
		t.Fatal(s, v)
	}
	n := names(v)
	if slices.Contains(n, ".git") || !slices.Contains(n, "package.json") {
		t.Fatal(n)
	}
	if slices.Index(n, "src") > slices.Index(n, "package.json") {
		t.Fatal("dirs sort before files", n)
	}

	_, v = call(app, "GET", "/api/tree?project=site&path=src/content/posts")
	var found map[string]any
	for _, e := range v["entries"].([]any) {
		if e.(map[string]any)["name"] == "hello-orso.md" {
			found = e.(map[string]any)
		}
	}
	if found["kind"] != "file" || found["path"] != welcome || found["size"].(float64) <= 0 {
		t.Fatal(found)
	}

	s, v = call(app, "GET", "/api/file?project=site&path="+welcome)
	want, _ := os.ReadFile(filepath.Join(dir, welcome))
	if s != 200 || v["binary"] != false || v["content"] != string(want) {
		t.Fatal(s, v)
	}
	_, v = call(app, "GET", "/api/file?project=site&path=blob.bin")
	if v["binary"] != true || v["content"] != nil {
		t.Fatal(v)
	}
	w := raw(app, "GET", "/api/file?project=site&path=pic.svg&raw=true")
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/svg+xml" ||
		w.Header().Get("Content-Security-Policy") != "sandbox; frame-ancestors 'self'" || w.Body.String() != "<svg/>" {
		t.Fatal(w.Code, w.Header(), w.Body.String())
	}

	for _, c := range []struct {
		u      string
		status int
		code   string
	}{
		{"/api/file?project=site&path=missing.txt", 404, "ENOENT"},
		{"/api/file?project=site&path=src", 400, "BADREQ"},
		{"/api/tree?project=site&path=package.json", 400, "BADREQ"},
		{"/api/file?project=site", 400, "BADREQ"},
		{"/api/tree?project=nope", 404, "ENOENT"},
	} {
		s, v := call(app, "GET", c.u)
		if s != c.status || code(v) != c.code {
			t.Errorf("%s: %d %v", c.u, s, v)
		}
	}
}

func TestFileAPIsAreSandboxed(t *testing.T) {
	app, dir, tmp := project(t)
	os.WriteFile(filepath.Join(tmp, "secret.txt"), []byte("top secret"), 0o644)
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "out.txt"), []byte("outside"), 0o644)
	os.Symlink(outside, filepath.Join(dir, "link-dir"))
	os.Symlink(filepath.Join(outside, "out.txt"), filepath.Join(dir, "link-file"))
	os.Symlink(filepath.Join(dir, "package.json"), filepath.Join(dir, "link-inside"))

	for _, a := range []string{
		"path=../secret.txt", "path=src/../../secret.txt", "path=%2E%2E%2Fsecret.txt", "path=..",
		"path=" + tmp + "/secret.txt", "path=%2Fetc%2Fpasswd", "path=link-dir/out.txt", "path=link-file",
		"path=link-dir", "path=.git/config", "path=.git", "path=src/%00x",
	} {
		for _, ep := range []string{"file", "tree"} {
			s, v := call(app, "GET", fmt.Sprintf("/api/%s?project=site&%s", ep, a))
			if (s != 403 && s != 400) || (code(v) != "SANDBOX" && code(v) != "BADREQ") {
				t.Errorf("%s %s -> %d %v", ep, a, s, v)
			}
		}
	}
	if s, v := call(app, "GET", "/api/file?project=site&path=link-file"); s != 403 || code(v) != "SANDBOX" {
		t.Fatal(s, v)
	}
	_, v := call(app, "GET", "/api/tree?project=site")
	n := names(v)
	if slices.Contains(n, "link-dir") || slices.Contains(n, "link-file") || !slices.Contains(n, "link-inside") {
		t.Fatal(n)
	}
	if s, v := call(app, "GET", "/api/file?project=site&path=link-inside"); s != 200 {
		t.Fatal(s, v)
	}
}

func TestFileAPIsAreReadOnly(t *testing.T) {
	app, _, _ := project(t)
	for _, m := range []string{"POST", "PUT", "DELETE"} {
		if w := raw(app, m, "/api/file?project=x&path=a"); w.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: %d", m, w.Code)
		}
	}
}

func TestNestedVCSDirsAreBlockedAndHiddenAtAnyDepth(t *testing.T) {
	app, dir, _ := project(t)
	for _, d := range []string{"vendor/lib/.git", "vendor/lib/.GIT", "vendor/.hg", "vendor/.svn"} {
		os.MkdirAll(filepath.Join(dir, d), 0o755)
		os.WriteFile(filepath.Join(dir, d, "config"), []byte("[core]"), 0o644)
	}
	os.WriteFile(filepath.Join(dir, "vendor/lib/ok.txt"), []byte("ok"), 0o644)
	os.Symlink(".git/config", filepath.Join(dir, "link-to-git-config"))
	os.Symlink("vendor/lib/.git", filepath.Join(dir, "link-to-nested-git"))

	for _, u := range []string{
		"/api/file?project=site&path=vendor/lib/.git/config",
		"/api/file?project=site&path=vendor/lib/.GIT/config",
		"/api/file?project=site&path=vendor/.hg/config",
		"/api/file?project=site&path=vendor/.svn/config",
		"/api/file?project=site&path=link-to-git-config",
		"/api/file?project=site&path=link-to-nested-git/config",
		"/api/tree?project=site&path=vendor/lib/.git",
		"/api/tree?project=site&path=link-to-nested-git",
	} {
		if s, v := call(app, "GET", u); s != 403 || code(v) != "SANDBOX" {
			t.Errorf("%s: %d %v", u, s, v)
		}
	}
	// On a case-insensitive filesystem vendor/lib/.GIT is the same dir as .git.
	if _, v := call(app, "GET", "/api/tree?project=site&path=vendor/lib"); strings.Join(names(v), ",") != "ok.txt" {
		t.Error(names(v))
	}
	if _, v := call(app, "GET", "/api/tree?project=site&path=vendor"); strings.Join(names(v), ",") != "lib" {
		t.Error(names(v))
	}
	_, v := call(app, "GET", "/api/tree?project=site")
	n := names(v)
	if slices.Contains(n, "link-to-git-config") || slices.Contains(n, "link-to-nested-git") || slices.Contains(n, ".git") {
		t.Error(n)
	}
}

func TestOversizedFilesAreRejectedWith413(t *testing.T) {
	app, dir, _ := project(t)
	max := int(platform.MaxFileBytes)
	os.WriteFile(filepath.Join(dir, "ok.bin"), []byte(strings.Repeat("a", max)), 0o644)
	os.WriteFile(filepath.Join(dir, "big.bin"), []byte(strings.Repeat("a", max+1)), 0o644)
	if w := raw(app, "GET", "/api/file?project=site&path=ok.bin&raw=true"); w.Code != 200 || w.Body.Len() != max {
		t.Fatal(w.Code, w.Body.Len())
	}
	for _, u := range []string{"/api/file?project=site&path=big.bin", "/api/file?project=site&path=big.bin&raw=true"} {
		if s, v := call(app, "GET", u); s != 413 || code(v) != "BADREQ" {
			t.Errorf("%s: %d %v", u, s, v)
		}
	}
}
