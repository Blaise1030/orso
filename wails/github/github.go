// Package github is the port of src/github: GitHub sign-in, the signed-in account, and
// repository access.
//
// Two sources, in order: a device-flow session saved by this daemon ("oauth"), else the
// machine's GitHub CLI login ("cli"). The CLI token is never read: the daemon only runs
// `gh api ...` and lets git call `gh auth git-credential`.
//
// The session (token, plus refresh token and expiry when the app issues them, client id and
// profile) lives in {state dir}/github.json, mode 0600. The token goes to the GitHub API as a
// bearer token and to git per command through GIT_CONFIG_* variables, so it never appears in
// argv or in a repo's config.
package github

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

const (
	sessionFile = "github.json"
	// repo: clone and push (private repos included), for a custom OAuth App. GitHub Apps ignore
	// scope: their permissions are set on the app.
	scopes     = "repo"
	formType   = "application/x-www-form-urlencoded"
	githubJSON = "application/vnd.github+json"
	// How long a successful `gh api user` is reused.
	cliTTL = 60 * time.Second
	// Logged-out or failed results are re-checked soon: the user may be about to run gh auth login.
	cliRetry = 5 * time.Second
	// Retry delay while serving the last good login through a transient gh failure.
	cliStaleRetry = 10 * time.Second
	reposPath     = "/user/repos?per_page=100&sort=pushed"
)

// Config is src/config.rs GithubConfig.
type Config struct {
	ClientID string // GitHub App (or OAuth App) client id; "" disables device-flow sign-in
	APIURL   string // REST API base
	WebURL   string // base for /login/device/code and /login/oauth/access_token
	GitURL   string // base for clone URLs
	GhPath   string // the GitHub CLI binary; "" disables the CLI login
	// Global git config file to read the commit identity from (tests); "" = the real one.
	GitGlobalConfig string
	GetCacheTTL     time.Duration
	// AppSlug is the GitHub App's URL name, for the repository-access links; "" hides them.
	// Flag --github-app-slug, env ORSO_GITHUB_APP_SLUG.
	AppSlug string
}

// DefaultClientID is orso's GitHub App (or OAuth App), for sign-in through the device flow (config.rs
// DEFAULT_CLIENT_ID). Not a secret: the device flow uses no client secret.
const DefaultClientID = "Ov23liUU4NzEYSAS8jY8"

// DefaultConfig matches GithubConfig::default().
func DefaultConfig() Config {
	return Config{APIURL: "https://api.github.com", WebURL: "https://github.com", GitURL: "https://github.com", GhPath: "gh", GetCacheTTL: CacheTTL}
}

// Identity is a commit author (src/git.rs Identity).
type Identity struct{ Name, Email string }

// OrsoIdentity is used when nobody is signed in.
func OrsoIdentity() Identity { return Identity{Name: "orso", Email: "orso@localhost"} }

type User struct {
	Login     string  `json:"login"`
	ID        uint64  `json:"id"`
	Name      *string `json:"name"`
	AvatarURL string  `json:"avatarUrl"`
}

// Identity: profile name (or login) and GitHub's noreply address.
func (u User) Identity() Identity {
	name := u.Login
	if u.Name != nil && strings.TrimSpace(*u.Name) != "" {
		name = strings.TrimSpace(*u.Name)
	}
	return Identity{Name: name, Email: fmt.Sprintf("%d+%s@users.noreply.github.com", u.ID, u.Login)}
}

type Status struct {
	Configured bool    `json:"configured"`
	DeviceFlow bool    `json:"deviceFlow"` // a client id is configured
	Source     *string `json:"source"`     // "oauth" or "cli"
	User       *User   `json:"user"`
	// ManageAccessURL is where to choose the repositories the app can use: set for a device-flow
	// session when AppSlug is.
	ManageAccessURL *string `json:"manageAccessUrl,omitempty"`
}

type DeviceStart struct {
	UserCode        string `json:"userCode"`
	VerificationURI string `json:"verificationUri"`
	ExpiresIn       uint64 `json:"expiresIn"`
	Interval        uint64 `json:"interval"`
}

// PollOutcome is one poll of the device flow: status pending | slowDown | signedIn | expired | denied.
type PollOutcome struct {
	Status   string  `json:"status"`
	Interval *uint64 `json:"interval,omitempty"`
	User     *User   `json:"user,omitempty"`
}

type RepoInfo struct {
	FullName      string  `json:"fullName"`
	Private       bool    `json:"private"`
	DefaultBranch string  `json:"defaultBranch"`
	CanPush       bool    `json:"canPush"`
	PushedAt      *string `json:"pushedAt"`
}

// PullRequest is what FindPR returns.
type PullRequest struct {
	Number  uint64 `json:"number"`
	HTMLURL string `json:"htmlUrl"`
	Title   string `json:"title"`
	Draft   bool   `json:"draft"`
	NodeID  string `json:"-"` // GraphQL node id, for mutations; never sent to the web UI
}

type apiUser struct {
	Login     string  `json:"login"`
	ID        uint64  `json:"id"`
	Name      *string `json:"name"`
	AvatarURL string  `json:"avatar_url"`
}

