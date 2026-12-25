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
	"log"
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
	// A token expiring sooner is refreshed before use; the refresh gives up after refreshTimeout.
	refreshWindow  = 5 * time.Minute
	refreshTimeout = 10 * time.Second
	// After a failed refresh, callers within refreshRetry reuse its outcome instead of asking again.
	refreshRetry = 30 * time.Second
	// How long a refused refresh token waits for another orso process to save the pair it just got.
	refusedGrace   = time.Second
	sessionExpired = "your GitHub session expired — sign in again"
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

// DefaultClientID is orso's GitHub App, for sign-in through the device flow. Not a secret: the
// device flow uses no client secret.
const DefaultClientID = "Iv23li4VaFpvRceC7Baa"

// DefaultAppSlug is orso's GitHub App's URL name; it defaults exactly when DefaultClientID does.
const DefaultAppSlug = "orso-integration"

// oldClientID is the OAuth App orso signed in with before its GitHub App (F3.1): with
// DefaultClientID, a session file with no client ID is this app's.
const oldClientID = "Ov23liUU4NzEYSAS8jY8"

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
	Notice          *string `json:"notice,omitempty"`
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
	unclear     bool // gh failed or timed out and no earlier login is known: neither in nor out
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
	notice  *string // Status.Notice while signed out; set by Open, cleared by sign-in

	cliMu sync.Mutex // held across a gh refresh so concurrent callers share one
	// Held across a token refresh so concurrent callers share one; never a.mu, so Status and
	// Identity don't wait on the network.
	refreshMu     sync.Mutex
	refreshFailAt time.Time // the last failed refresh and its error, under refreshMu
	refreshErr    error
	cli           *cliState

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

// Open loads a saved session from stateDir if there is one. A session issued to another app than
// cfg's is deleted (F3.1); one with no client ID gets cfg's written into it.
func Open(cfg Config, stateDir string) *Auth {
	a := &Auth{cfg: cfg, path: filepath.Join(stateDir, sessionFile), http: &http.Client{Timeout: 30 * time.Second}, cache: newGetCache(cfg.GetCacheTTL)}
	b, err := os.ReadFile(a.path)
	var s session
	if err != nil || json.Unmarshal(b, &s) != nil {
		return a
	}
	issuedTo := s.ClientID
	if issuedTo == "" {
		// Written before sessions named their app: under orso's app, by the old OAuth app.
		issuedTo = cfg.ClientID
		if cfg.ClientID == DefaultClientID {
			issuedTo = oldClientID
		}
	}
	if issuedTo != cfg.ClientID {
		log.Printf("orso: signed out of GitHub: the saved sign-in was for another app (%q, running %q)", issuedTo, cfg.ClientID)
		_ = os.Remove(a.path)
		if issuedTo == oldClientID && cfg.ClientID == DefaultClientID {
			a.notice = ptr("reauthRepoAccess") // F3.2
		}
		return a
	}
	if s.ClientID != cfg.ClientID {
		s.ClientID = cfg.ClientID
		// Best effort: unwritten, the next start stamps it again.
		if b, err := json.MarshalIndent(s, "", "  "); err == nil {
			_ = writePrivate(a.path, b)
		}
	}
	a.session = &s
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
	s, notice := a.session, a.notice
	a.mu.Unlock()
	if s != nil {
		u := s.User
		st := Status{Configured: true, DeviceFlow: deviceFlow, Source: ptr("oauth"), User: &u}
		if a.cfg.AppSlug != "" {
			st.ManageAccessURL = ptr(a.web() + "/apps/" + url.PathEscape(a.cfg.AppSlug) + "/installations/new")
		}
		return st
	}
	st := Status{DeviceFlow: deviceFlow, User: a.cliState().user, Notice: notice}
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
			state = cliState{unclear: true, expires: time.Now().Add(cliRetry)}
		}
	}
	a.cli = &state
	return state
}

