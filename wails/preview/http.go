package preview

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/Blaise1030/orso/wails/platform"
)

// Service is the module's state as the daemon wires it (AppState's preview parts).
type Service struct {
	Config      Config
	Projects    Registry
	Origins     *Origins
	DevServers  *DevServers
	Screenshots *Screenshots
	Actions     *Actions
}

// Register adds the routes of src/preview/http.rs and the legacy /preview/{id}/… redirect.
// Daemon auth (token, Host allowlist) is the daemon's middleware, not added here.
func Register(mux *http.ServeMux, s *Service) {
	mux.HandleFunc("POST /api/projects/{id}/devserver/restart", s.restart)
	mux.HandleFunc("GET /api/projects/{id}/preview", s.preview)
	mux.HandleFunc("POST /api/projects/{id}/screenshots/{request}", s.answerScreenshot)
	mux.HandleFunc("POST /api/projects/{id}/actions/{request}", s.answerAction)
	mux.HandleFunc("POST /api/projects/{id}/actions/{request}/claim", s.claimAction)
	mux.HandleFunc("GET /api/projects/{id}/pins", s.listPins)
	mux.HandleFunc("POST /api/projects/{id}/pins", s.createPin)
	mux.HandleFunc("PATCH /api/projects/{id}/pins/{pin}", s.patchPin)
	mux.HandleFunc("DELETE /api/projects/{id}/pins/{pin}", s.deletePin)
	mux.HandleFunc("/preview/{id}", s.Origins.redirectLegacy)
	mux.HandleFunc("/preview/{id}/{rest...}", s.Origins.redirectLegacy)
}

func (s *Service) project(r *http.Request) (string, error) {
	id := r.PathValue("id")
	if _, ok := s.Projects.Get(id); !ok {
		return "", platform.Enoent("no such project: " + id)
	}
	return id, nil
}

// POST /api/projects/{id}/devserver/restart → the project (starting), with a fresh crash budget.
func (s *Service) restart(w http.ResponseWriter, r *http.Request) {
	id, err := s.project(r)
	var info any
	if err == nil {
		err = s.DevServers.Start(id)
	}
	if err == nil {
		info, err = s.Projects.Info(id)
	}
	platform.Reply(w, http.StatusOK, info, err)
}

// GET /api/projects/{id}/preview → {port, token}, the project's own origin.
func (s *Service) preview(w http.ResponseWriter, r *http.Request) {
	a, err := s.Origins.Ensure(r.PathValue("id"))
	platform.Reply(w, http.StatusOK, a, err)
}

// POST /api/projects/{id}/screenshots/{request}: the PNG or {"error": message}.
func (s *Service) answerScreenshot(w http.ResponseWriter, r *http.Request) {
	id, err := s.project(r)
	if err == nil {
		var body []byte
		body, err = io.ReadAll(http.MaxBytesReader(w, r.Body, MaxPNGBytes))
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			err = platform.BadReq("the screenshot is over 4 MiB").WithStatus(http.StatusRequestEntityTooLarge)
		} else if err != nil {
			err = platform.BadReq(err.Error())
		}
		if err == nil {
			ct, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";")
			err = s.Screenshots.Answer(id, r.PathValue("request"), strings.TrimSpace(ct), body)
		}
	}
	platform.Reply(w, http.StatusOK, map[string]any{"ok": true}, err)
}

// POST /api/projects/{id}/actions/{request}: {"action", "element"} or {"error": message}.
func (s *Service) answerAction(w http.ResponseWriter, r *http.Request) {
	id, err := s.project(r)
	if err == nil {
		var body []byte
		if body, err = io.ReadAll(http.MaxBytesReader(w, r.Body, 16*1024)); err != nil {
			err = platform.BadReq(err.Error())
		} else {
			err = s.Actions.Answer(id, r.PathValue("request"), body)
		}
	}
	platform.Reply(w, http.StatusOK, map[string]any{"ok": true}, err)
}

// POST /api/projects/{id}/actions/{request}/claim: the window that gets 200 acts; any other gets 409.
func (s *Service) claimAction(w http.ResponseWriter, r *http.Request) {
	id, err := s.project(r)
	if err == nil {
		err = s.Actions.Claim(id, r.PathValue("request"))
	}
	platform.Reply(w, http.StatusOK, map[string]any{"ok": true}, err)
}

// GET /api/projects/{id}/pins → {pins: [Pin]}, in the order they were made.
func (s *Service) listPins(w http.ResponseWriter, r *http.Request) {
	id, err := s.project(r)
	var pins []Pin
	if err == nil {
		pins = ListPins(s.Config.StateDir, id)
	}
	platform.Reply(w, http.StatusOK, map[string]any{"pins": pins}, err)
}

// POST /api/projects/{id}/pins → the saved pin (201), numbered with the project's next number.
func (s *Service) createPin(w http.ResponseWriter, r *http.Request) {
	id, err := s.project(r)
	var pin Pin
	if err == nil {
		var n NewPin
		n, err = decodePin(r.Body)
		if err == nil {
			if pin, err = CreatePin(s.Config.StateDir, id, n); err != nil {
				err = platform.IOErr("saving the pin failed: " + err.Error())
			}
		}
	}
	platform.Reply(w, http.StatusCreated, pin, err)
}

func pinNumber(r *http.Request) (uint64, error) {
	n, err := strconv.ParseUint(r.PathValue("pin"), 10, 64)
	if err != nil {
		return 0, platform.BadReq("invalid pin number: " + r.PathValue("pin"))
	}
	return n, nil
}

