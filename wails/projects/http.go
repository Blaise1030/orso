package projects

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/Blaise1030/orso/wails/platform"
)

// GitHub is what the routes need from the github port (src/github).
type GitHub interface {
	Identity() Identity                       // commit identity of whoever is signed in, else OrsoIdentity
	ValidateRepo(repo string) (string, error) // github::validate_repo: "owner/name" or BADREQ
	GitEnv() ([]string, error)                // K=V that authenticate git to GitHub
	CloneURL(repo string) string              // "<git_url>/<repo>.git"
	CanPush(repo string) (bool, error)        // the signed-in user may push to repo
}

// Runtime is what the routes need from the preview, watcher and chat ports.
type Runtime interface {
	// Start watches the project and starts its dev server (AppState.watch_project +
	// devservers.start). It records the status through Registry.SetDevserver, e.g.
	// NeedsSetup when there is no settings file.
	Start(id string) error
	// Stop stops the dev server, chat turn and watcher before a delete.
	Stop(id string)
	// SetAutoApprove is chats.set_auto_approve.
	SetAutoApprove(id string, on bool)
}

// Register adds the /api/projects routes (src/projects/http.rs) and POST /api/github/clone.
func Register(mux *http.ServeMux, reg *Registry, gh GitHub, rt Runtime) {
	h := handlers{reg, gh, rt}
	mux.HandleFunc("GET /api/projects", h.list)
	mux.HandleFunc("POST /api/projects", h.create)
	mux.HandleFunc("GET /api/templates", h.templates)
	mux.HandleFunc("POST /api/github/clone", h.clone)
	mux.HandleFunc("POST /api/projects/open", h.openLocal)
	mux.HandleFunc("PATCH /api/projects/{id}", h.update)
	mux.HandleFunc("DELETE /api/projects/{id}", h.remove)
	mux.HandleFunc("POST /api/projects/{id}/protection-hint/dismiss", h.dismissProtectionHint)
	mux.HandleFunc("POST /api/projects/{id}/init", h.init)
	mux.HandleFunc("POST /api/projects/{id}/github", h.connect)
}

// RegisterFolderPicker adds POST /api/projects/pick-folder → {path}: the desktop app's native
// folder picker, so the web app can open a local folder. path is null when the user cancels.
// Only the desktop shell registers it; elsewhere the route is 404 and the app asks for a path.
func RegisterFolderPicker(mux *http.ServeMux, pick func() (string, error)) {
	mux.HandleFunc("POST /api/projects/pick-folder", func(w http.ResponseWriter, r *http.Request) {
		path, err := pick()
		var out *string
		if path != "" {
			out = &path
		}
		platform.Reply(w, http.StatusOK, map[string]any{"path": out}, err)
	})
}

type handlers struct {
	reg *Registry
	gh  GitHub
	rt  Runtime
}

// decode is serde_json::from_slice: the whole body is one JSON value; strict also refuses
// unknown fields (deny_unknown_fields).
func decode(r *http.Request, v any, shape string, strict bool) error {
	body, err := io.ReadAll(r.Body)
	if err == nil {
		dec := json.NewDecoder(bytes.NewReader(body))
		if strict {
			dec.DisallowUnknownFields()
		}
		if err = dec.Decode(v); err == nil && dec.More() {
			err = fmt.Errorf("trailing characters")
		}
	}
	if err != nil {
		return platform.BadReq(fmt.Sprintf("expected JSON body %s: %v", shape, err))
	}
	return nil
}

func (h handlers) list(w http.ResponseWriter, r *http.Request) {
	platform.Reply(w, http.StatusOK, map[string]any{"projects": h.reg.List()}, nil)
}

// GET /api/templates → {templates}, in the gallery's order.
func (h handlers) templates(w http.ResponseWriter, r *http.Request) {
	platform.Reply(w, http.StatusOK, map[string]any{"templates": Templates}, nil)
}