// SignInUnclear reports that nobody is known to be signed in only because gh failed or timed out;
// it is asked again after cliRetry.
func (a *Auth) SignInUnclear() bool {
	return !a.HasToken() && a.cliState().unclear
}

func (a *Auth) dropCLI() {
	a.cache.clear() // it may hold what that login could read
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

// Token returns a usable session token, refreshing first when it expires within 5 minutes (F2).
// "" with nil error means no device-flow session. Errors follow F2.4 and F2.5.
func (a *Auth) Token() (string, error) {
	a.mu.Lock()
	s := a.session
	a.mu.Unlock()
	if !s.due() {
		return s.token(), nil
	}
	a.refreshMu.Lock()
	defer a.refreshMu.Unlock()
	// Another caller, or another orso process, may have refreshed it meanwhile (F2.2, F2.3).
	if s = a.reload(); !s.due() {
		return s.token(), nil
	}
	if time.Since(a.refreshFailAt) < refreshRetry {
		return failedOutcome(s, a.refreshErr)
	}
	return a.refresh(s)
}

func (s *session) token() string {
	if s == nil {
		return ""
	}
	return s.Token
}

// due: s expires within refreshWindow and can be refreshed (F2.1, F2.6).
func (s *session) due() bool {
	return s != nil && s.RefreshToken != "" && !s.ExpiresAt.IsZero() && time.Until(s.ExpiresAt) < refreshWindow
}

// reload is the session after adopting the session file's, if another orso process saved another token.
func (a *Auth) reload() *session {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.adoptFile()
	return a.session
}

// adoptFile takes the session file's session when it holds another token than this one. Signed
// out here, it stays signed out. a.mu must be held. shortcut: it doesn't check the file's client
// ID (Open does, on start), so another orso process on another app can hand over its session until
// the next restart; check it here if two apps ever share a projects folder.
func (a *Auth) adoptFile() {
	if a.session == nil {
		return
	}
	b, err := os.ReadFile(a.path)
	var s session
	if err == nil && json.Unmarshal(b, &s) == nil && s.Token != "" && s.Token != a.session.Token {
		a.session = &s
	}
}

// refresh trades s's refresh token for a new pair and saves it (F2.1). Under refreshMu.
func (a *Auth) refresh(s *session) (string, error) {
	clientID := s.ClientID
	if clientID == "" {
		clientID = a.cfg.ClientID
	}
	ctx, cancel := context.WithTimeout(context.Background(), refreshTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.web()+"/login/oauth/access_token", strings.NewReader(form([][2]string{
		{"client_id", clientID}, {"grant_type", "refresh_token"}, {"refresh_token", s.RefreshToken},
	})))
	if err != nil {
		return a.refreshFailed(s, err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", formType)
	req.Header.Set("User-Agent", "orso")
	asked := time.Now()
	res, err := a.http.Do(req)
	if err != nil {
		return a.refreshFailed(s, err)
	}
	var tok struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    uint64 `json:"expires_in"`
		Error        string `json:"error"`
	}
	err = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&tok)
	res.Body.Close()
	switch {
	case tok.Error == "bad_refresh_token": // F2.4: spent or expired, unless another orso process replaced it
		// That process may have spent it a moment ago and not saved its new pair yet.
		for deadline := time.Now().Add(refusedGrace); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
			if t := a.reload().token(); t != s.Token {
				return t, nil
			}
		}
		if a.SignOutIfToken(s.Token) {
			return "", platform.Unauth(sessionExpired)
		}
		return a.reload().token(), nil
	case err != nil || !success(res.StatusCode) || tok.AccessToken == "":
		return a.refreshFailed(s, fmt.Errorf("GitHub answered %s %s", statusText(res.StatusCode), tok.Error))
	}
	next := session{Token: tok.AccessToken, RefreshToken: tok.RefreshToken, ExpiresAt: expiresAt(asked, tok.ExpiresIn), ClientID: clientID, User: s.User}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.session == nil || a.session.Token != s.Token {
		return a.session.token(), nil // signed out or signed in again meanwhile
	}
	if b, err := json.MarshalIndent(next, "", "  "); err == nil {
		// A failed write still leaves the new pair in use here; the next start signs in again.
		_ = writePrivate(a.path, b)
	}
	a.session, a.refreshFailAt = &next, time.Time{}
	return next.Token, nil
}

