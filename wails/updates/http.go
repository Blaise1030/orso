package updates

import (
	"net/http"

	"github.com/Blaise1030/orso/wails/platform"
)

// Register adds GET /api/updates, POST /api/updates/dismiss and POST /api/updates/restart to mux.
func Register(mux *http.ServeMux, s *Service) {
	mux.HandleFunc("GET /api/updates", func(w http.ResponseWriter, _ *http.Request) {
		// AgentRunning is only here: no update.changed is sent when an agent starts or stops, so it would go stale.
		platform.Reply(w, http.StatusOK, struct {
			Status
			AgentRunning bool `json:"agentRunning,omitempty"`
		}{s.Status(), s.busy()}, nil)
	})
	mux.HandleFunc("POST /api/updates/dismiss", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Version string }
		err := platform.DecodeBody(r, &body, `{"version"}`)
		if err == nil {
			err = s.dismiss(body.Version)
		}
		if err != nil {
			platform.Reply(w, 0, nil, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/updates/restart", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Force bool }
		valid := platform.DecodeBody(r, &body, `{"force"}`) == nil // anything else is a restart without force
		if err := s.prepareRestart(valid && body.Force); err != nil {
			platform.Reply(w, 0, nil, err)
			return
		}
		platform.Reply(w, http.StatusAccepted, map[string]any{}, nil)
		_ = http.NewResponseController(w).Flush() // the page gets its answer before Orso closes
		s.deps.Quit()
	})
}