// POST /api/projects {name, template?} → 201 the new project; an unlisted template is 400.
func (h handlers) create(w http.ResponseWriter, r *http.Request) {
	const shape = `{"name": string, "template"?: string}`
	var req struct {
		Name     *string
		Template string
	}
	err := decode(r, &req, shape, false)
	if err == nil && req.Name == nil {
		err = platform.BadReq("expected JSON body " + shape + ": missing field `name`")
	}
	var info Info
	if err == nil {
		info, err = h.createAndStart(*req.Name, Source{Template: req.Template}, h.gh.Identity())
	}
	platform.Reply(w, http.StatusCreated, info, err)
}

// POST /api/github/clone {repo: "owner/name", name?} → 201 the new project.
func (h handlers) clone(w http.ResponseWriter, r *http.Request) {
	const shape = `{"repo": "owner/name", "name"?: string}`
	var req struct {
		Repo *string `json:"repo"`
		Name *string `json:"name"`
	}
	err := decode(r, &req, shape, true)
	if err == nil && req.Repo == nil {
		err = platform.BadReq("expected JSON body " + shape + ": missing field `repo`")
	}
	var info Info
	if err == nil {
		info, err = func() (Info, error) {
			repo, err := h.gh.ValidateRepo(*req.Repo)
			if err != nil {
				return Info{}, err
			}
			env, err := h.gh.GitEnv()
			if err != nil {
				return Info{}, err
			}
			name := repo[strings.LastIndex(repo, "/")+1:]
			if req.Name != nil {
				name = *req.Name
			}
			return h.createAndStart(name, Source{Repo: repo, URL: h.gh.CloneURL(repo), Env: env}, h.gh.Identity())
		}()
	}
	platform.Reply(w, http.StatusCreated, info, err)
}

// POST /api/projects/open {path} → 201 the new, started project for that local folder, or 200
// the existing one when it's already open. The folder stays where it is.
func (h handlers) openLocal(w http.ResponseWriter, r *http.Request) {
	const shape = `{"path": string}`
	var req struct {
		Path *string `json:"path"`
	}
	err := decode(r, &req, shape, true)
	if err == nil && req.Path == nil {
		err = platform.BadReq("expected JSON body " + shape + ": missing field `path`")
	}
	var info Info
	created := false
	if err == nil {
		info, created, err = h.reg.OpenLocal(*req.Path)
	}
	if created {
		if startErr := h.rt.Start(info.ID); startErr != nil {
			log.Printf("orso: cannot start dev server for %s: %v", info.ID, startErr)
		}
	}
	// Re-read for the dev server state and the repo from origin, also when it was already open.
	if latest, ok := h.reg.Info(info.ID); err == nil && ok {
		info = latest
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	platform.Reply(w, status, info, err)
}

// createAndStart creates the project and starts it. Go handlers are not cancelled when the
// client goes away (nothing here watches r.Context()), so a create always runs to completion.
func (h handlers) createAndStart(name string, source Source, used Identity) (Info, error) {
	info, err := h.reg.CreateFrom(name, source, used)
	if err != nil {
		return Info{}, err
	}
	// The user signed in or out while scaffolding: ApplyIdentity missed this project.
	if current := h.gh.Identity(); current != used {
		if p, ok := h.reg.Get(info.ID); ok {
			if err := SetIdentity(p.Dir, current); err != nil {
				log.Printf("orso: cannot update identity for %s: %v", info.ID, err)
			}
		}
	}
	// Start marks the project crashed if it cannot supervise; the restart route retries.
	if err := h.rt.Start(info.ID); err != nil {
		log.Printf("orso: cannot start dev server for %s: %v", info.ID, err)
	}
	if latest, ok := h.reg.Info(info.ID); ok {
		return latest, nil
	}
	return info, nil
}

// PATCH /api/projects/{id} {autoApprove?, name?} → the updated project.
func (h handlers) update(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AutoApprove *bool   `json:"autoApprove"`
		Name        *string `json:"name"`
	}
	err := decode(r, &req, `{"autoApprove"?: bool, "name"?: string}`, true)
	if err == nil && req.AutoApprove == nil && req.Name == nil {
		err = platform.BadReq("nothing to update: pass autoApprove and/or name")
	}
	var info Info
	if err == nil {
		info, err = h.reg.Update(r.PathValue("id"), req.Name, req.AutoApprove)
	}
	if err == nil {
		h.rt.SetAutoApprove(info.ID, info.AutoApprove)
	}
	platform.Reply(w, http.StatusOK, info, err)
}

