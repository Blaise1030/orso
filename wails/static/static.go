// Package static is src/static.rs: the embedded assets (the built SPA, the starter DESIGN.md
// for the Design tab, the preview bridge sources, the bundled agent skills and the settings
// schema), the public-shell auth allowlist, and the SPA router fallback.
//
// go:embed cannot reach outside wails/, so gen.go copies the repo files into embedded/
// (`go generate ./static`); embedded/ is git-ignored and holds only its .gitignore until then.
package static

//go:generate go run gen.go

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/Blaise1030/orso/wails/platform"
)

//go:embed all:embedded
var embedded embed.FS

func sub(dir string) fs.FS {
	f, _ := fs.Sub(embedded, "embedded/"+dir)
	return f
}

var (
	// WebApp is the built web app (web/dist). Missing when web/dist was not built; the daemon
	// then answers with a build hint.
	WebApp = sub("web")
	// Bridge is the preview bridge (packages/bridge: bridge.js and capture.js).
	Bridge = sub("bridge")
	// Skills are the frontend-design skills vendored from Cloudflare VibeSDK, plus send-orso-feedback.
	Skills = sub("skills")
	// StarterDesign is the starter DESIGN.md the Design tab offers a project without one.
	StarterDesign, _ = embedded.ReadFile("embedded/DESIGN.md")
	// Schema is schemas/orso.schema.json (src/settings SCHEMA_JSON); nil before go generate.
	Schema, _ = embedded.ReadFile("embedded/orso.schema.json")
)

// BundledSkillNames are the skill folders refreshed from Skills.
var BundledSkillNames = []string{"frontend-design", "frontend-design-landing-page", "frontend-design-saas", "send-orso-feedback"}

// Paths lists every file in f (forward slashes, sorted): template_paths / orso_astro_paths.
func Paths(f fs.FS) []string {
	var out []string
	fs.WalkDir(f, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, p)
		}
		return nil
	})
	slices.Sort(out)
	return out
}

// IsDaemonPath reports paths owned by the daemon (API, event socket, old preview links); never
// served from the SPA.
func IsDaemonPath(p string) bool {
	for _, prefix := range []string{"/api", "/ws", "/preview"} {
		if rest, ok := strings.CutPrefix(p, prefix); ok && (rest == "" || strings.HasPrefix(rest, "/")) {
			return true
		}
	}
	return false
}

// spaRoutePrefixes are client-side routes the SPA owns (deep links fall back to index.html).
var spaRoutePrefixes = []string{"/p/", "/settings", "/assets/", "/icons/"}

// IsPublicShellRequest reports whether an unauthenticated request may be answered: the explicit
// allowlist of the public app shell. It fails closed: a path is public only if it is `/`, an SPA
// route prefix, or a file actually embedded from web/dist, so a route added later requires a
// token unless deliberately listed here. Pass it to platform.RequireAuth.
func IsPublicShellRequest(method, p string) bool {
	return isPublicShell(WebApp, method, p)
}

func isPublicShell(web fs.FS, method, p string) bool {
	if !getOrHead(method) || IsDaemonPath(p) {
		return false
	}
	if p == "/" {
		return true
	}
	for _, prefix := range spaRoutePrefixes {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	_, ok := file(web, strings.TrimLeft(p, "/"))
	return ok
}

func getOrHead(method string) bool { return method == http.MethodGet || method == http.MethodHead }

// file is an embedded regular file (not a directory), like RustEmbed::get.
func file(web fs.FS, name string) (fs.FileInfo, bool) {
	fi, err := fs.Stat(web, name)
	return fi, err == nil && fi.Mode().IsRegular()
}

// Handler is the router fallback serving the embedded SPA (src/static.rs serve).
func Handler() http.Handler { return SPA(WebApp) }

// SPA serves web as the router fallback. It is not an auth rule: wrap it in
// platform.RequireAuth. Unknown daemon paths and non-GET methods get the JSON 404; unknown
// extension-less paths get index.html (client-side routing); unknown files are a real 404.
func SPA(web fs.FS) http.Handler {
	s := &spa{web: web}
	return http.HandlerFunc(s.serve)
}

type spa struct {
	web   fs.FS
	etags sync.Map // name -> quoted sha256 hex
}

func notFound(w http.ResponseWriter) { platform.Reply(w, 0, nil, platform.Enoent("route not found")) }

func (s *spa) serve(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	if !getOrHead(r.Method) || IsDaemonPath(p) {
		notFound(w)
		return
	}
	rel := strings.TrimLeft(p, "/")
	// Project routes may end in a file name (/p/site/code/src/index.astro) yet are still pages.
	lastSeg := rel[strings.LastIndex(rel, "/")+1:]
	looksLikeFile := !strings.HasPrefix(p, "/p/") && strings.Contains(lastSeg, ".")
	target := rel
	if target == "" {
		target = "index.html"
	}
	if s.asset(w, r, target) {
		return
	}
	if looksLikeFile {
		notFound(w)
		return
	}
	if !s.asset(w, r, "index.html") {
		platform.Reply(w, 0, nil, platform.Enoent("web app not built: run `just build` (or `pnpm -C web build`)"))
	}
}

func (s *spa) asset(w http.ResponseWriter, r *http.Request, name string) bool {
	if _, ok := file(s.web, name); !ok {
		return false
	}
	data, err := fs.ReadFile(s.web, name)
	if err != nil {
		return false
	}
	etag, ok := s.etags.Load(name)
	if !ok {
		sum := sha256.Sum256(data)
		etag, _ = s.etags.LoadOrStore(name, `"`+hex.EncodeToString(sum[:])+`"`)
	}
	notModified := false
	for _, t := range strings.Split(r.Header.Get("If-None-Match"), ",") {
		if strings.TrimSpace(t) == etag {
			notModified = true
		}
	}
	h := w.Header()
	if !notModified {
		h.Set("Content-Type", mimeType(name))
	}
	h.Set("ETag", etag.(string))
	h.Set("Cache-Control", cacheControl(name))
	switch {
	case notModified:
		w.WriteHeader(http.StatusNotModified)
	case r.Method == http.MethodHead:
		w.WriteHeader(http.StatusOK)
	default:
		w.Write(data)
	}
	return true
}

// cacheControl: Vite fingerprints everything under assets/; all else (index.html, sw.js, the
// manifest…) must revalidate so app and service-worker updates are picked up.
func cacheControl(name string) string {
	if strings.HasPrefix(name, "assets/") {
		return "public, max-age=31536000, immutable"
	}
	return "no-cache"
}

// mimeTypes are mime_guess's answers for what web/dist ships, so the result does not depend on
// the machine's mime tables.
var mimeTypes = map[string]string{
	".html": "text/html", ".js": "text/javascript", ".mjs": "text/javascript", ".css": "text/css",
	".json": "application/json", ".webmanifest": "application/manifest+json", ".map": "application/json",
	".svg": "image/svg+xml", ".png": "image/png", ".ico": "image/x-icon", ".jpg": "image/jpeg",
	".jpeg": "image/jpeg", ".webp": "image/webp", ".gif": "image/gif", ".woff": "font/woff",
	".woff2": "font/woff2", ".ttf": "font/ttf", ".txt": "text/plain", ".wasm": "application/wasm",
	".xml": "text/xml",
}

func mimeType(name string) string {
	ext := strings.ToLower(path.Ext(name))
	if t, ok := mimeTypes[ext]; ok {
		return t
	}
	if t := mime.TypeByExtension(ext); t != "" {
		return t
	}
	return "application/octet-stream"
}