func (u apiUser) user() User {
	return User{Login: u.Login, ID: u.ID, Name: u.Name, AvatarURL: u.AvatarURL}
}

type apiRepo struct {
	FullName      string  `json:"full_name"`
	Private       bool    `json:"private"`
	DefaultBranch string  `json:"default_branch"`
	PushedAt      *string `json:"pushed_at"`
	Permissions   *struct {
		Push bool `json:"push"`
	} `json:"permissions"`
}

func (r apiRepo) info() RepoInfo {
	return RepoInfo{FullName: r.FullName, Private: r.Private, DefaultBranch: r.DefaultBranch, CanPush: r.Permissions != nil && r.Permissions.Push, PushedAt: r.PushedAt}
}

type apiPull struct {
	Number  uint64 `json:"number"`
	NodeID  string `json:"node_id"`
	HTMLURL string `json:"html_url"`
	Title   string `json:"title"`
	Draft   bool   `json:"draft"`
	Head    *struct {
		SHA string `json:"sha"`
	} `json:"head"`
}

// PRTitle: the draft PR title is the change's display title.
func PRTitle(changeTitle string) string { return strings.TrimSpace(changeTitle) }

// PRBody: the writer's description, or a line naming the change when there is none.
func PRBody(changeTitle, description string) string {
	if d := strings.TrimSpace(description); d != "" {
		return d
	}
	return "Preview of change: " + strings.TrimSpace(changeTitle)
}

// session is the saved sign-in. The fields after Token are optional, so older files still parse.
type session struct {
	Token        string    `json:"token"`
	RefreshToken string    `json:"refreshToken,omitempty"`
	ExpiresAt    time.Time `json:"expiresAt,omitzero"` // zero: never expires
	ClientID     string    `json:"clientId,omitempty"` // the app the token was issued to
	User         User      `json:"user"`
}

type pending struct {
	deviceCode string
	expiresAt  time.Time
	interval   uint64 // seconds between polls, as GitHub asked (raised on slow_down)
}

// cliState is what gh told us, cached until expires.
type cliState struct {
	expires     time.Time
	user        *User
	gitIdentity *Identity // the machine's global git identity, if name and email are both set
}

type ghOutput struct {
	code   int // -1 when killed by a signal
	stdout []byte
	stderr string
}

// loggedOut: gh's own "not logged in", exit code 4 or its `gh auth login` hint.
func (o ghOutput) loggedOut() bool {
	return o.code == 4 || strings.Contains(o.stderr, "auth login") || strings.Contains(o.stderr, "not logged in")
}

type ghFail struct {
	missing bool // the binary does not exist
	err     *platform.Error
}

// Auth is GithubAuth.
type Auth struct {
	cfg  Config
	path string
	http *http.Client

	mu      sync.Mutex // session and pending
	session *session
	pending *pending

	cliMu sync.Mutex // held across a gh refresh so concurrent callers share one
	cli   *cliState

	applied   *Identity // the identity last written to the projects
	appliedMu sync.Mutex

	cache *getCache

	rawMu    sync.Mutex // review images by repo@sha:path, oldest first
	rawFiles []rawFile
}

type rawFile struct {
	key  string
	data []byte
}

// Open loads a saved session from stateDir if there is one.
func Open(cfg Config, stateDir string) *Auth {
	a := &Auth{cfg: cfg, path: filepath.Join(stateDir, sessionFile), http: &http.Client{Timeout: 30 * time.Second}, cache: newGetCache(cfg.GetCacheTTL)}
	if b, err := os.ReadFile(a.path); err == nil {
		var s session
		if json.Unmarshal(b, &s) == nil {
			a.session = &s
		}
	}
	return a
}

func githubErr(msg string) *platform.Error {
	return platform.GithubErr(msg)
}

// NotSignedIn is the 400 github_sign_in error.
func NotSignedIn() *platform.Error {
	return githubErr("sign in with GitHub first").WithStatus(400).WithReason("github_sign_in")
}

func unreachable(err error) *platform.Error { return githubErr("cannot reach GitHub: " + err.Error()) }

func ptr[T any](v T) *T { return &v }

func (a *Auth) Status() Status {
	deviceFlow := a.cfg.ClientID != ""
	a.mu.Lock()
	s := a.session
	a.mu.Unlock()
	if s != nil {
		u := s.User
		st := Status{Configured: true, DeviceFlow: deviceFlow, Source: ptr("oauth"), User: &u}
		if a.cfg.AppSlug != "" {
			st.ManageAccessURL = ptr(a.web() + "/apps/" + url.PathEscape(a.cfg.AppSlug) + "/installations/new")
		}
		return st
	}
	st := Status{DeviceFlow: deviceFlow, User: a.cliState().user}
	st.Configured = deviceFlow || st.User != nil
	if st.User != nil {
		st.Source = ptr("cli")
	}
	return st
}