// DELETE /api/projects/{id}/pins/{pin} → {deleted: n}. The number is not handed out again.
func (s *Service) deletePin(w http.ResponseWriter, r *http.Request) {
	id, err := s.project(r)
	var n uint64
	if err == nil {
		n, err = pinNumber(r)
	}
	if err == nil {
		var removed bool
		removed, err = DeletePin(s.Config.StateDir, id, n)
		if err != nil {
			err = platform.IOErr("deleting the pin failed: " + err.Error())
		} else if !removed {
			err = platform.Enoent(fmt.Sprintf("no such pin: %d", n))
		}
	}
	platform.Reply(w, http.StatusOK, map[string]any{"deleted": n}, err)
}

// PATCH /api/projects/{id}/pins/{pin} {"resolved": bool} → the updated pin.
func (s *Service) patchPin(w http.ResponseWriter, r *http.Request) {
	id, err := s.project(r)
	var n uint64
	if err == nil {
		n, err = pinNumber(r)
	}
	var pin *Pin
	if err == nil {
		var patch struct {
			Resolved *bool `json:"resolved"`
		}
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if e := dec.Decode(&patch); e != nil || patch.Resolved == nil {
			err = platform.BadReq(`expected {"resolved": true|false}`)
		} else if pin, err = SetPinResolved(s.Config.StateDir, id, n, *patch.Resolved); err != nil {
			err = platform.IOErr("updating the pin failed: " + err.Error())
		} else if pin == nil {
			err = platform.Enoent(fmt.Sprintf("no such pin: %d", n))
		}
	}
	platform.Reply(w, http.StatusOK, pin, err)
}

var devices = []string{"desktop", "tablet", "mobile"}

const (
	textMax  = 4096
	fileMax  = 1024
	pointMax = 10_000_000.0 // page px; far beyond any real page
)

func hasControl(s string) bool { return strings.IndexFunc(s, unicode.IsControl) >= 0 }

func isRelativeFile(f string) bool {
	return f != "" && len(f) <= fileMax && !strings.HasPrefix(f, "/") && !strings.Contains(f, `\`) &&
		!hasControl(f) && !slices.Contains(strings.Split(f, "/"), "..")
}

// isLoc: `12:5`, digits, a colon, digits.
func isLoc(loc string) bool {
	parts := strings.Split(loc, ":")
	if len(parts) != 2 {
		return false
	}
	for _, p := range parts {
		if p == "" || len(p) > 9 || strings.Trim(p, "0123456789") != "" {
			return false
		}
	}
	return true
}

func isToken(id string) bool {
	return id != "" && len(id) <= 64 && strings.IndexFunc(id, func(c rune) bool {
		return !(c < 128 && (unicode.IsLetter(c) || unicode.IsDigit(c)) || c == '_' || c == '-')
	}) < 0
}

// decodePin reads a pin the canvas made, rejects one it could not have made and trims the rest.
func decodePin(body io.Reader) (NewPin, error) {
	var raw struct {
		Path, Device, Selector, SessionID, Note *string
		File, Loc                               *string
		FX, FY, X, Y                            *float64
	}
	b, err := io.ReadAll(body)
	if err == nil {
		err = json.Unmarshal(bytes.TrimSpace(b), &raw)
	}
	if err != nil {
		return NewPin{}, platform.BadReq("expected a pin as JSON: " + err.Error())
	}
	for _, f := range []any{raw.Path, raw.Device, raw.Selector, raw.SessionID, raw.Note, raw.FX, raw.FY, raw.X, raw.Y} {
		if v, ok := f.(*string); ok && v == nil {
			return NewPin{}, platform.BadReq("expected a pin as JSON: missing field")
		}
		if v, ok := f.(*float64); ok && v == nil {
			return NewPin{}, platform.BadReq("expected a pin as JSON: missing field")
		}
	}
	p := NewPin{Path: *raw.Path, Device: *raw.Device, Selector: *raw.Selector, File: raw.File, Loc: raw.Loc,
		FX: *raw.FX, FY: *raw.FY, X: *raw.X, Y: *raw.Y, SessionID: *raw.SessionID, Note: strings.TrimSpace(*raw.Note)}
	switch {
	case p.Note == "":
		return p, platform.BadReq("a pin needs a note")
	case len(p.Note) > textMax || len(p.Selector) > textMax || len(p.Path) > textMax:
		return p, platform.BadReq("pin text is too long")
	case !strings.HasPrefix(p.Path, "/"):
		return p, platform.BadReq("path must start with /")
	case strings.TrimSpace(p.Selector) == "":
		return p, platform.BadReq("a pin needs a selector")
	case !slices.Contains(devices, p.Device):
		return p, platform.BadReq("unknown device: " + p.Device)
	case !isToken(p.SessionID):
		return p, platform.BadReq("invalid sessionId")
	case math.Abs(p.X) > pointMax || math.Abs(p.Y) > pointMax:
		return p, platform.BadReq("x and y are out of range")
	case hasControl(p.Path) || hasControl(p.Selector):
		return p, platform.BadReq("path and selector can't hold control characters")
	// Source locations come from the page: nothing a later "open this file" could be steered
	// out of the project by.
	case p.File != nil && !isRelativeFile(*p.File):
		return p, platform.BadReq("file must be a relative path inside the project")
	case p.Loc != nil && !isLoc(*p.Loc):
		return p, platform.BadReq("loc must look like line:col")
	}
	p.FX, p.FY = math.Min(math.Max(p.FX, 0), 1), math.Min(math.Max(p.FY, 0), 1)
	return p, nil
}