// refreshFailed records that asking GitHub failed, for refreshRetry, and returns the outcome.
// Under refreshMu.
func (a *Auth) refreshFailed(s *session, err error) (string, error) {
	a.refreshFailAt, a.refreshErr = time.Now(), err
	return failedOutcome(s, err)
}

// failedOutcome: a refresh that failed for any reason but a refused refresh token never signs
// out. s's token serves until it expires (F2.5).
func failedOutcome(s *session, err error) (string, error) {
	if time.Now().Before(s.ExpiresAt) {
		return s.Token, nil
	}
	return "", unreachable(err)
}

// expiresAt is when a token GitHub issued at asked, valid for `in` seconds, expires; zero (never)
// for 0 or a time too large for a time.Duration.
func expiresAt(asked time.Time, in uint64) time.Time {
	if in > 0 && in < math.MaxInt64/uint64(time.Second) {
		return asked.Add(time.Duration(in) * time.Second)
	}
	return time.Time{}
}

func isExpired(err error) bool {
	var e *platform.Error
	return errors.As(err, &e) && e.Message == sessionExpired
}

// newerToken is the token to retry with after GitHub answered token with err: a 401 that left
// the session in place with another token (F2.4: another orso process refreshed it).
func (a *Auth) newerToken(token string, err error) (string, bool) {
	if !isExpired(err) {
		return "", false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.session == nil || a.session.Token == token {
		return "", false
	}
	return a.session.Token, true
}

// HasToken reports whether a device-flow session exists, without refreshing or any network call.
func (a *Auth) HasToken() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.session != nil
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
	t, err := a.Token()
	if t != "" {
		return GitAuthEnv(a.cfg.GitURL, t), nil
	}
	if a.cliState().user != nil { // also when the session just expired, as when signed out
		return GitCLIEnv(a.cfg.GitURL, a.cfg.GhPath), nil
	}
	if err != nil {
		return nil, err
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
		s := session{Token: *tok.AccessToken, RefreshToken: tok.RefreshToken, ExpiresAt: expiresAt(asked, tok.ExpiresIn), ClientID: clientID, User: user}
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
// A session file holding another token (another orso process refreshed it) is taken instead (F2.4).
func (a *Auth) SignOutIfToken(token string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.adoptFile()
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
	a.session, a.pending, a.notice = &s, nil, nil
	return true, nil
}

// writePrivate writes a 0600 file through a fresh temp file and a rename (src/fs.rs write_private).
func writePrivate(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return platform.FromIO(err)
	}
	// 0600 under a fresh name (O_EXCL, so never a symlink), so two orso processes never share one.
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return platform.FromIO(err)
	}
	tmp := f.Name()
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
	token, err := a.Token()
	if isExpired(err) {
		return nil, true, githubErr(sessionExpired).WithStatus(400) // Token cleared the session
	}
	if err != nil {
		return nil, false, err
	}
	if token == "" {
		return a.cliRepos()
	}
	repos, cleared, err := a.reposWith(token)
	if newer, ok := a.newerToken(token, err); ok {
		return a.reposWith(newer)
	}
	return repos, cleared, err
}