// cliState is the gh login, cached for a minute; runs `gh api user` when stale.
func (a *Auth) cliState() cliState {
	a.cliMu.Lock()
	defer a.cliMu.Unlock()
	if a.cli != nil && time.Now().Before(a.cli.expires) {
		return *a.cli
	}
	var state cliState
	switch user, outcome := a.fetchCLIUser(); outcome {
	case "in":
		// While managed git downloads the global identity can't be read yet: don't keep the
		// answer, so the first call once git is ready reads it.
		expires := time.Now().Add(cliTTL)
		if platform.GitIsReady() != nil {
			expires = time.Now()
		}
		state = cliState{expires: expires, user: user, gitIdentity: globalGitIdentity(a.cfg.GitGlobalConfig)}
	case "out":
		state = cliState{expires: time.Now().Add(cliRetry)}
	default:
		// A transient failure is not a logout: keep serving the last good login.
		if a.cli != nil && a.cli.user != nil {
			state = *a.cli
			state.expires = time.Now().Add(cliStaleRetry)
		} else {
			state = cliState{expires: time.Now().Add(cliRetry)}
		}
	}
	a.cli = &state
	return state
}

func (a *Auth) dropCLI() {
	a.cliMu.Lock()
	a.cli = nil
	a.cliMu.Unlock()
}

// fetchCLIUser reports "in" with the user, "out" (gh missing or logged out) or "failed"
// (timeout, network, unparsable: says nothing about the login).
func (a *Auth) fetchCLIUser() (*User, string) {
	out, fail := a.runGh([]string{"api", "user"}, 10*time.Second, nil)
	if fail != nil {
		if fail.missing {
			return nil, "out"
		}
		return nil, "failed"
	}
	if out.code == 0 {
		var u apiUser
		if json.Unmarshal(out.stdout, &u) != nil {
			return nil, "failed"
		}
		user := u.user()
		return &user, "in"
	}
	if out.loggedOut() {
		return nil, "out"
	}
	return nil, "failed"
}

// runGh runs gh without a terminal, with a deadline and optional stdin. Callers must not log
// stdout.
func (a *Auth) runGh(args []string, timeout time.Duration, input []byte) (ghOutput, *ghFail) {
	if a.cfg.GhPath == "" {
		return ghOutput{}, &ghFail{missing: true, err: githubErr("GitHub CLI is not available")}
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, a.cfg.GhPath, args...)
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "NO_COLOR=1")
	if input != nil {
		cmd.Stdin = bytes.NewReader(input)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return ghOutput{}, &ghFail{err: githubErr("GitHub CLI: gh timed out")}
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		missing := errors.Is(err, fs.ErrNotExist) || errors.Is(err, exec.ErrNotFound)
		return ghOutput{}, &ghFail{missing: missing, err: githubErr("GitHub CLI: cannot run gh: " + err.Error())}
	}
	return ghOutput{code: cmd.ProcessState.ExitCode(), stdout: stdout.Bytes(), stderr: strings.TrimSpace(stderr.String())}, nil
}

// Token is the device-flow session token, "" without one.
func (a *Auth) Token() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.session == nil {
		return ""
	}
	return a.session.Token
}

// Identity is the signed-in person's commit identity, or OrsoIdentity. With the GitHub CLI it
// is the machine's global git identity when set, else the GitHub profile.
func (a *Auth) Identity() Identity {
	a.mu.Lock()
	s := a.session
	a.mu.Unlock()
	if s != nil {
		return s.User.Identity()
	}
	cli := a.cliState()
	switch {
	case cli.gitIdentity != nil:
		return *cli.gitIdentity
	case cli.user != nil:
		return cli.user.Identity()
	}
	return OrsoIdentity()
}

// NoteApplied records that the projects now carry identity (daemon start).
func (a *Auth) NoteApplied(identity Identity) {
	a.appliedMu.Lock()
	a.applied = &identity
	a.appliedMu.Unlock()
}

// CloneURL is {git_url}/{repo}.git for a validated owner/name.
func (a *Auth) CloneURL(repo string) string {
	return strings.TrimRight(a.cfg.GitURL, "/") + "/" + repo + ".git"
}

// GitEnv authenticates git to git_url with the session token, else through gh.
func (a *Auth) GitEnv() ([]string, error) {
	if t := a.Token(); t != "" {
		return GitAuthEnv(a.cfg.GitURL, t), nil
	}
	if a.cliState().user != nil {
		return GitCLIEnv(a.cfg.GitURL, a.cfg.GhPath), nil
	}
	return nil, NotSignedIn()
}

func (a *Auth) clientID() (string, error) {
	if a.cfg.ClientID == "" {
		return "", githubErr("GitHub sign-in is not configured: start the daemon with --github-client-id").WithStatus(400)
	}
	return a.cfg.ClientID, nil
}

func (a *Auth) web() string { return strings.TrimRight(a.cfg.WebURL, "/") }
func (a *Auth) api() string { return strings.TrimRight(a.cfg.APIURL, "/") }

func (a *Auth) postForm(url, body string) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		return nil, unreachable(err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", formType)
	return a.do(req)
}

func (a *Auth) do(req *http.Request) (*http.Response, error) {
	req.Header.Set("User-Agent", "orso")
	res, err := a.http.Do(req)
	if err != nil {
		return nil, unreachable(err)
	}
	return res, nil
}

