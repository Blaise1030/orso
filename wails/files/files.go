// Package files is the port of src/files: the read-only project file browser routes.
package files

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/Blaise1030/orso/wails/platform"
)

// Register adds GET /api/tree and GET /api/file (src/files/http.rs) to mux.
func Register(mux *http.ServeMux, projects platform.Projects) {
	h := handlers{projects}
	mux.HandleFunc("GET /api/tree", h.tree)
	mux.HandleFunc("GET /api/file", h.file)
}

type handlers struct{ projects platform.Projects }

// GET /api/tree?project=&path= → {path, entries}; path defaults to the project root.
func (h handlers) tree(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p, err := h.project(r)
	var entries []platform.TreeEntry
	if err == nil {
		entries, err = platform.Tree(p.Dir, q.Get("path"))
	}
	if entries == nil {
		entries = []platform.TreeEntry{}
	}
	platform.Reply(w, http.StatusOK, map[string]any{"path": strings.Trim(q.Get("path"), "/"), "entries": entries}, err)
}

// GET /api/file?project=&path=[&raw=true] → {path, size, content, binary}, or the raw bytes.
func (h handlers) file(w http.ResponseWriter, r *http.Request) {
	p, err := h.project(r)
	var path string
	if err == nil {
		path, err = platform.Query(r, "path")
	}
	raw := false
	if err == nil && r.URL.Query().Has("raw") {
		// serde's bool: only "true"/"false".
		if v := r.URL.Query().Get("raw"); v == "true" || v == "false" {
			raw, _ = strconv.ParseBool(v)
		} else {
			err = platform.BadReq("invalid query: raw must be true or false")
		}
	}
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	if raw {
		b, ct, err := platform.ReadRaw(p.Dir, path)
		if err != nil {
			platform.Reply(w, 0, nil, err)
			return
		}
		// sandbox CSP + nosniff: a served .html/.svg can't script the daemon's origin; frame-ancestors
		// keeps server.denyFraming's rule, which this header replaces.
		w.Header().Set("Content-Type", ct)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "sandbox; frame-ancestors 'self'")
		_, _ = w.Write(b)
		return
	}
	fc, err := platform.ReadFile(p.Dir, path)
	platform.Reply(w, http.StatusOK, fc, err)
}

func (h handlers) project(r *http.Request) (platform.Project, error) {
	id, err := platform.Query(r, "project")
	if err != nil {
		return platform.Project{}, err
	}
	return h.projects.Get(id)
}
