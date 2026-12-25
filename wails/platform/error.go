// Package platform holds what several ported modules share, like src/error.rs, src/git.rs and
// the project registry do on the Rust side.
package platform

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
)

// Error is the daemon's {"error":{"code","message","reason?","details?"}} envelope.
type Error struct {
	Status  int
	Code    string
	Message string
	Reason  string
	Details any
}

func (e *Error) Error() string { return e.Message }

func (e *Error) WithReason(r string) *Error { e.Reason = r; return e }
func (e *Error) WithDetails(d any) *Error   { e.Details = d; return e }

// WithStatus sets a status other than the code's usual one (a 413 BADREQ, a 504 AGENT_ERR).
func (e *Error) WithStatus(s int) *Error { e.Status = s; return e }

// Rephrase is a new error with e's status and code and msg as its message.
func Rephrase(e *Error, msg string) *Error { return newErr(e.Status, e.Code, msg) }

func newErr(status int, code, msg string) *Error {
	return &Error{Status: status, Code: code, Message: msg}
}

func BadReq(msg string) *Error         { return newErr(400, "BADREQ", msg) }
func Unauth(msg string) *Error         { return newErr(401, "UNAUTH", msg) }
func Sandbox(msg string) *Error        { return newErr(403, "SANDBOX", msg) }
func Enoent(msg string) *Error         { return newErr(404, "ENOENT", msg) }
func Conflict(msg string) *Error       { return newErr(409, "CONFLICT", msg) }
func ChangeRequired(msg string) *Error { return newErr(409, "CHANGE_REQUIRED", msg) }
func GitErr(msg string) *Error         { return newErr(500, "GIT_ERR", msg) }
func IOErr(msg string) *Error          { return newErr(500, "IO", msg) }

// FromIO maps a filesystem error like src/error.rs: not found is ENOENT, anything else IO.
func FromIO(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return Enoent(err.Error())
	}
	return IOErr(err.Error())
}

// Reply writes body as JSON with status, or err as the error envelope when it is set.
func Reply(w http.ResponseWriter, status int, body any, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		var e *Error
		if !errors.As(err, &e) {
			e = IOErr(err.Error())
		}
		detail := map[string]any{"code": e.Code, "message": e.Message}
		if e.Reason != "" {
			detail["reason"] = e.Reason
		}
		if e.Details != nil {
			detail["details"] = e.Details
		}
		w.WriteHeader(e.Status)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": detail})
		return
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// DecodeBody reads a JSON request body into v; shape names the expected body in the error.
func DecodeBody(r *http.Request, v any, shape string) error {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return BadReq(fmt.Sprintf("expected JSON body %s: %v", shape, err))
	}
	return nil
}

// Project is a registered project: its checkout and, when it is on GitHub, owner/name.
type Project struct {
	Dir  string
	Repo string
	// RepoErr: orso couldn't tell whether the project is on GitHub, so Repo is "" but nothing may be
	// written to the live branch.
	RepoErr error
}

// Projects is the project registry as the modules read it (src/projects ProjectRegistry):
// the daemon passes wails/projects' live registry, tests a ProjectMap.
type Projects interface {
	// Get is the project, or ENOENT "no such project: <id>".
	Get(id string) (Project, error)
	// IDs lists every registered project.
	IDs() []string
}

// ProjectMap is a fixed Projects (tests, tools).
type ProjectMap map[string]Project

func (p ProjectMap) Get(id string) (Project, error) {
	project, ok := p[id]
	if !ok {
		return Project{}, Enoent("no such project: " + id)
	}
	return project, nil
}

func (p ProjectMap) IDs() []string {
	ids := make([]string, 0, len(p))
	for id := range p {
		ids = append(ids, id)
	}
	return ids
}

// Query reads a required query parameter, like src/http query_or_badreq.
func Query(r *http.Request, name string) (string, error) {
	if !r.URL.Query().Has(name) {
		return "", BadReq("missing query parameter: " + name)
	}
	return r.URL.Query().Get(name), nil
}

// AgentErr, DevserverErr and GithubErr are the 502 upstream failures of src/domain/error.rs.
func AgentErr(msg string) *Error     { return newErr(502, "AGENT_ERR", msg) }
func DevserverErr(msg string) *Error { return newErr(502, "DEVSERVER_ERR", msg) }
func GithubErr(msg string) *Error    { return newErr(502, "GITHUB_ERR", msg) }