func (a *Auth) StartDevice() (*DeviceStart, error) {
	clientID, err := a.clientID()
	if err != nil {
		return nil, err
	}
	res, err := a.postForm(a.web()+"/login/device/code", form([][2]string{{"client_id", clientID}, {"scope", scopes}}))
	if err != nil {
		return nil, err
	}
	var code struct {
		DeviceCode      string `json:"device_code"`
		UserCode        string `json:"user_code"`
		VerificationURI string `json:"verification_uri"`
		ExpiresIn       uint64 `json:"expires_in"`
		Interval        uint64 `json:"interval"`
	}
	if err := parse(res, &code); err != nil {
		return nil, err
	}
	a.mu.Lock()
	a.pending = &pending{deviceCode: code.DeviceCode, expiresAt: time.Now().Add(time.Duration(code.ExpiresIn) * time.Second), interval: code.Interval}
	a.mu.Unlock()
	return &DeviceStart{UserCode: code.UserCode, VerificationURI: code.VerificationURI, ExpiresIn: code.ExpiresIn, Interval: code.Interval}, nil
}

// PollDevice asks GitHub once whether the user approved the code. The client calls it every
// interval seconds (longer after slowDown).
func (a *Auth) PollDevice() (*PollOutcome, error) {
	clientID, err := a.clientID()
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	p := a.pending
	switch {
	case p == nil:
		a.mu.Unlock()
		return nil, platform.BadReq("no GitHub sign-in in progress")
	case !time.Now().Before(p.expiresAt):
		a.pending = nil
		a.mu.Unlock()
		return &PollOutcome{Status: "expired"}, nil
	}
	deviceCode := p.deviceCode
	a.mu.Unlock()

	asked := time.Now() // the token's lifetime counts from GitHub's answer, not after fetchUser
	res, err := a.postForm(a.web()+"/login/oauth/access_token", form([][2]string{
		{"client_id", clientID}, {"device_code", deviceCode}, {"grant_type", "urn:ietf:params:oauth:grant-type:device_code"},
	}))
	if err != nil {
		return nil, err
	}
	var tok struct {
		AccessToken      *string `json:"access_token"`
		RefreshToken     string  `json:"refresh_token"`
		ExpiresIn        uint64  `json:"expires_in"` // seconds; 0 when the token never expires
		Error            *string `json:"error"`
		ErrorDescription *string `json:"error_description"`
		Interval         *uint64 `json:"interval"`
	}
	if err := parse(res, &tok); err != nil {
		return nil, err
	}
	if tok.AccessToken != nil {
		user, err := a.fetchUser(*tok.AccessToken)
		if err != nil {
			a.clearPending(deviceCode)
			return nil, err
		}
		s := session{Token: *tok.AccessToken, RefreshToken: tok.RefreshToken, ClientID: clientID, User: user}
		if tok.ExpiresIn > 0 && tok.ExpiresIn < math.MaxInt64/uint64(time.Second) { // larger would overflow: never expires
			s.ExpiresAt = asked.Add(time.Duration(tok.ExpiresIn) * time.Second)
		}
		ok, err := a.commitSession(deviceCode, s)
		switch {
		case err != nil:
			a.clearPending(deviceCode)
			return nil, err
		case !ok:
			return nil, githubErr("sign-in was cancelled").WithStatus(409)
		}
		return &PollOutcome{Status: "signedIn", User: &user}, nil
	}
	errCode := ""
	if tok.Error != nil {
		errCode = *tok.Error
	}
	switch errCode {
	case "authorization_pending":
		return &PollOutcome{Status: "pending"}, nil
	case "slow_down":
		a.mu.Lock()
		defer a.mu.Unlock()
		current := uint64(5)
		if a.pending != nil && a.pending.deviceCode == deviceCode {
			current = a.pending.interval
		}
		interval := current + 5
		if tok.Interval != nil {
			interval = *tok.Interval
		}
		if a.pending != nil && a.pending.deviceCode == deviceCode {
			a.pending.interval = interval
		}
		return &PollOutcome{Status: "slowDown", Interval: &interval}, nil
	case "expired_token":
		a.clearPending(deviceCode)
		return &PollOutcome{Status: "expired"}, nil
	case "access_denied":
		a.clearPending(deviceCode)
		return &PollOutcome{Status: "denied"}, nil
	}
	// Terminal: incorrect_device_code, device_flow_disabled, bad credentials, ...
	a.clearPending(deviceCode)
	if errCode == "device_flow_disabled" {
		return nil, githubErr(`Device Flow is not enabled for this GitHub App (or OAuth App): tick "Enable Device Flow" in its settings`)
	}
	why := "no token in the response"
	if tok.ErrorDescription != nil {
		why = *tok.ErrorDescription
	} else if tok.Error != nil {
		why = errCode
	}
	return nil, githubErr("GitHub sign-in failed: " + why)
}

// clearPending drops the pending device flow if it is still the one for deviceCode.
func (a *Auth) clearPending(deviceCode string) {
	a.mu.Lock()
	if a.pending != nil && a.pending.deviceCode == deviceCode {
		a.pending = nil
	}
	a.mu.Unlock()
}

