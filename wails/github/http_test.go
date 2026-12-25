package github

// Ports of tests/github/github.rs, for the /api/github/* routes this package owns. Project
// creation and clone belong to the projects port: a fake IdentityApplier stands in for the
// projects whose git identity follows the sign-in.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// fakeProjects records the identity the projects were last given.
type fakeProjects struct {
	mu      sync.Mutex
	current Identity
}

func (f *fakeProjects) ApplyIdentity(id Identity) bool {
	f.mu.Lock()
	f.current = id
	f.mu.Unlock()
	return true
}
func (f *fakeProjects) name() string { f.mu.Lock(); defer f.mu.Unlock(); return f.current.Name }

type app struct {
	mux      *http.ServeMux
	projects *fakeProjects
}

func newApp(auth *Auth) app {
	a := app{http.NewServeMux(), &fakeProjects{current: OrsoIdentity()}}
	auth.NoteApplied(OrsoIdentity())
	Register(a.mux, auth, a.projects)
	return a
}

func (a app) call(t *testing.T, method, uri string) (int, map[string]any) {
	t.Helper()
	w := httptest.NewRecorder()
	a.mux.ServeHTTP(w, httptest.NewRequest(method, uri, nil))
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	return w.Code, body
}

// fakeGithub is the device flow, /user and /user/repos (401 when reposUnauthorized).
func fakeGithub(t *testing.T, reposUnauthorized bool) string {
	var polls atomic.Int32
	return mockAPI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		switch r.URL.Path {
		case "/login/device/code":
			if r.PostForm.Get("client_id") != "cid" {
				t.Errorf("client_id %q", r.PostForm.Get("client_id"))
			}
			jsonReply(w, 200, map[string]any{"device_code": "dev123", "user_code": "ABCD-1234", "verification_uri": "https://github.com/login/device", "expires_in": 900, "interval": 5})
		case "/login/oauth/access_token":
			if r.PostForm.Get("device_code") != "dev123" {
				t.Errorf("device_code %q", r.PostForm.Get("device_code"))
			}
			if polls.Add(1) == 1 {
				jsonReply(w, 200, map[string]string{"error": "authorization_pending"})
			} else {
				jsonReply(w, 200, map[string]string{"access_token": "tok", "token_type": "bearer"})
			}
		case "/user":
			if r.Header.Get("Authorization") != "Bearer tok" {
				jsonReply(w, 401, map[string]string{"message": "Bad credentials"})
				return
			}
			jsonReply(w, 200, map[string]any{"login": "ada", "id": 42, "name": "Ada Lovelace", "avatar_url": "https://avatars.example/ada.png"})
		case "/user/repos":
			if reposUnauthorized {
				jsonReply(w, 401, map[string]string{"message": "Bad credentials"})
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(reposJSON))
		default:
			http.NotFound(w, r)
		}
	}))
}

const adaJSON = `{"login":"ada","id":42,"name":"Ada Lovelace","avatar_url":"https://avatars.example/ada.png"}`
const reposJSON = `[{"full_name":"acme/site","private":true,"default_branch":"main","permissions":{"push":true},"pushed_at":"2026-10-20T12:00:00Z"}]`
const wantRepos = `[{"canPush":true,"defaultBranch":"main","fullName":"acme/site","private":true,"pushedAt":"2026-10-20T12:00:00Z"}]`

// fakeGh is a gh in dir; loggedIn == false behaves like a logged-out gh (exit 4).
func fakeGh(t *testing.T, dir string, loggedIn bool) string {
	os.MkdirAll(dir, 0o755)
	if !loggedIn {
		return writeGh(t, dir, "echo 'To get started with GitHub CLI, please run:  gh auth login' >&2\nexit 4")
	}
	return writeGh(t, dir, `echo "$@" >> "$0.calls"
case "$1 $2" in
  "api user") printf '%s' '`+adaJSON+`' ;;
  "api /user/repos?per_page=100&sort=pushed") printf '%s' '`+reposJSON+`' ;;
  "auth git-credential") cat >/dev/null; printf 'username=x-access-token\npassword=tok\n' ;;
  *) echo "unexpected: $*" >&2; exit 2 ;;
esac`)
}

func oauthCfg(base string) Config {
	c := testCfg()
	c.ClientID, c.APIURL, c.WebURL = "cid", base, base
	c.GhPath = "/nonexistent/orso-test/gh"
	c.GetCacheTTL = 0
	return c
}

