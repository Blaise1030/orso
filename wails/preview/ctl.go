package preview

// The preview half of src/http/ctl.rs: `POST /api/ctl/*` for the agent in a project's chat
// (`orso ctl`). Authenticated by the live chat's hook token in the JSON body, not the daemon
// token (platform.RequireAuth lets these paths through). change-status and refresh-content
// read the changes/content modules and are wired by the daemon.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/Blaise1030/orso/wails/platform"
)

// HookTokens is the chat manager's token_matches (chat.Manager satisfies it).
type HookTokens interface {
	TokenMatches(project, token string) bool
}

// RegisterCtl adds /api/ctl/{preview-status,restart-preview,refresh-preview,screenshot,click,hover,type}.
func RegisterCtl(mux *http.ServeMux, s *Service, hooks HookTokens, events Events) {
	c := ctl{s, hooks, events}
	mux.HandleFunc("POST /api/ctl/preview-status", c.previewStatus)
	mux.HandleFunc("POST /api/ctl/restart-preview", c.restartPreview)
	mux.HandleFunc("POST /api/ctl/refresh-preview", c.refreshPreview)
	mux.HandleFunc("POST /api/ctl/screenshot", c.screenshot)
	mux.HandleFunc("POST /api/ctl/navigate", c.navigate)
	for _, kind := range ActKinds {
		mux.HandleFunc("POST /api/ctl/"+kind, c.act(kind))
	}
}

type ctl struct {
	s      *Service
	hooks  HookTokens
	events Events
}

// authorize parses {project, token} and checks the hook token; answers the project id. The
// body's other fields go into each of more.
func (c ctl) authorize(r *http.Request, more ...any) (string, error) {
	var req struct {
		Project *string `json:"project"`
		Token   *string `json:"token"`
	}
	// Any local process can reach these routes (no daemon token): read at most ctlBodyMax.
	b, err := io.ReadAll(io.LimitReader(r.Body, ctlBodyMax+1))
	if err == nil && len(b) > ctlBodyMax {
		err = errTooLarge
	}
	if err == nil {
		err = json.Unmarshal(b, &req)
	}
	for _, m := range more {
		if err == nil {
			err = json.Unmarshal(b, m)
		}
	}
	if err == nil && (req.Project == nil || req.Token == nil) {
		err = errMissing
	}
	if err != nil {
		return "", platform.BadReq("expected JSON body {project, token}: " + err.Error())
	}
	if !c.hooks.TokenMatches(*req.Project, *req.Token) {
		return "", platform.Unauth("invalid hook token").WithStatus(http.StatusForbidden)
	}
	return *req.Project, nil
}

var errMissing = errors.New("missing field")

// ctlBodyMax fits the largest ctl body (a 500-byte selector and 2,000 characters of text).
const ctlBodyMax = 16 << 10

var errTooLarge = errors.New("body too large")

// PreviewStatus is {devserver, port, previewPath: "/", message?} (ctl preview_status_value);
// message is the output tail while crashed.
func (s *Service) PreviewStatus(project string) (map[string]any, error) {
	p, ok := s.Projects.Get(project)
	if !ok {
		return nil, platform.Enoent("no such project: " + project)
	}
	v := map[string]any{"devserver": p.Devserver, "port": p.Port, "previewPath": "/"}
	if p.Devserver == Crashed && s.DevServers != nil {
		if m, ok := s.DevServers.CrashMessage(p.ID); ok {
			v["message"] = m
		}
	}
	return v, nil
}

// shotReady: a screenshot needs the dev server up; otherwise the agent hears its state (and why
// it crashed) at once, and no window is asked.
func (s *Service) shotReady(project string) error {
	v, err := s.PreviewStatus(project)
	if err != nil || v["devserver"] == Ready {
		return err
	}
	message, _ := v["message"].(string)
	switch message = tidy(message); {
	case v["devserver"] == Crashed && message != "":
		return platform.DevserverErr("The dev server crashed: " + message)
	case v["devserver"] == Crashed:
		return platform.DevserverErr("The dev server crashed.")
	case v["devserver"] == NeedsSetup:
		return platform.DevserverErr("The project isn't set up yet, so it has no dev server: set it up in orso, then try again.")
	}
	return platform.DevserverErr(fmt.Sprintf("The dev server is %s, try again when it's ready.", v["devserver"]))
}

func (c ctl) previewStatus(w http.ResponseWriter, r *http.Request) {
	var v any
	id, err := c.authorize(r)
	if err == nil {
		v, err = c.s.PreviewStatus(id)
	}
	platform.Reply(w, 200, v, err)
}

func (c ctl) restartPreview(w http.ResponseWriter, r *http.Request) {
	var v any
	id, err := c.authorize(r)
	if err == nil {
		err = c.s.DevServers.Start(id)
	}
	if err == nil {
		v, err = c.s.PreviewStatus(id)
	}
	platform.Reply(w, 200, v, err)
}

func (c ctl) refreshPreview(w http.ResponseWriter, r *http.Request) {
	id, err := c.authorize(r)
	if err == nil {
		c.events.Emit("preview.reload", map[string]any{"projectId": id})
	}
	platform.Reply(w, 200, map[string]any{"ok": true}, err)
}

// screenshot asks the app for a picture of a preview page, {project, token, path?, device?}:
// answers {path, width, height}.
func (c ctl) screenshot(w http.ResponseWriter, r *http.Request) {
	var shot any
	var want struct{ Path, Device string }
	id, err := c.authorize(r, &want)
	if err == nil {
		want.Path, want.Device, err = ShotTarget(want.Path, want.Device)
	}
	if err == nil {
		err = c.s.shotReady(id)
	}
	if err == nil {
		shot, err = c.s.Screenshots.Request(r.Context(), id, want.Path, want.Device)
	}
	platform.Reply(w, 200, shot, err)
}

// navigate opens a page of the site in the app's preview, {project, token, path}: answers
// {ok, path} once the app is told (like refresh-preview, it doesn't wait for the page to load).
func (c ctl) navigate(w http.ResponseWriter, r *http.Request) {
	var want struct{ Path string }
	id, err := c.authorize(r, &want)
	if err == nil && want.Path == "" {
		err = platform.BadReq("--path is required, like /blog")
	}
	if err == nil {
		want.Path, _, err = ShotTarget(want.Path, "")
	}
	if err == nil {
		err = c.s.shotReady(id)
	}
	if err == nil {
		c.events.Emit("preview.navigate", map[string]any{"projectId": id, "path": want.Path})
	}
	platform.Reply(w, 200, map[string]any{"ok": true, "path": want.Path}, err)
}

// act has the app use the preview, {project, token, selector, text?}: answers {action, element}.
func (c ctl) act(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var res any
		var want struct{ Selector, Text string }
		id, err := c.authorize(r, &want)
		if err == nil {
			err = ActTarget(kind, want.Selector, want.Text)
		}
		if err == nil {
			err = c.s.shotReady(id)
		}
		if err == nil {
			res, err = c.s.Actions.Request(r.Context(), id, kind, want.Selector, want.Text)
		}
		platform.Reply(w, 200, res, err)
	}
}

// AuthorizeHook parses a ctl body {project, token} and checks the live chat's hook token; the
// daemon's own ctl routes (change-status, refresh-content) use it.
func AuthorizeHook(r *http.Request, hooks HookTokens) (string, error) {
	return ctl{hooks: hooks}.authorize(r)
}