func (a *Auth) SignOut() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.session, a.pending = nil, nil
	_ = os.Remove(a.path)
}

// SignOutIfToken clears the session (and its file) only if it holds token; reports whether it did.
func (a *Auth) SignOutIfToken(token string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.session == nil || a.session.Token != token {
		return false
	}
	a.session, a.pending = nil, nil
	_ = os.Remove(a.path)
	return true
}

// commitSession persists and activates s, but only if the flow for deviceCode is still the
// pending one (not signed out or restarted meanwhile). Check and write share one lock so a
// concurrent sign-out cannot be undone.
func (a *Auth) commitSession(deviceCode string, s session) (bool, error) {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return false, platform.IOErr("serialize GitHub session: " + err.Error())
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.pending == nil || a.pending.deviceCode != deviceCode {
		return false, nil
	}
	if err := writePrivate(a.path, b); err != nil {
		return false, err
	}
	a.session, a.pending = &s, nil
	return true, nil
}

// writePrivate writes a 0600 file through a fresh temp file and a rename (src/fs.rs write_private).
func writePrivate(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return platform.FromIO(err)
	}
	tmp := path + ".tmp"
	_ = os.Remove(tmp) // a leftover could carry looser permissions; O_EXCL also refuses a symlink
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return platform.FromIO(err)
	}
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
		return platform.FromIO(err)
	}
	return nil
}

// Repos lists the repositories the user can access, most recently pushed first (the first 100
// from /user/repos; with a GitHub App token, every repository its installations reach).
func (a *Auth) Repos() ([]RepoInfo, error) {
	r, _, err := a.ReposChecked()
	return r, err
}

// ReposChecked is Repos, also reporting whether this call cleared the session (or the cached
// CLI login) because GitHub or gh said it was no longer signed in.
func (a *Auth) ReposChecked() ([]RepoInfo, bool, error) {
	token := a.Token()
	if token == "" {
		return a.cliRepos()
	}
	if strings.HasPrefix(token, "ghu_") {
		return a.installationRepos(token)
	}
	var repos []apiRepo
	if cleared, err := a.tokenGet(token, reposPath, &repos); err != nil {
		return nil, cleared, err
	}
	return infos(repos), false, nil
}

// installationRepos lists what a GitHub App's user token (ghu_) can reach through the app's
// installations, most recently pushed first. /user/repos would also list every public repository
// the user can read, which the app can't write to.
func (a *Auth) installationRepos(token string) ([]RepoInfo, bool, error) {
	type installation struct {
		ID uint64 `json:"id"`
	}
	installs, cleared, err := tokenAll(a, token, "/user/installations", func(p struct {
		Installations []installation `json:"installations"`
	}) []installation {
		return p.Installations
	})
	if err != nil {
		return nil, cleared, err
	}
	var repos []apiRepo
	for _, in := range installs {
		page, cleared, err := tokenAll(a, token, fmt.Sprintf("/user/installations/%d/repositories", in.ID), func(p struct {
			Repositories []apiRepo `json:"repositories"`
		}) []apiRepo {
			return p.Repositories
		})
		if errors.Is(err, errRefused) {
			continue // suspended, or an org whose SAML session has lapsed: list the others
		}
		if err != nil {
			return nil, cleared, err
		}
		repos = append(repos, page...)
	}
	// RFC 3339 times in UTC sort as strings; never pushed goes last.
	sort.SliceStable(repos, func(i, j int) bool {
		pi, pj := repos[i].PushedAt, repos[j].PushedAt
		return pi != nil && (pj == nil || *pi > *pj)
	})
	return infos(repos), false, nil
}

// tokenAll is every item of a paginated list at path (no query), as getAll, but read with token
// directly through tokenGet: getAll's 401 can't report a cleared session, and the list should be
// fresh each time it opens.
func tokenAll[P, T any](a *Auth, token, path string, items func(P) []T) ([]T, bool, error) {
	all := []T{}
	for page := 1; page <= maxPages; page++ {
		var p P
		if cleared, err := a.tokenGet(token, fmt.Sprintf("%s?per_page=%d&page=%d", path, pageSize, page), &p); err != nil {
			return nil, cleared, err
		}
		batch := items(p)
		all = append(all, batch...)
		if len(batch) < pageSize {
			break
		}
	}
	return all, false, nil
}