func cliCfg(t *testing.T, gh string) Config {
	c := testCfg()
	c.GhPath = gh
	c.GitGlobalConfig = filepath.Join(t.TempDir(), "no-such-gitconfig")
	return c
}

func jsonOf(v any) string { b, _ := json.Marshal(v); return string(b) }

func signIn(t *testing.T, a app) {
	a.call(t, "POST", "/api/github/device")
	a.call(t, "POST", "/api/github/device/poll")
	if _, body := a.call(t, "POST", "/api/github/device/poll"); body["status"] != "signedIn" {
		t.Fatal(body)
	}
}

// sign_in_open_repo_and_author_commits, without the clone and project steps (projects port).
func TestSignInListReposAndAuthorCommits(t *testing.T) {
	state := t.TempDir()
	base := fakeGithub(t, false)
	a := newApp(Open(oauthCfg(base), state))

	_, body := a.call(t, "GET", "/api/github/status")
	if jsonOf(body) != `{"configured":true,"deviceFlow":true,"source":null,"user":null}` {
		t.Fatal(body)
	}
	s, body := a.call(t, "POST", "/api/github/device")
	if s != 200 || body["userCode"] != "ABCD-1234" || body["interval"] != 5.0 {
		t.Fatal(s, body)
	}
	if _, body = a.call(t, "POST", "/api/github/device/poll"); jsonOf(body) != `{"status":"pending"}` {
		t.Fatal(body)
	}
	_, body = a.call(t, "POST", "/api/github/device/poll")
	user, _ := body["user"].(map[string]any)
	if body["status"] != "signedIn" || user["login"] != "ada" || user["avatarUrl"] != "https://avatars.example/ada.png" {
		t.Fatal(body)
	}
	if a.projects.name() != "Ada Lovelace" {
		t.Fatal("projects not authored as the user:", a.projects.name())
	}
	file := filepath.Join(state, sessionFile)
	if fi, err := os.Stat(file); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatal(fi, err)
	}
	if _, body = a.call(t, "GET", "/api/github/repos"); jsonOf(body["repos"]) != wantRepos {
		t.Fatal(body)
	}
	if b, _ := os.ReadFile(file); bytes.Contains(b, []byte("x-access-token")) {
		t.Fatal("unexpected session content")
	}

	// The session survives a daemon restart.
	again := newApp(Open(oauthCfg(base), state))
	if _, body = again.call(t, "GET", "/api/github/status"); body["source"] != "oauth" || body["user"].(map[string]any)["login"] != "ada" {
		t.Fatal(body)
	}
	if s, _ := again.call(t, "POST", "/api/github/signout"); s != 200 {
		t.Fatal(s)
	}
	if _, body = again.call(t, "GET", "/api/github/status"); body["user"] != nil || exists(file) || again.projects.name() != "orso" {
		t.Fatal(body, again.projects.name())
	}
}

// F1.4, F1.5 and F1.6 wiring: the repository-access link is offered only for a device-flow
// session with an app slug, and points at the app's installation page on the web host.
func TestStatusLinksToRepositoryAccessOnlyForADeviceFlowSessionWithASlug(t *testing.T) {
	base := fakeGithub(t, false)
	cfg := oauthCfg(base)
	cfg.AppSlug = "projectorso"
	state := t.TempDir()
	a := newApp(Open(cfg, state))
	if _, body := a.call(t, "GET", "/api/github/status"); body["manageAccessUrl"] != nil {
		t.Fatal("signed out:", body)
	}
	signIn(t, a)
	// The same session on a daemon whose web host differs from its API host: the link uses the web host.
	cfg.WebURL = "https://web.example/"
	again := newApp(Open(cfg, state))
	if _, body := again.call(t, "GET", "/api/github/status"); body["manageAccessUrl"] != "https://web.example/apps/projectorso/installations/new" {
		t.Fatal(body)
	}

	// No slug (a custom app): no link.
	noSlug := newApp(Open(oauthCfg(fakeGithub(t, false)), t.TempDir()))
	signIn(t, noSlug)
	if _, body := noSlug.call(t, "GET", "/api/github/status"); body["source"] != "oauth" || body["manageAccessUrl"] != nil {
		t.Fatal(body)
	}

	// A gh login isn't orso's app: no link, even with a slug.
	cli := cliCfg(t, fakeGh(t, t.TempDir(), true))
	cli.AppSlug = "projectorso"
	if body := Open(cli, t.TempDir()).Status(); body.Source == nil || *body.Source != "cli" || body.ManageAccessURL != nil {
		t.Fatal(body)
	}
}