// POST /api/projects/{id}/protection-hint/dismiss → {dismissed: true}, across restarts.
func (h handlers) dismissProtectionHint(w http.ResponseWriter, r *http.Request) {
	err := h.reg.DismissProtectionHint(r.PathValue("id"))
	platform.Reply(w, http.StatusOK, map[string]any{"dismissed": true}, err)
}

// POST /api/projects/{id}/init: write the starter settings and skills when missing, then
// start the preview. The UI asks first.
func (h handlers) init(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, ok := h.reg.Get(id)
	if !ok {
		platform.Reply(w, 0, nil, noSuch(id))
		return
	}
	if _, err := Init(p.Dir, false, h.reg.opts.Assets, h.reg.opts.Settings); err != nil {
		platform.Reply(w, 0, nil, platform.BadReq(err.Error()))
		return
	}
	if err := h.rt.Start(id); err != nil {
		log.Printf("orso: cannot start dev server for %s after init: %v", id, err)
	}
	info, ok := h.reg.Info(id)
	if !ok {
		platform.Reply(w, 0, nil, noSuch(id))
		return
	}
	platform.Reply(w, http.StatusOK, info, nil)
}

// DELETE /api/projects/{id}?confirm=true → {deleted: id}. The flag is mandatory.
func (h handlers) remove(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !hasConfirm(r.URL.RawQuery) {
		platform.Reply(w, 0, nil, platform.BadReq("deleting a project removes its files; pass ?confirm=true to proceed"))
		return
	}
	// Nothing may write into, or serve from, a directory being removed.
	h.rt.Stop(id)
	if err := h.reg.Delete(id); err != nil {
		// The project lives on: bring its preview back.
		if _, ok := h.reg.Get(id); ok {
			_ = h.rt.Start(id)
		}
		platform.Reply(w, 0, nil, err)
		return
	}
	platform.Reply(w, http.StatusOK, map[string]any{"deleted": id}, nil)
}

func hasConfirm(query string) bool {
	for _, pair := range strings.Split(query, "&") {
		if pair == "confirm=true" {
			return true
		}
	}
	return false
}

// POST /api/projects/{id}/github {repo: "owner/name"} → {project, uploaded}.
// 403 no_push_access when the writer can't push to it; Registry.Connect says the rest.
func (h handlers) connect(w http.ResponseWriter, r *http.Request) {
	const shape = `{"repo": "owner/name"}`
	var req struct {
		Repo *string `json:"repo"`
	}
	err := decode(r, &req, shape, true)
	if err == nil && req.Repo == nil {
		err = platform.BadReq("expected JSON body " + shape + ": missing field `repo`")
	}
	id := r.PathValue("id")
	if _, ok := h.reg.Get(id); err == nil && !ok {
		err = noSuch(id)
	}
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	info, uploaded, err := func() (Info, bool, error) {
		repo, err := h.gh.ValidateRepo(*req.Repo)
		if err != nil {
			return Info{}, false, err
		}
		if can, err := h.gh.CanPush(repo); err != nil {
			return Info{}, false, err
		} else if !can {
			return Info{}, false, platform.Sandbox("You can't upload to " + repo + ".").WithReason("no_push_access")
		}
		env, err := h.gh.GitEnv()
		if err != nil {
			return Info{}, false, err
		}
		return h.reg.Connect(id, repo, h.gh.CloneURL(repo), env)
	}()
	platform.Reply(w, http.StatusOK, map[string]any{"project": info, "uploaded": uploaded}, err)
}