// reposWith is ReposChecked with token.
func (a *Auth) reposWith(token string) ([]RepoInfo, bool, error) {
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
		return cleared, githubErr(sessionExpired).WithStatus(400)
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
	// The names ValidateRepo takes: Connect has to accept the repository afterwards.
	if !validPart(name) || strings.HasSuffix(strings.ToLower(name), ".git") {
		return RepoInfo{}, platform.BadReq(fmt.Sprintf("not a GitHub repository name: %q", name))
	}
	status, out, err := a.apiRaw(http.MethodPost, "/user/repos", map[string]any{"name": name, "private": private, "auto_init": false})
	if err != nil {
		return RepoInfo{}, err
	}
	if !success(status) {
		return RepoInfo{}, createRefused(name, status, out)
	}
	var r apiRepo
	if json.Unmarshal(out, &r) != nil || r.FullName == "" {
		return RepoInfo{}, githubErr("unexpected response from GitHub")
	}
	return r.info(), nil
}

// createRefused is GitHub's refusal to create the repository name. Only the app's missing
// permission is create_not_allowed: a 403 is also how GitHub answers a rate limit.
func createRefused(name string, status int, body []byte) error {
	var v struct {
		Message string `json:"message"`
		Errors  []struct {
			Field   string `json:"field"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	_ = json.Unmarshal(body, &v)
	if status == http.StatusForbidden && v.Message == "Resource not accessible by integration" {
		return platform.Sandbox("orso needs your permission to create repositories.").WithReason("create_not_allowed")
	}
	msg := v.Message
	for _, e := range v.Errors {
		if status == http.StatusUnprocessableEntity && e.Field == "name" && strings.Contains(e.Message, "already exists") {
			return platform.Conflict("You already have a repository named " + name + ".").WithReason("name_taken")
		}
		msg += " " + e.Message
	}
	if msg = strings.TrimSpace(msg); msg == "" {
		msg = statusText(status)
	}
	err := githubErr("GitHub couldn't create the repository: " + firstRunes(msg, 300))
	if status == http.StatusUnprocessableEntity {
		return err.WithStatus(status) // asking again can't change it
	}
	return err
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
	token, err := a.Token()
	if err != nil {
		return err
	}
	if token == "" {
		return a.cachedCLIGet(path, v)
	}
	body, err := a.cachedGet(token, path)
	if newer, ok := a.newerToken(token, err); ok {
		body, err = a.cachedGet(newer, path)
	}
	if err != nil {
		return err
	}
	if json.Unmarshal(body, v) != nil {
		return githubErr("unexpected response from GitHub")
	}
	return nil
}

// cachedCLIGet is getJSON through `gh`: a body is reused while fresh (gh gives no validators to
// revalidate with), and concurrent identical calls share one request.
func (a *Auth) cachedCLIGet(path string, v any) error {
	url := a.api() + path
	key := cacheKey("", url)
	land := a.cache.flight(key)
	defer land()
	if l := a.cache.lookup(key); l.kind == fresh {
		return json.Unmarshal(l.body, v)
	}
	var body json.RawMessage
	if err := a.apiJSON(http.MethodGet, path, nil, &body); err != nil {
		return err
	}
	if json.Unmarshal(body, v) != nil {
		return githubErr("unexpected response from GitHub")
	}
	a.cache.store(key, url, body, "", "")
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
		return nil, platform.Unauth(sessionExpired)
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
	token, err := a.Token()
	if err != nil {
		return 0, nil, err
	}
	if token != "" {
		status, out, err := a.tokenRaw(token, method, path, body != nil, input)
		if newer, ok := a.newerToken(token, err); ok {
			return a.tokenRaw(newer, method, path, body != nil, input)
		}
		return status, out, err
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

// tokenRaw is apiRaw's REST call with token; input is the JSON body when hasBody.
func (a *Auth) tokenRaw(token, method, path string, hasBody bool, input []byte) (int, []byte, error) {
	req, err := http.NewRequest(method, a.api()+path, bytes.NewReader(input))
	if err != nil {
		return 0, nil, unreachable(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", githubJSON)
	if hasBody {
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
		return 0, nil, platform.Unauth(sessionExpired)
	}
	return res.StatusCode, out, nil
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