// #535 F3.2 wiring: the notice reaches the web UI as "notice" in GET /api/github/status.
func TestStatusSaysWhyTheOldAppsSessionWasDropped(t *testing.T) {
	for _, c := range []struct {
		clientID string
		want     string
	}{{DefaultClientID, `{"configured":true,"deviceFlow":true,"notice":"reauthRepoAccess","source":null,"user":null}`}, {"cid", `{"configured":true,"deviceFlow":true,"source":null,"user":null}`}} {
		state := t.TempDir()
		writeSessionFor(t, state, oldClientID)
		cfg := oauthCfg(fakeGithub(t, false))
		cfg.ClientID = c.clientID
		if _, body := newApp(Open(cfg, state)).call(t, "GET", "/api/github/status"); jsonOf(body) != c.want {
			t.Fatal(c.clientID, jsonOf(body))
		}
	}
}

// device_sign_in_goes_to_the_web_host_not_the_api_host
func TestDeviceSignInGoesToTheWebHostNotTheAPIHost(t *testing.T) {
	cfg := oauthCfg(fakeGithub(t, false))
	cfg.APIURL = "http://127.0.0.1:9" // nothing listens: a sign-in request sent here fails
	a := newApp(Open(cfg, t.TempDir()))
	if s, body := a.call(t, "POST", "/api/github/device"); s != 200 || body["userCode"] != "ABCD-1234" {
		t.Fatal(s, body)
	}
	if s, body := a.call(t, "POST", "/api/github/device/poll"); s != 200 || jsonOf(body) != `{"status":"pending"}` {
		t.Fatal(s, body)
	}
}

func TestSignInIsUnavailableWithoutAClientID(t *testing.T) {
	cfg := DefaultConfig()
	cfg.GhPath = "" // the Rust test assumes no gh on the machine; never run the real one
	a := newApp(Open(cfg, t.TempDir()))
	if _, body := a.call(t, "GET", "/api/github/status"); jsonOf(body) != `{"configured":false,"deviceFlow":false,"source":null,"user":null}` {
		t.Fatal(body)
	}
	s, body := a.call(t, "POST", "/api/github/device")
	if s != 400 || body["error"].(map[string]any)["code"] != "GITHUB_ERR" {
		t.Fatal(s, body)
	}
}

func TestExpiredTokenSignsOutOnRepos(t *testing.T) {
	state := t.TempDir()
	a := newApp(Open(oauthCfg(fakeGithub(t, true)), state))
	signIn(t, a)
	if a.projects.name() != "Ada Lovelace" {
		t.Fatal(a.projects.name())
	}
	s, body := a.call(t, "GET", "/api/github/repos")
	if s != 400 || body["error"].(map[string]any)["code"] != "GITHUB_ERR" {
		t.Fatal(s, body)
	}
	if _, body = a.call(t, "GET", "/api/github/status"); body["user"] != nil || exists(filepath.Join(state, sessionFile)) || a.projects.name() != "orso" {
		t.Fatal(body, a.projects.name())
	}
}

// cli_login_signs_in_lists_repos_and_clones_without_storing_a_token, without the clone.
func TestCLILoginSignsInAndListsReposWithoutStoringAToken(t *testing.T) {
	tmp, state := t.TempDir(), t.TempDir()
	cfg := cliCfg(t, fakeGh(t, filepath.Join(tmp, "bin"), true))
	cfg.GitGlobalConfig = filepath.Join(tmp, "gitconfig")
	os.WriteFile(cfg.GitGlobalConfig, []byte("[user]\n\tname = Ada Global\n\temail = ada@example.com\n"), 0o644)
	a := newApp(Open(cfg, state))

	_, body := a.call(t, "GET", "/api/github/status")
	if jsonOf(body) != `{"configured":true,"deviceFlow":false,"source":"cli","user":{"avatarUrl":"https://avatars.example/ada.png","id":42,"login":"ada","name":"Ada Lovelace"}}` {
		t.Fatal(jsonOf(body))
	}
	if _, body = a.call(t, "GET", "/api/github/repos"); jsonOf(body["repos"]) != wantRepos {
		t.Fatal(body)
	}
	// Authored as the machine's own git identity.
	if a.projects.current != (Identity{"Ada Global", "ada@example.com"}) {
		t.Fatal(a.projects.current)
	}
	if exists(filepath.Join(state, sessionFile)) {
		t.Fatal("a session was stored")
	}
}

