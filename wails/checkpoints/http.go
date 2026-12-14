package checkpoints

import (
	"net/http"
	"strings"

	"github.com/Blaise1030/orso/wails/platform"
)

// SiteScope is the folder History is scoped to: settings' site prefix ("site/"), or "" for the
// whole repo (src/settings site_prefix). The settings port provides the real one.
type SiteScope func(dir string) string

// Register adds the /api/checkpoints routes (src/checkpoints/http.rs) to mux.
func Register(mux *http.ServeMux, projects platform.Projects, scope SiteScope) {
	h := handlers{projects, scope}
	mux.HandleFunc("GET /api/checkpoints", h.list)
	mux.HandleFunc("GET /api/checkpoints/{sha}/diff", h.diff)
	mux.HandleFunc("POST /api/checkpoints/{sha}/restore", h.restore)
}

type handlers struct {
	projects platform.Projects
	scope    SiteScope
}

func (h handlers) project(r *http.Request) (platform.Project, error) {
	id, err := platform.Query(r, "project")
	if err != nil {
		return platform.Project{}, err
	}
	return h.projects.Get(id)
}

// GET /api/checkpoints?project= → {checkpoints, root, head} newest first.
func (h handlers) list(w http.ResponseWriter, r *http.Request) {
	p, err := h.project(r)
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	scope := h.scope(p.Dir)
	list, err := Log(p.Dir, scope)
	root := strings.TrimRight(scope, "/")
	if root == "" {
		root = "."
	}
	platform.Reply(w, http.StatusOK, map[string]any{"checkpoints": list, "root": root, "head": Head(p.Dir)}, err)
}

// GET /api/checkpoints/{sha}/diff?project= → the commit's unified diff as text/plain.
func (h handlers) diff(w http.ResponseWriter, r *http.Request) {
	p, err := h.project(r)
	var text string
	if err == nil {
		text, err = Diff(p.Dir, r.PathValue("sha"), h.scope(p.Dir))
	}
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(text))
}

// POST /api/checkpoints/{sha}/restore {project} → {restored: <full sha>}. Destructive by design.
// shortcut: restore on main is not gated, as in Rust (Slice 3 out of scope).
func (h handlers) restore(w http.ResponseWriter, r *http.Request) {
	var req struct{ Project *string }
	err := platform.DecodeBody(r, &req, `{"project": string}`)
	if err == nil && req.Project == nil {
		err = platform.BadReq(`expected JSON body {"project": string}`)
	}
	var restored string
	if err == nil {
		var p platform.Project
		if p, err = h.projects.Get(*req.Project); err == nil {
			restored, err = Restore(p.Dir, r.PathValue("sha"))
		}
	}
	platform.Reply(w, http.StatusOK, map[string]any{"restored": restored}, err)
}