// tokenGet is a GET of path with token, uncached. A 401 forgets the session so the UI offers
// sign-in, and reports whether it did.
func (a *Auth) tokenGet(token, path string, v any) (bool, error) {
	req, _ := http.NewRequest(http.MethodGet, a.api()+path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", githubJSON)
	res, err := a.do(req)
	if err != nil {
		return false, err
	}
	if res.StatusCode == http.StatusUnauthorized {
		res.Body.Close()
		// Revoked or expired token: only if it is still the rejected token, so a slow 401 can't
		// wipe a newer session.
		cleared := a.SignOutIfToken(token)
		return cleared, githubErr("your GitHub session expired — sign in again").WithStatus(400)
	}
	if res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusNotFound {
		return false, fmt.Errorf("%w: %w", errRefused, parse(res, v))
	}
	return false, parse(res, v)
}

// errRefused marks a tokenGet that GitHub answered 403 or 404; it wraps the usual error.
var errRefused = errors.New("GitHub refused")

func infos(repos []apiRepo) []RepoInfo {
	out := make([]RepoInfo, len(repos))
	for i, r := range repos {
		out[i] = r.info()
	}
	return out
}

func (a *Auth) cliRepos() ([]RepoInfo, bool, error) {
	if a.cliState().user == nil {
		return nil, false, NotSignedIn()
	}
	out, fail := a.runGh([]string{"api", reposPath}, 30*time.Second, nil)
	if fail != nil {
		return nil, false, fail.err.WithStatus(502)
	}
	if out.code != 0 {
		if out.loggedOut() {
			a.dropCLI()
			return nil, true, githubErr("GitHub CLI is not logged in — run `gh auth login`").WithStatus(400)
		}
		tail := []rune(out.stderr)
		if len(tail) > 300 {
			tail = tail[len(tail)-300:]
		}
		return nil, false, githubErr("GitHub CLI: " + string(tail))
	}
	var repos []apiRepo
	if json.Unmarshal(out.stdout, &repos) != nil {
		return nil, false, githubErr("unexpected response from the GitHub CLI")
	}
	return infos(repos), false, nil
}

func (a *Auth) fetchUser(token string) (User, error) {
	req, _ := http.NewRequest(http.MethodGet, a.api()+"/user", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", githubJSON)
	res, err := a.do(req)
	if err != nil {
		return User{}, err
	}
	var u apiUser
	if err := parse(res, &u); err != nil {
		return User{}, err
	}
	return u.user(), nil
}

// FindPR is the open PR for headBranch on owner/name, or nil.
func (a *Auth) FindPR(repo, headBranch string) (*PullRequest, error) {
	owner, _, ok := strings.Cut(repo, "/")
	if !ok {
		return nil, platform.BadReq(fmt.Sprintf("not a GitHub repository: %q", repo))
	}
	var pulls []apiPull
	if err := a.getJSON(fmt.Sprintf("/repos/%s/pulls?head=%s:%s&state=open", repo, urlencode(owner), urlencode(headBranch)), &pulls); err != nil {
		return nil, err
	}
	if len(pulls) == 0 {
		return nil, nil
	}
	p := pulls[0]
	return &PullRequest{Number: p.Number, HTMLURL: p.HTMLURL, Title: p.Title, Draft: p.Draft, NodeID: p.NodeID}, nil
}

// SignedInLogin is the login of the signed-in user.
func (a *Auth) SignedInLogin() (string, error) {
	if u := a.Status().User; u != nil {
		return u.Login, nil
	}
	return "", NotSignedIn()
}

// CanPush says whether the signed-in user can push to repo.
func (a *Auth) CanPush(repo string) (bool, error) {
	var r apiRepo
	if err := a.getJSON("/repos/"+repo, &r); err != nil {
		return false, err
	}
	return r.Permissions != nil && r.Permissions.Push, nil
}

// CreateRepo makes an empty repo (no README, so the site's own history is its first commit)
// under the signed-in account.
func (a *Auth) CreateRepo(name string, private bool) (RepoInfo, error) {
	if !validPart(name) {
		return RepoInfo{}, platform.BadReq(fmt.Sprintf("not a GitHub repository name: %q", name))
	}
	status, out, err := a.apiRaw(http.MethodPost, "/user/repos", map[string]any{"name": name, "private": private, "auto_init": false})
	if err != nil {
		return RepoInfo{}, err
	}
	if !success(status) {
		return RepoInfo{}, githubErr(fmt.Sprintf("GitHub couldn't create the repository: %s", firstRunes(string(out), 300)))
	}
	var r apiRepo
	if json.Unmarshal(out, &r) != nil {
		return RepoInfo{}, githubErr("unexpected response from GitHub")
	}
	return r.info(), nil
}

// MainHead is the commit GitHub's live branch (the project's default branch) currently points at.
func (a *Auth) MainHead(repo, live string) (string, error) {
	var b struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	err := a.getJSON("/repos/"+repo+"/branches/"+live, &b)
	return b.Commit.SHA, err
}

// EnsureHead is 409 head_moved unless number's head is still headSHA (read fresh, not cached).
func (a *Auth) EnsureHead(repo string, number uint64, headSHA string) error {
	var pull apiPull
	if err := a.apiJSON(http.MethodGet, fmt.Sprintf("/repos/%s/pulls/%d", repo, number), nil, &pull); err != nil {
		return err
	}
	if pull.Head == nil || pull.Head.SHA != headSHA {
		return platform.Conflict("This change was updated since you opened it").WithReason("head_moved")
	}
	return nil
}

// getJSON is a GET of path: with a token through the GET cache, through `gh api` without.
func (a *Auth) getJSON(path string, v any) error {
	token := a.Token()
	if token == "" {
		return a.apiJSON(http.MethodGet, path, nil, v)
	}
	body, err := a.cachedGet(token, path)
	if err != nil {
		return err
	}
	if json.Unmarshal(body, v) != nil {
		return githubErr("unexpected response from GitHub")
	}
	return nil
}

// cachedGet is the body of a token GET of path: reused while fresh, revalidated once stale,
// fetched once for concurrent identical calls.
func (a *Auth) cachedGet(token, path string) ([]byte, error) {
	url := a.api() + path
	key := cacheKey(token, url)
	land := a.cache.flight(key)
	defer land()
	l := a.cache.lookup(key)
	if l.kind == fresh {
		return l.body, nil
	}
	get := func(etag, since string) (*http.Response, error) {
		req, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil {
			return nil, unreachable(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", githubJSON)
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		if since != "" {
			req.Header.Set("If-Modified-Since", since)
		}
		return a.do(req)
	}
	res, err := get(l.etag, l.lastModified)
	if err != nil {
		return nil, err
	}
	if res.StatusCode == http.StatusNotModified {
		res.Body.Close()
		if body, ok := a.cache.revalidated(key); ok {
			return body, nil
		}
		// Evicted in the meantime: ask again without validators.
		if res, err = get("", ""); err != nil {
			return nil, err
		}
	}
	return a.storeGet(res, token, url, key)
}

// storeGet is a GET response's body, stored when 2xx; otherwise the same errors as parseGithub.
func (a *Auth) storeGet(res *http.Response, token, url, key string) ([]byte, error) {
	body, err := readBody(res)
	if err != nil {
		return nil, err
	}
	if res.StatusCode == http.StatusUnauthorized {
		a.SignOutIfToken(token)
		return nil, platform.Unauth("your GitHub session expired — sign in again")
	}
	if !success(res.StatusCode) {
		return nil, githubError(res.StatusCode, body)
	}
	a.cache.store(key, url, body, res.Header.Get("ETag"), res.Header.Get("Last-Modified"))
	return body, nil
}

// forgetAfterWrite: after a write to path, cached GETs of its repository (or, for a path that
// names none, every cached GET) may be out of date.
func (a *Auth) forgetAfterWrite(path string) {
	if repo, ok := repoPrefix(path); ok {
		a.cache.invalidate(a.api() + repo)
	} else {
		a.cache.clear()
	}
}

// apiJSON is a REST call to path with the session token, else through `gh api` when only the
// GitHub CLI is logged in. A write also drops the cached GETs it may have changed.
func (a *Auth) apiJSON(method, path string, body, v any) error {
	status, out, err := a.apiRaw(method, path, body)
	if err != nil {
		return err
	}
	if !success(status) {
		return githubError(status, out)
	}
	if json.Unmarshal(out, v) != nil {
		return githubErr("unexpected response from GitHub")
	}
	return nil
}

// apiRaw is apiJSON returning GitHub's status and body instead of mapping a failure to an
// error, so the caller can say what a refusal means for its own action.
func (a *Auth) apiRaw(method, path string, body any) (int, []byte, error) {
	if method != http.MethodGet {
		defer a.forgetAfterWrite(path)
	}
	var input []byte
	if body != nil {
		var err error
		if input, err = json.Marshal(body); err != nil {
			return 0, nil, platform.BadReq(err.Error())
		}
	}
	if token := a.Token(); token != "" {
		req, err := http.NewRequest(method, a.api()+path, bytes.NewReader(input))
		if err != nil {
			return 0, nil, unreachable(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", githubJSON)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := a.do(req)
		if err != nil {
			return 0, nil, err
		}
		out, err := readBody(res)
		if err != nil {
			return 0, nil, err
		}
		if res.StatusCode == http.StatusUnauthorized {
			a.SignOutIfToken(token)
			return 0, nil, platform.Unauth("your GitHub session expired — sign in again")
		}
		return res.StatusCode, out, nil
	}
	if a.cliState().user == nil {
		return 0, nil, NotSignedIn()
	}
	args := []string{"api", "--method", method, path}
	if body != nil {
		args = append(args, "--input", "-")
	}
	out, fail := a.runGh(args, 30*time.Second, input)
	if fail != nil {
		return 0, nil, fail.err.WithStatus(502)
	}
	if out.loggedOut() {
		a.dropCLI()
		return 0, nil, NotSignedIn()
	}
	if out.code == 0 {
		return http.StatusOK, out.stdout, nil
	}
	if status, ok := ghHTTPStatus(out.stderr); ok {
		return status, out.stdout, nil
	}
	return 0, nil, githubErr("GitHub CLI: " + firstRunes(out.stderr, 300))
}

func success(status int) bool { return status >= 200 && status < 300 }

func readBody(res *http.Response) ([]byte, error) {
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, unreachable(err)
	}
	return b, nil
}

func statusText(status int) string { return fmt.Sprintf("%d %s", status, http.StatusText(status)) }

func firstRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// parse decodes a 2xx JSON response; a failure never quotes the body's parse error (it can
// carry a token).
func parse(res *http.Response, v any) error {
	body, err := readBody(res)
	if err != nil {
		return err
	}
	if !success(res.StatusCode) {
		return githubErr(fmt.Sprintf("GitHub returned %s: %s", statusText(res.StatusCode), firstRunes(string(body), 300)))
	}
	if json.Unmarshal(body, v) != nil {
		return githubErr("unexpected response from GitHub")
	}
	return nil
}

// githubError is a failed (non-401) GitHub API response: 403 and 422 get their own codes.
func githubError(status int, body []byte) error {
	switch status {
	case http.StatusForbidden:
		return platform.Sandbox("You don't have push access")
	case http.StatusUnprocessableEntity:
		return platform.Conflict("GitHub couldn't share this change: " + firstRunes(string(body), 200))
	}
	return githubErr(fmt.Sprintf("GitHub returned %s: %s", statusText(status), firstRunes(string(body), 300)))
}

// ghHTTPStatus is the HTTP status in a failed `gh api`'s stderr, e.g. `gh: Not Found (HTTP 404)`.
func ghHTTPStatus(stderr string) (int, bool) {
	_, rest, ok := strings.Cut(stderr, "(HTTP ")
	if !ok || len(rest) < 3 {
		return 0, false
	}
	code, err := strconv.Atoi(rest[:3])
	if err != nil || code < 100 || code > 999 {
		return 0, false
	}
	return code, true
}

// ValidateRepo checks owner/name with GitHub's allowed characters; returns it trimmed.
func ValidateRepo(s string) (string, error) {
	s = strings.TrimSpace(s)
	owner, name, ok := strings.Cut(s, "/")
	if ok && validPart(owner) && validPart(name) && !strings.HasSuffix(s, ".git") {
		return s, nil
	}
	return "", platform.BadReq(fmt.Sprintf("not a GitHub repository (owner/name): %q", s))
}

func validPart(p string) bool {
	if p == "" || len(p) > 100 || p == "." || p == ".." || p[0] == '-' {
		return false
	}
	for _, b := range []byte(p) {
		if !isAlnum(b) && !strings.ContainsRune("-_.", rune(b)) {
			return false
		}
	}
	return true
}

func isAlnum(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
}

func form(pairs [][2]string) string {
	parts := make([]string, len(pairs))
	for i, p := range pairs {
		parts[i] = p[0] + "=" + urlencode(p[1])
	}
	return strings.Join(parts, "&")
}

// urlencode percent-encodes everything but RFC 3986 unreserved bytes.
func urlencode(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if isAlnum(c) || strings.ContainsRune("-_.~", rune(c)) {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// GitAuthEnv is the environment for one git command that authenticates HTTPS requests to
// gitURL the way actions/checkout does, without touching any config file or argv.
func GitAuthEnv(gitURL, token string) []string {
	basic := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + token))
	key := "http." + strings.TrimRight(gitURL, "/") + "/.extraheader"
	return []string{
		"GIT_TERMINAL_PROMPT=0",
		"GIT_ASKPASS=",
		"GIT_CONFIG_COUNT=3",
		// Reset any user-level extraheader for this host, then set ours.
		"GIT_CONFIG_KEY_0=" + key,
		"GIT_CONFIG_VALUE_0=",
		"GIT_CONFIG_KEY_1=" + key,
		"GIT_CONFIG_VALUE_1=AUTHORIZATION: basic " + basic,
		"GIT_CONFIG_KEY_2=credential.helper",
		"GIT_CONFIG_VALUE_2=",
	}
}

// GitCLIEnv is the environment for one git command that gets HTTPS credentials for gitURL from
// `gh auth git-credential`. The token never passes through this process.
func GitCLIEnv(gitURL, gh string) []string {
	key := "credential." + strings.TrimRight(gitURL, "/") + ".helper"
	for _, b := range []byte(gh) {
		if !isAlnum(b) && !strings.ContainsRune("/._-+@:", rune(b)) {
			gh = "'" + strings.ReplaceAll(gh, "'", `'\''`) + "'"
			break
		}
	}
	return []string{
		"GIT_TERMINAL_PROMPT=0",
		"GIT_ASKPASS=",
		"GIT_CONFIG_COUNT=2",
		// Reset any helpers for this host, then ask gh.
		"GIT_CONFIG_KEY_0=" + key,
		"GIT_CONFIG_VALUE_0=",
		"GIT_CONFIG_KEY_1=" + key,
		"GIT_CONFIG_VALUE_1=!" + gh + " auth git-credential",
	}
}

// globalGitIdentity is `git config --global user.name/email` when both are set. global
// overrides the global config file (tests); "" uses the real one.
func globalGitIdentity(global string) *Identity {
	get := func(key string) string {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cmd, err := platform.GitCommandContext(ctx, "config", "--global", "--get", key)
		if err != nil {
			return ""
		}
		if global != "" {
			cmd.Env = append(cmd.Env, "GIT_CONFIG_GLOBAL="+global)
		}
		out, err := cmd.Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	name := get("user.name")
	if name == "" {
		return nil
	}
	email := get("user.email")
	if email == "" {
		return nil
	}
	return &Identity{Name: name, Email: email}
}