func TestCLIIdentityFallsBackToTheNoreplyAddressWithoutAGlobalGitIdentity(t *testing.T) {
	tmp := t.TempDir()
	cfg := cliCfg(t, fakeGh(t, filepath.Join(tmp, "bin"), true))
	cfg.GitGlobalConfig = filepath.Join(tmp, "gitconfig")
	os.WriteFile(cfg.GitGlobalConfig, nil, 0o644)
	if id := Open(cfg, t.TempDir()).Identity(); id != (Identity{"Ada Lovelace", "42+ada@users.noreply.github.com"}) {
		t.Fatal(id)
	}
}

func TestLoggedOutCLIIsNotSignedIn(t *testing.T) {
	a := newApp(Open(cliCfg(t, fakeGh(t, filepath.Join(t.TempDir(), "bin"), false)), t.TempDir()))
	if _, body := a.call(t, "GET", "/api/github/status"); jsonOf(body) != `{"configured":false,"deviceFlow":false,"source":null,"user":null}` {
		t.Fatal(body)
	}
	s, body := a.call(t, "GET", "/api/github/repos")
	if s != 400 || body["error"].(map[string]any)["code"] != "GITHUB_ERR" {
		t.Fatal(s, body)
	}
}

func TestCLIStatusIsCachedBetweenCalls(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "bin")
	a := newApp(Open(cliCfg(t, fakeGh(t, bin, true)), t.TempDir()))
	for range 3 {
		a.call(t, "GET", "/api/github/status")
	}
	calls, _ := os.ReadFile(filepath.Join(bin, "gh.calls"))
	if n := strings.Count(string(calls), "api user\n"); n != 1 {
		t.Fatalf("%d calls:\n%s", n, calls)
	}
}

func TestGhNotLoggedInErrorOnReposIsA400AndDropsTheCache(t *testing.T) {
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "bin")
	a := newApp(Open(cliCfg(t, fakeGh(t, bin, true)), t.TempDir()))
	if _, body := a.call(t, "GET", "/api/github/status"); body["source"] != "cli" {
		t.Fatal(body)
	}
	fakeGh(t, bin, false) // gh gets logged out behind our back
	s, body := a.call(t, "GET", "/api/github/repos")
	if s != 400 || !strings.Contains(body["error"].(map[string]any)["message"].(string), "gh auth login") {
		t.Fatal(s, body)
	}
	if _, body = a.call(t, "GET", "/api/github/status"); body["user"] != nil {
		t.Fatal(body)
	}
}

func TestOAuthSessionTakesPriorityOverTheCLI(t *testing.T) {
	cfg := oauthCfg(fakeGithub(t, false))
	cfg.GhPath = fakeGh(t, filepath.Join(t.TempDir(), "bin"), true)
	cfg.GitGlobalConfig = filepath.Join(t.TempDir(), "none")
	a := newApp(Open(cfg, t.TempDir()))
	if _, body := a.call(t, "GET", "/api/github/status"); body["source"] != "cli" {
		t.Fatal(body)
	}
	signIn(t, a)
	if _, body := a.call(t, "GET", "/api/github/status"); body["source"] != "oauth" || body["deviceFlow"] != true {
		t.Fatal(body)
	}
	// Signing out drops the oauth session; the CLI login is still there.
	a.call(t, "POST", "/api/github/signout")
	if _, body := a.call(t, "GET", "/api/github/status"); body["source"] != "cli" || body["user"].(map[string]any)["login"] != "ada" {
		t.Fatal(body)
	}
}

func TestStatusAppliesTheCLIIdentityToExistingProjects(t *testing.T) {
	tmp := t.TempDir()
	cfg := cliCfg(t, fakeGh(t, filepath.Join(tmp, "bin"), true))
	cfg.GitGlobalConfig = filepath.Join(tmp, "gitconfig")
	os.WriteFile(cfg.GitGlobalConfig, nil, 0o644)
	// The projects carry the orso identity (made while gh was missing), then gh appears.
	a := newApp(Open(cfg, t.TempDir()))
	if a.projects.name() != "orso" {
		t.Fatal(a.projects.name())
	}
	a.call(t, "GET", "/api/github/status")
	if a.projects.name() != "Ada Lovelace" {
		t.Fatal(a.projects.name())
	}
}

