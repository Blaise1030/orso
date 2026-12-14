package plugins

import (
	"net/http"

	"github.com/Blaise1030/orso/wails/platform"
)

// Register adds the /api/plugins/catalog and /api/projects/{id}/plugins routes (src/plugins/http.rs).
func Register(mux *http.ServeMux, in *Installer) {
	mux.HandleFunc("GET /api/plugins/catalog", func(w http.ResponseWriter, r *http.Request) {
		platform.Reply(w, http.StatusOK, in.Catalog.View(), nil)
	})
	mux.HandleFunc("GET /api/projects/{id}/plugins", func(w http.ResponseWriter, r *http.Request) {
		v, err := in.Installed(r.PathValue("id"))
		platform.Reply(w, http.StatusOK, v, err)
	})
	mux.HandleFunc("POST /api/projects/{id}/plugins/{plugin}", func(w http.ResponseWriter, r *http.Request) {
		rec, err := in.Install(r.PathValue("id"), r.PathValue("plugin"))
		platform.Reply(w, http.StatusOK, rec, err)
	})
	// DELETE …?removeSkill=true|false → 204.
	mux.HandleFunc("DELETE /api/projects/{id}/plugins/{plugin}", func(w http.ResponseWriter, r *http.Request) {
		err := CheckID(r.PathValue("plugin"))
		remove := false
		if err == nil && r.URL.Query().Has("removeSkill") {
			switch r.URL.Query().Get("removeSkill") {
			case "true":
				remove = true
			case "false":
			default:
				err = platform.BadReq("invalid query: removeSkill must be true or false")
			}
		}
		if err == nil {
			err = in.Uninstall(r.PathValue("id"), r.PathValue("plugin"), remove)
		}
		if err != nil {
			platform.Reply(w, 0, nil, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
