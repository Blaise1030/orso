package github

import (
	"net/http"

	"github.com/Blaise1030/orso/wails/platform"
)

// IdentityApplier makes every project's commits authored as identity (the projects module's
// apply_identity). Declared here so this package does not import the projects port.
// It answers false, with nothing written, while managed git downloads.
type IdentityApplier interface {
	ApplyIdentity(Identity) bool
}

// Register adds the /api/github/* routes (src/github/http.rs) to mux. POST /api/github/clone
// belongs to the projects port.
func Register(mux *http.ServeMux, auth *Auth, projects IdentityApplier) {
	h := handlers{auth, projects}
	mux.HandleFunc("GET /api/github/status", h.status)
	mux.HandleFunc("POST /api/github/device", h.deviceStart)
	mux.HandleFunc("POST /api/github/device/poll", h.devicePoll)
	mux.HandleFunc("POST /api/github/signout", h.signOut)
	mux.HandleFunc("GET /api/github/repos", h.repos)
	mux.HandleFunc("POST /api/github/repos", h.createRepo)
}

type handlers struct {
	auth     *Auth
	projects IdentityApplier
}

// ApplyCurrent makes every project's commits authored as the current identity, unless they
// already are. The applied lock is held across the read and the write so concurrent sign-in,
// sign-out and status calls cannot leave the projects on a stale identity.
func ApplyCurrent(auth *Auth, projects IdentityApplier) {
	auth.appliedMu.Lock()
	defer auth.appliedMu.Unlock()
	current := auth.Identity()
	if auth.applied != nil && *auth.applied == current {
		return
	}
	// Not written while managed git downloads: the next call tries again.
	if projects.ApplyIdentity(current) {
		auth.applied = &current
	}
}

// GET /api/github/status → {configured, deviceFlow, source, user|null}. A GitHub CLI login that
// appeared or changed since the projects were last updated gives them the new identity.
func (h handlers) status(w http.ResponseWriter, r *http.Request) {
	st := h.auth.Status()
	ApplyCurrent(h.auth, h.projects)
	platform.Reply(w, http.StatusOK, st, nil)
}

// POST /api/github/device → {userCode, verificationUri, expiresIn, interval}.
func (h handlers) deviceStart(w http.ResponseWriter, r *http.Request) {
	d, err := h.auth.StartDevice()
	platform.Reply(w, http.StatusOK, d, err)
}

// POST /api/github/device/poll → {status, user?, interval?}. On success every project's future
// commits are authored by the new user.
func (h handlers) devicePoll(w http.ResponseWriter, r *http.Request) {
	o, err := h.auth.PollDevice()
	if err == nil && o.Status == "signedIn" {
		ApplyCurrent(h.auth, h.projects)
	}
	platform.Reply(w, http.StatusOK, o, err)
}

// POST /api/github/signout. Projects go back to the orso identity (or the CLI login's).
func (h handlers) signOut(w http.ResponseWriter, r *http.Request) {
	h.auth.SignOut()
	ApplyCurrent(h.auth, h.projects)
	platform.Reply(w, http.StatusOK, map[string]bool{"signedOut": true}, nil)
}

// GET /api/github/repos → {repos: [{fullName, private, defaultBranch, canPush, pushedAt}]}.
func (h handlers) repos(w http.ResponseWriter, r *http.Request) {
	repos, cleared, err := h.auth.ReposChecked()
	if cleared {
		// This call dropped an expired session: projects follow the identity that remains.
		ApplyCurrent(h.auth, h.projects)
	}
	platform.Reply(w, http.StatusOK, map[string]any{"repos": repos}, err)
}

// POST /api/github/repos {name, private} → 201 RepoInfo: a new, empty repo under the account.
func (h handlers) createRepo(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name    string `json:"name"`
		Private *bool  `json:"private"`
	}
	err := platform.DecodeBody(r, &req, `{"name": string, "private": bool}`)
	if err == nil && req.Private == nil {
		err = platform.BadReq("missing field `private`")
	}
	if err != nil {
		platform.Reply(w, 0, nil, err)
		return
	}
	repo, err := h.auth.CreateRepo(req.Name, *req.Private)
	platform.Reply(w, http.StatusCreated, repo, err)
}