func (a app) post(t *testing.T, uri, body string) (int, map[string]any) {
	t.Helper()
	w := httptest.NewRecorder()
	a.mux.ServeHTTP(w, httptest.NewRequest("POST", uri, strings.NewReader(body)))
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

// createApp answers POST /user/repos with status and body, and records what was sent.
func createApp(t *testing.T, status int, body string) (app, *[]map[string]any) {
	sent := &[]map[string]any{}
	base := mockAPI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/user/repos" {
			http.NotFound(w, r)
			return
		}
		var got map[string]any
		_ = json.NewDecoder(r.Body).Decode(&got)
		*sent = append(*sent, got)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	return newApp(statusAuth(t, base)), sent
}

// F1.4: the repository is empty (auto_init false), under the account, and private as asked.
func TestCreateRepoMakesAnEmptyRepoUnderTheAccount(t *testing.T) {
	a, sent := createApp(t, 201, `{"full_name":"ada/site","private":true,"default_branch":"main","permissions":{"push":true}}`)
	status, body := a.post(t, "/api/github/repos", `{"name":"site","private":true}`)
	if status != http.StatusCreated || jsonOf(body) != `{"canPush":true,"defaultBranch":"main","fullName":"ada/site","private":true,"pushedAt":null}` {
		t.Fatal(status, body)
	}
	a.post(t, "/api/github/repos", `{"name":"site","private":false}`)
	if jsonOf(*sent) != `[{"auto_init":false,"name":"site","private":true},{"auto_init":false,"name":"site","private":false}]` {
		t.Fatal(jsonOf(*sent))
	}
}

// F1.2: a name GitHub (or Connect, afterwards) wouldn't take is refused before any request. So is
// a body that doesn't say private, which would otherwise make the site public.
func TestCreateRepoRefusesABadRequestWithoutCallingGitHub(t *testing.T) {
	a, sent := createApp(t, 201, `{}`)
	for _, body := range []string{
		`{"name":"../x","private":true}`, `{"name":"my site","private":true}`, `{"name":"site.git","private":true}`,
		`{"name":"","private":true}`, `{"private":true}`, `{"name":"site"}`, `nope`,
	} {
		if status, out := a.post(t, "/api/github/repos", body); status != http.StatusBadRequest {
			t.Error(body, status, out)
		}
	}
	if len(*sent) != 0 {
		t.Fatal("GitHub was called", *sent)
	}
}

// F1.5, F1.6: the two refusals the dialog explains get a reason; every other one is GITHUB_ERR
// with GitHub's own message.
func TestCreateRepoRefusals(t *testing.T) {
	for _, c := range []struct {
		name, body, code, reason, message string
		github, want                      int
	}{
		{
			name: "name taken", github: 422, want: 409, code: "CONFLICT", reason: "name_taken", message: "site",
			body: `{"message":"Repository creation failed.","errors":[{"resource":"Repository","code":"custom","field":"name","message":"name already exists on this account"}]}`,
		},
		{
			name: "another 422", github: 422, want: 422, code: "GITHUB_ERR", message: "name is reserved",
			body: `{"message":"Repository creation failed.","errors":[{"resource":"Repository","code":"custom","field":"name","message":"name is reserved"}]}`,
		},
		{
			name: "app not approved or not installed", github: 403, want: 403, code: "SANDBOX", reason: "create_not_allowed", message: "permission",
			body: `{"message":"Resource not accessible by integration"}`,
		},
		{
			name: "rate limit", github: 403, want: 502, code: "GITHUB_ERR", message: "API rate limit exceeded",
			body: `{"message":"API rate limit exceeded for user ID 42."}`,
		},
		{name: "session ended", github: 401, want: 401, code: "UNAUTH", message: "sign in again", body: `{"message":"Bad credentials"}`},
		{name: "no JSON", github: 500, want: 502, code: "GITHUB_ERR", message: "500", body: `<html>`},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, _ := createApp(t, c.github, c.body)
			status, body := a.post(t, "/api/github/repos", `{"name":"site","private":true}`)
			e, _ := body["error"].(map[string]any)
			reason, _ := e["reason"].(string)
			message, _ := e["message"].(string)
			if status != c.want || e["code"] != c.code || reason != c.reason || !strings.Contains(message, c.message) {
				t.Fatal(status, body)
			}
		})
	}
}

func TestCreateRepoSignedOutAsksForSignIn(t *testing.T) {
	status, body := newApp(Open(testCfg(), t.TempDir())).post(t, "/api/github/repos", `{"name":"site","private":true}`)
	e, _ := body["error"].(map[string]any)
	if status != http.StatusBadRequest || e["reason"] != "github_sign_in" {
		t.Fatal(status, body)
	}
}
