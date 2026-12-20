package github

// Ports of the src/github/mod.rs unit tests that cover the ported code.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

// testCfg never runs the real gh nor reaches the real GitHub.
func testCfg() Config {
	c := DefaultConfig()
	c.GhPath = ""
	c.APIURL, c.WebURL = "http://127.0.0.1:1", "http://127.0.0.1:1"
	return c
}

func writeGh(t *testing.T, dir, body string) string {
	t.Helper()
	p := filepath.Join(dir, "gh")
	// Write a new file and rename it in: rewriting a running script in place is racy.
	tmp := p + ".new"
	if err := os.WriteFile(tmp, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, p); err != nil {
		t.Fatal(err)
	}
	return p
}

const okGh = `printf '%s' '{"login":"ada","id":42,"name":"Ada","avatar_url":"a"}'`

func ada() User {
	return User{Login: "ada", ID: 42, Name: ptr("Ada Lovelace"), AvatarURL: "https://a/x.png"}
}

func writeSession(t *testing.T, dir, token string) {
	b, _ := json.Marshal(session{Token: token, User: ada()})
	if err := os.WriteFile(filepath.Join(dir, sessionFile), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// statusAuth is signed in with token "tok" against the mock API at base.
func statusAuth(t *testing.T, base string) *Auth {
	dir := t.TempDir()
	writeSession(t, dir, "tok")
	cfg := testCfg()
	cfg.APIURL, cfg.WebURL = base, base
	return Open(cfg, dir)
}

func mockAPI(t *testing.T, h http.Handler) string {
	s := httptest.NewServer(h)
	// Cancel hung handlers first: Close waits for every request in flight.
	t.Cleanup(func() { s.CloseClientConnections(); s.Close() })
	return s.URL
}

func jsonReply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func errCode(t *testing.T, err error) *platform.Error {
	t.Helper()
	var e *platform.Error
	if !errors.As(err, &e) {
		t.Fatalf("want *platform.Error, got %v", err)
	}
	return e
}

func TestDraftPRCopyUsesChangeTitle(t *testing.T) {
	if PRTitle("Launch week") != "Launch week" ||
		PRBody("Launch week", "") != "Preview of change: Launch week" ||
		PRBody("Launch week", "  ") != "Preview of change: Launch week" ||
		PRBody("Launch week", " New hero copy and pricing table. ") != "New hero copy and pricing table." {
		t.Fatal("pr copy")
	}
}

func TestRepoNamesAreOwnerSlashName(t *testing.T) {
	for in, want := range map[string]string{"acme/site": "acme/site", "acme/.github": "acme/.github", " Acme-Co/site.docs_2 ": "Acme-Co/site.docs_2"} {
		if got, err := ValidateRepo(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "acme", "acme/", "/site", "a/b/c", "acme/..", "acme/si te", "-x/../y", "acme/site.git", "acme/.", "./site"} {
		if _, err := ValidateRepo(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func repoInfo(t *testing.T, raw string) RepoInfo {
	var r apiRepo
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		t.Fatal(err)
	}
	return r.info()
}

func TestRepoInfoExposesThePushTime(t *testing.T) {
	info := repoInfo(t, `{"full_name":"acme/site","private":false,"default_branch":"main","pushed_at":"2026-10-20T12:00:00Z"}`)
	b, _ := json.Marshal(info)
	if info.PushedAt == nil || *info.PushedAt != "2026-10-20T12:00:00Z" || !strings.Contains(string(b), `"pushedAt":"2026-10-20T12:00:00Z"`) {
		t.Fatal(string(b))
	}
}

func TestRepoInfoToleratesAMissingPushTime(t *testing.T) {
	if repoInfo(t, `{"full_name":"acme/site","private":false,"default_branch":"main"}`).PushedAt != nil {
		t.Fatal("want nil")
	}
}

func TestRepoInfoToleratesANullPushTime(t *testing.T) {
	if repoInfo(t, `{"full_name":"acme/site","private":false,"default_branch":"main","pushed_at":null}`).PushedAt != nil {
		t.Fatal("want nil")
	}
}

func TestFormBodiesArePercentEncoded(t *testing.T) {
	if got := form([][2]string{{"client_id", "Iv1.abc"}, {"scope", "repo read:user"}}); got != "client_id=Iv1.abc&scope=repo%20read%3Auser" {
		t.Fatal(got)
	}
}

func envGet(env []string, k string) (string, bool) {
	for _, kv := range env {
		if key, v, _ := strings.Cut(kv, "="); key == k {
			return v, true
		}
	}
	return "", false
}

func TestGitAuthEnvUsesAnExtraheaderAndDisablesPrompts(t *testing.T) {
	env := GitAuthEnv("https://github.com/", "tok")
	key := "http.https://github.com/.extraheader"
	for k, want := range map[string]string{
		"GIT_TERMINAL_PROMPT": "0", "GIT_ASKPASS": "", "GIT_CONFIG_COUNT": "3",
		"GIT_CONFIG_KEY_0": key, "GIT_CONFIG_VALUE_0": "", "GIT_CONFIG_KEY_1": key,
		// base64("x-access-token:tok")
		"GIT_CONFIG_VALUE_1": "AUTHORIZATION: basic eC1hY2Nlc3MtdG9rZW46dG9r",
		"GIT_CONFIG_KEY_2":   "credential.helper", "GIT_CONFIG_VALUE_2": "",
	} {
		if got, ok := envGet(env, k); !ok || got != want {
			t.Errorf("%s=%q want %q", k, got, want)
		}
	}
}

func TestIdentityPrefersTheProfileNameAndUsesTheNoreplyEmail(t *testing.T) {
	u := ada()
	if id := u.Identity(); id.Name != "Ada Lovelace" || id.Email != "42+ada@users.noreply.github.com" {
		t.Fatal(id)
	}
	u.Name = ptr("  ")
	if u.Identity().Name != "ada" {
		t.Fatal(u.Identity())
	}
}

func TestOpensWithoutASessionAndReportsUnconfigured(t *testing.T) {
	auth := Open(testCfg(), t.TempDir())
	st := auth.Status()
	if st.Configured || st.User != nil || auth.Identity() != OrsoIdentity() {
		t.Fatal(st)
	}
}

func TestGitCLIEnvAsksGhForCredentialsForTheHostOnly(t *testing.T) {
	env := GitCLIEnv("https://github.com/", "/opt/bin/gh")
	key := "credential.https://github.com.helper"
	for k, want := range map[string]string{
		"GIT_TERMINAL_PROMPT": "0", "GIT_CONFIG_COUNT": "2", "GIT_CONFIG_KEY_0": key,
		"GIT_CONFIG_VALUE_0": "", "GIT_CONFIG_KEY_1": key, "GIT_CONFIG_VALUE_1": "!/opt/bin/gh auth git-credential",
	} {
		if got, ok := envGet(env, k); !ok || got != want {
			t.Errorf("%s=%q want %q", k, got, want)
		}
	}
	if got, _ := envGet(GitCLIEnv("https://github.com", "/a b/gh"), "GIT_CONFIG_VALUE_1"); got != "!'/a b/gh' auth git-credential" {
		t.Fatal(got)
	}
}

func expire(a *Auth) {
	a.cliMu.Lock()
	a.cli.expires = time.Now()
	a.cliMu.Unlock()
}

func cliLeft(a *Auth) time.Duration {
	a.cliMu.Lock()
	defer a.cliMu.Unlock()
	return time.Until(a.cli.expires)
}

func TestATransientGhFailureKeepsTheLastLoginButALogoutClearsIt(t *testing.T) {
	dir := t.TempDir()
	cfg := testCfg()
	cfg.GhPath = writeGh(t, dir, okGh)
	cfg.GitGlobalConfig = filepath.Join(dir, "none")
	auth := Open(cfg, dir)
	if u := auth.Status().User; u == nil || u.Login != "ada" {
		t.Fatal("not signed in")
	}
	before := auth.Identity()

	// Network error, exit 1: still signed in, identity unchanged...
	writeGh(t, dir, "echo 'dial tcp: i/o timeout' >&2; exit 1")
	expire(auth)
	st := auth.Status()
	if st.User == nil || st.User.Login != "ada" || *st.Source != "cli" || auth.Identity() != before {
		t.Fatal(st)
	}
	// ...and it is retried soon, not after a minute.
	if cliLeft(auth) > cliStaleRetry {
		t.Fatal("stale retry")
	}

	// Exit 4: logged out.
	writeGh(t, dir, "echo 'To get started, run: gh auth login' >&2; exit 4")
	expire(auth)
	if auth.Status().User != nil || auth.Identity() != OrsoIdentity() || cliLeft(auth) > cliRetry {
		t.Fatal("still signed in")
	}
}

func TestAFailingGhWithoutAPreviousLoginIsSignedOutAndRecheckedSoon(t *testing.T) {
	dir := t.TempDir()
	cfg := testCfg()
	cfg.GhPath = writeGh(t, dir, "exit 1")
	auth := Open(cfg, dir)
	if auth.Status().User != nil || cliLeft(auth) > cliRetry {
		t.Fatal("want signed out, rechecked soon")
	}
}

func setPending(a *Auth, code string) {
	a.mu.Lock()
	a.pending = &pending{deviceCode: code, expiresAt: time.Now().Add(time.Minute), interval: 5}
	a.mu.Unlock()
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func TestCommitSessionRefusesAfterSignOutOrANewFlow(t *testing.T) {
	dir := t.TempDir()
	auth := Open(testCfg(), dir)
	file := filepath.Join(dir, sessionFile)
	s := session{Token: "tok", User: ada()}

	// Signed out while the poll was in flight.
	setPending(auth, "dc1")
	auth.SignOut()
	if ok, err := auth.commitSession("dc1", s); ok || err != nil || exists(file) || auth.Token() != "" {
		t.Fatal("committed after sign-out")
	}
	// A newer flow replaced the one being polled.
	setPending(auth, "dc2")
	if ok, _ := auth.commitSession("dc1", s); ok || exists(file) {
		t.Fatal("committed an old flow")
	}
	// Still the same flow: committed.
	if ok, err := auth.commitSession("dc2", s); !ok || err != nil || !exists(file) || auth.Token() != "tok" || auth.pending != nil {
		t.Fatal("not committed", err)
	}
	if fi, _ := os.Stat(file); fi.Mode().Perm() != 0o600 {
		t.Fatal(fi.Mode())
	}
}

func TestSignOutIfTokenOnlyClearsTheMatchingSession(t *testing.T) {
	dir := t.TempDir()
	auth := Open(testCfg(), dir)
	file := filepath.Join(dir, sessionFile)
	setPending(auth, "dc")
	if ok, _ := auth.commitSession("dc", session{Token: "new", User: ada()}); !ok {
		t.Fatal("commit")
	}
	if auth.SignOutIfToken("old") || auth.Token() != "new" || !exists(file) {
		t.Fatal("cleared the wrong session")
	}
	if !auth.SignOutIfToken("new") || auth.Token() != "" || exists(file) {
		t.Fatal("not cleared")
	}
}

func TestPollOutcomesSerializeToTheWebContract(t *testing.T) {
	u := ada()
	for o, want := range map[*PollOutcome]string{
		{Status: "pending"}:                             `{"status":"pending"}`,
		{Status: "slowDown", Interval: ptr[uint64](10)}: `{"status":"slowDown","interval":10}`,
		{Status: "signedIn", User: &u}:                  `{"status":"signedIn","user":{"login":"ada","id":42,"name":"Ada Lovelace","avatarUrl":"https://a/x.png"}}`,
		{Status: "expired"}:                             `{"status":"expired"}`,
		{Status: "denied"}:                              `{"status":"denied"}`,
	} {
		if b, _ := json.Marshal(o); string(b) != want {
			t.Errorf("%s want %s", b, want)
		}
	}
}

func TestFindPRReturnsExistingByHeadBeforeCreate(t *testing.T) {
	var creates atomic.Int32
	base := mockAPI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/acme/site/pulls" {
			http.NotFound(w, r)
			return
		}
		if r.Method == http.MethodPost {
			creates.Add(1)
			jsonReply(w, 201, map[string]any{"number": 99, "html_url": "https://github.com/acme/site/pull/99", "title": "new", "draft": true})
			return
		}
		jsonReply(w, 200, []any{map[string]any{"number": 7, "html_url": "https://github.com/acme/site/pull/7", "title": "Launch week", "draft": true}})
	}))
	found, err := statusAuth(t, base).FindPR("acme/site", "content/launch-week")
	if err != nil || found == nil || found.Number != 7 || found.HTMLURL != "https://github.com/acme/site/pull/7" || creates.Load() != 0 {
		t.Fatal(found, err)
	}
}

func TestFindPRCarriesThePRNodeID(t *testing.T) {
	base := mockAPI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		jsonReply(w, 200, []any{map[string]any{"number": 7, "node_id": "PR_abc", "html_url": "u", "title": "t", "draft": true}})
	}))
	pr, err := statusAuth(t, base).FindPR("acme/site", "content/launch-week")
	if err != nil || pr.NodeID != "PR_abc" {
		t.Fatal(pr, err)
	}
	// Internal: not part of any API payload.
	if b, _ := json.Marshal(pr); strings.Contains(string(b), "PR_abc") {
		t.Fatal(string(b))
	}
}

func TestGhHTTPStatusReadsGhErrorSuffix(t *testing.T) {
	if s, ok := ghHTTPStatus("gh: Not Found (HTTP 404)"); !ok || s != 404 {
		t.Fatal(s)
	}
	if _, ok := ghHTTPStatus("dial tcp: i/o timeout"); ok {
		t.Fatal("parsed a status")
	}
}

func TestPullsErrorsMapToDistinctAPIErrorCodes(t *testing.T) {
	for status, want := range map[int]string{401: "UNAUTH", 403: "SANDBOX", 422: "CONFLICT"} {
		base := mockAPI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			jsonReply(w, status, map[string]string{"message": "nope"})
		}))
		_, err := statusAuth(t, base).FindPR("acme/site", "content/x")
		e := errCode(t, err)
		if e.Code != want || (want == "SANDBOX" && !strings.Contains(e.Message, "push access")) {
			t.Errorf("status %d: %+v", status, e)
		}
	}
}

// cacheMock serves /repos/acme/site/pulls/1 with ETag "v1" (304 on a matching If-None-Match)
// after delay, counting hits and recording the If-None-Match values it saw.
func cacheMock(t *testing.T, delay time.Duration) (string, *atomic.Int32, func() []string) {
	var hits atomic.Int32
	var mu sync.Mutex
	var seen []string
	base := mockAPI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/site/pulls/1":
			hits.Add(1)
			time.Sleep(delay)
			if v := r.Header.Get("If-None-Match"); v != "" {
				mu.Lock()
				seen = append(seen, v)
				mu.Unlock()
				if v == `"v1"` {
					w.WriteHeader(http.StatusNotModified)
					return
				}
			}
			w.Header().Set("ETag", `"v1"`)
			jsonReply(w, 200, map[string]int{"n": 1})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/acme/site/issues/1/comments":
			jsonReply(w, 201, map[string]any{"id": 5, "user": map[string]string{"login": "ada"}, "created_at": "2026-01-01T00:00:00Z", "body": "hi", "html_url": "u"})
		default:
			http.NotFound(w, r)
		}
	}))
	return base, &hits, func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), seen...) }
}

const pull1 = "/repos/acme/site/pulls/1"

func TestGetCacheReusesAFreshResponseWithoutAsking(t *testing.T) {
	base, hits, _ := cacheMock(t, 0)
	auth := statusAuth(t, base)
	for range 2 {
		var v map[string]int
		if err := auth.getJSON(pull1, &v); err != nil || v["n"] != 1 {
			t.Fatal(v, err)
		}
	}
	if hits.Load() != 1 {
		t.Fatal(hits.Load())
	}
}

func TestGetCacheRevalidatesAStaleResponseAndReusesItOn304(t *testing.T) {
	base, hits, seen := cacheMock(t, 0)
	auth := statusAuth(t, base)
	auth.cache.setTTL(0)
	var first, second map[string]int
	if err := auth.getJSON(pull1, &first); err != nil {
		t.Fatal(err)
	}
	if err := auth.getJSON(pull1, &second); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) || hits.Load() != 2 || !reflect.DeepEqual(seen(), []string{`"v1"`}) {
		t.Fatal(first, second, hits.Load(), seen())
	}
}

func TestGetCacheSharesOneRequestBetweenConcurrentCalls(t *testing.T) {
	base, hits, _ := cacheMock(t, 150*time.Millisecond)
	auth := statusAuth(t, base)
	var wg sync.WaitGroup
	got := make([]map[string]int, 2)
	for i := range got {
		wg.Go(func() {
			if err := auth.getJSON(pull1, &got[i]); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if !reflect.DeepEqual(got[0], got[1]) || hits.Load() != 1 {
		t.Fatal(got, hits.Load())
	}
}

func TestGetCacheForgetsARepositoryAfterAWriteToIt(t *testing.T) {
	base, hits, seen := cacheMock(t, 0)
	auth := statusAuth(t, base)
	var v any
	if err := auth.getJSON(pull1, &v); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.AddComment("acme/site", 1, "hi"); err != nil {
		t.Fatal(err)
	}
	if err := auth.getJSON(pull1, &v); err != nil {
		t.Fatal(err)
	}
	// Dropped, not merely stale: the re-read is unconditional.
	if hits.Load() != 2 || len(seen()) != 0 {
		t.Fatal(hits.Load(), seen())
	}
}

func TestGetCacheNeverSharesResponsesBetweenTokens(t *testing.T) {
	base, hits, seen := cacheMock(t, 0)
	auth := statusAuth(t, base)
	for _, tok := range []string{"token-a", "token-b", "token-a"} {
		if _, err := auth.cachedGet(tok, pull1); err != nil {
			t.Fatal(err)
		}
	}
	if hits.Load() != 2 || len(seen()) != 0 {
		t.Fatal(hits.Load(), seen())
	}
}

func TestGetCacheKeepsNoFailedResponse(t *testing.T) {
	var hits atomic.Int32
	base := mockAPI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	auth := statusAuth(t, base)
	for range 2 {
		var v any
		if auth.getJSON("/repos/acme/site/pulls/2", &v) == nil {
			t.Fatal("want an error")
		}
	}
	if hits.Load() != 2 {
		t.Fatal(hits.Load())
	}
}

func TestHeadCheckReadsPastTheGetCache(t *testing.T) {
	var reads, posts atomic.Int32
	base := mockAPI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/acme/site/pulls/3":
			head := "h2"
			if reads.Add(1) == 1 {
				head = "h1" // the creator pushes right after the first read
			}
			jsonReply(w, 200, map[string]any{"number": 3, "html_url": "u", "title": "t", "head": map[string]string{"sha": head}})
		case "/repos/acme/site/pulls/3/reviews":
			posts.Add(1)
			jsonReply(w, 200, map[string]any{})
		default:
			http.NotFound(w, r)
		}
	}))
	auth := statusAuth(t, base)
	// A cached read still says h1 for the next 15 s.
	for range 2 {
		var p apiPull
		if err := auth.getJSON("/repos/acme/site/pulls/3", &p); err != nil || p.Head.SHA != "h1" {
			t.Fatal(p, err)
		}
	}
	if reads.Load() != 1 {
		t.Fatal(reads.Load())
	}
	e := errCode(t, auth.SubmitReview("acme/site", 3, "h1", Greenlight, ""))
	if e.Status != 409 || e.Reason != "head_moved" || reads.Load() != 2 || posts.Load() != 0 {
		t.Fatal(e, reads.Load(), posts.Load())
	}
}

func TestCanPushReadsPermissions(t *testing.T) {
	base := mockAPI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		repo := map[string]any{"full_name": strings.TrimPrefix(r.URL.Path, "/repos/"), "private": false, "default_branch": "main"}
		if r.URL.Path == "/repos/acme/site" {
			repo["permissions"] = map[string]bool{"push": true}
		}
		jsonReply(w, 200, repo)
	}))
	auth := statusAuth(t, base)
	if ok, err := auth.CanPush("acme/site"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if ok, err := auth.CanPush("acme/ro"); ok || err != nil {
		t.Fatal(ok, err)
	}
}

func TestMainHeadReadsTheGithubBranchTip(t *testing.T) {
	base := mockAPI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/acme/site/branches/main" {
			http.NotFound(w, r)
			return
		}
		jsonReply(w, 200, map[string]any{"name": "main", "commit": map[string]string{"sha": "abc"}})
	}))
	if sha, err := statusAuth(t, base).MainHead("acme/site", "main"); sha != "abc" || err != nil {
		t.Fatal(sha, err)
	}
}

// #532 F1.1: GitHub Apps ignore scope; custom OAuth apps need repo, and nothing more.
func TestDeviceSignInAsksForTheRepoScopeOnly(t *testing.T) {
	forms := make(chan map[string][]string, 1)
	base := mockAPI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		forms <- r.PostForm
		jsonReply(w, 200, obj{"device_code": "dc", "user_code": "ABCD-1234", "verification_uri": "https://github.com/login/device", "expires_in": 900, "interval": 5})
	}))
	if _, err := Open(oauthCfg(base), t.TempDir()).StartDevice(); err != nil {
		t.Fatal(err)
	}
	if got := <-forms; !reflect.DeepEqual(got["scope"], []string{"repo"}) || !reflect.DeepEqual(got["client_id"], []string{"cid"}) {
		t.Fatal(got)
	}
}

// deviceGithub approves the device flow at once with token (an access-token response's fields),
// and sends the time /user was asked on userAsked, when given.
func deviceGithub(t *testing.T, token obj, userAsked chan<- time.Time) string {
	return mockAPI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login/device/code":
			jsonReply(w, 200, obj{"device_code": "dc", "user_code": "ABCD-1234", "verification_uri": "https://github.com/login/device", "expires_in": 900, "interval": 5})
		case "/login/oauth/access_token":
			jsonReply(w, 200, token)
		case "/user":
			if userAsked != nil {
				userAsked <- time.Now()
			}
			w.Write([]byte(adaJSON))
		default:
			http.NotFound(w, r)
		}
	}))
}

// signInWith signs in through the device flow and returns the session file's JSON.
func signInWith(t *testing.T, token obj, userAsked chan<- time.Time) map[string]any {
	dir := t.TempDir()
	auth := Open(oauthCfg(deviceGithub(t, token, userAsked)), dir)
	if _, err := auth.StartDevice(); err != nil {
		t.Fatal(err)
	}
	if out, err := auth.PollDevice(); err != nil || out.Status != "signedIn" {
		t.Fatal(out, err)
	}
	file := filepath.Join(dir, sessionFile)
	if fi, err := os.Stat(file); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatal(fi, err)
	}
	b, _ := os.ReadFile(file)
	var saved map[string]any
	if err := json.Unmarshal(b, &saved); err != nil {
		t.Fatal(err)
	}
	return saved
}

// #532 F1.2: a GitHub App's token expires; the session keeps what refreshing it needs.
func TestSignInSavesTheRefreshTokenExpiryAndClientID(t *testing.T) {
	userAsked := make(chan time.Time, 1)
	before := time.Now()
	saved := signInWith(t, obj{"access_token": "ghu_x", "token_type": "bearer", "expires_in": 28800, "refresh_token": "ghr_x", "refresh_token_expires_in": 15897600}, userAsked)
	if saved["token"] != "ghu_x" || saved["refreshToken"] != "ghr_x" || saved["clientId"] != "cid" {
		t.Fatal(saved)
	}
	s, _ := saved["expiresAt"].(string)
	at, err := time.Parse(time.RFC3339Nano, s)
	// Counted from GitHub's answer, not after the profile fetch that follows it (up to 30 s).
	if err != nil || at.Before(before.Add(8*time.Hour)) || at.After((<-userAsked).Add(8*time.Hour)) {
		t.Fatal(saved["expiresAt"], err)
	}
}

// An OAuth App's token never expires: nothing to refresh, so no expiry or refresh token is saved.
func TestSignInWithANonExpiringTokenSavesNoExpiry(t *testing.T) {
	saved := signInWith(t, obj{"access_token": "gho_x", "token_type": "bearer"}, nil)
	if _, ok := saved["expiresAt"]; ok || saved["refreshToken"] != nil || saved["token"] != "gho_x" || saved["clientId"] != "cid" {
		t.Fatal(saved)
	}
}

// installationsGithub: 101 installations (two pages). Installation 1 has 150 repositories (two
// pages), installation 101 has two, the rest none. /user/repos would also list every public
// repository the user can read, so it must not be asked.
func installationsGithub(t *testing.T) string {
	repo := func(name string, pushed any) obj {
		return obj{"full_name": name, "private": true, "default_branch": "main", "permissions": obj{"push": true}, "pushed_at": pushed}
	}
	authed := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer ghu_x" {
				jsonReply(w, 401, obj{"message": "Bad credentials"})
				return
			}
			h(w, r)
		}
	}
	return routes(t, map[string]http.HandlerFunc{
		"GET /user/installations": authed(func(w http.ResponseWriter, r *http.Request) {
			jsonReply(w, 200, obj{"total_count": 101, "installations": paged(r, 101, func(i int) obj { return obj{"id": i + 1} })})
		}),
		"GET /user/installations/{id}/repositories": authed(func(w http.ResponseWriter, r *http.Request) {
			switch r.PathValue("id") {
			case "1":
				// acme/r0 … acme/r149, pushed on 2026-01-01 plus i hours.
				jsonReply(w, 200, obj{"total_count": 150, "repositories": paged(r, 150, func(i int) obj {
					return repo(fmt.Sprintf("acme/r%d", i), time.Date(2026, 1, 1, i, 0, 0, 0, time.UTC).Format(time.RFC3339))
				})})
			case "101":
				jsonReply(w, 200, obj{"total_count": 2, "repositories": arr{repo("ada/never-pushed", nil), repo("ada/newest", "2026-12-01T00:00:00Z")}})
			default:
				jsonReply(w, 200, obj{"total_count": 0, "repositories": arr{}})
			}
		}),
		"GET /user/repos": func(w http.ResponseWriter, r *http.Request) {
			t.Error("asked /user/repos with an app token")
			jsonReply(w, 200, arr{})
		},
	})
}

// #532 F1.3: signed in with orso's app (a ghu_ token), the list is what its installations reach.
func TestAnAppTokenListsTheInstallationsRepositoriesNewestPushFirst(t *testing.T) {
	dir := t.TempDir()
	writeSession(t, dir, "ghu_x")
	cfg := testCfg()
	cfg.APIURL = installationsGithub(t)
	repos, cleared, err := Open(cfg, dir).ReposChecked()
	if err != nil || cleared {
		t.Fatal(err, cleared)
	}
	if len(repos) != 152 {
		t.Fatal(len(repos))
	}
	// Both pages of installations, both pages of repositories; the newest push first and the one never pushed last.
	if repos[0].FullName != "ada/newest" || repos[1].FullName != "acme/r149" || repos[150].FullName != "acme/r0" || repos[151].FullName != "ada/never-pushed" {
		t.Fatal(repos[0], repos[1], repos[150], repos[151])
	}
	if !repos[0].CanPush || !repos[0].Private || repos[0].DefaultBranch != "main" {
		t.Fatal(repos[0])
	}
	for i := 1; i < 151; i++ {
		if *repos[i].PushedAt > *repos[i-1].PushedAt {
			t.Fatal("not newest first at", i, repos[i-1], repos[i])
		}
	}
}

// Any other token (a custom OAuth App's) still lists /user/repos.
func TestAnOAuthTokenStillListsUserRepos(t *testing.T) {
	dir := t.TempDir()
	writeSession(t, dir, "gho_x")
	cfg := testCfg()
	cfg.APIURL = routes(t, map[string]http.HandlerFunc{
		"GET /user/repos": func(w http.ResponseWriter, r *http.Request) {
			if r.URL.RawQuery != "per_page=100&sort=pushed" || r.Header.Get("Authorization") != "Bearer gho_x" {
				t.Error(r.URL.RawQuery, r.Header.Get("Authorization"))
			}
			w.Write([]byte(reposJSON))
		},
		"GET /user/installations": func(w http.ResponseWriter, r *http.Request) {
			t.Error("asked /user/installations with an OAuth token")
			jsonReply(w, 200, obj{"total_count": 0, "installations": arr{}})
		},
	})
	repos, _, err := Open(cfg, dir).ReposChecked()
	want := []RepoInfo{{FullName: "acme/site", Private: true, DefaultBranch: "main", CanPush: true, PushedAt: ptr("2026-10-20T12:00:00Z")}}
	if err != nil || !reflect.DeepEqual(repos, want) {
		t.Fatal(jsonOf(repos), err)
	}
}

// One installation GitHub won't list (suspended, or an org enforcing SAML without an active
// session) is left out; the other installations' repositories still show.
func TestAnInstallationGitHubRefusesIsLeftOut(t *testing.T) {
	dir := t.TempDir()
	writeSession(t, dir, "ghu_x")
	cfg := testCfg()
	cfg.APIURL = routes(t, map[string]http.HandlerFunc{
		"GET /user/installations":                ok(obj{"total_count": 3, "installations": arr{obj{"id": 1}, obj{"id": 2}, obj{"id": 3}}}),
		"GET /user/installations/1/repositories": reply(403, obj{"message": "Resource protected by organization SAML enforcement."}),
		"GET /user/installations/2/repositories": reply(404, obj{"message": "Not Found"}),
		"GET /user/installations/3/repositories": ok(obj{"total_count": 1, "repositories": arr{obj{"full_name": "ada/site", "default_branch": "main"}}}),
	})
	repos, cleared, err := Open(cfg, dir).ReposChecked()
	if err != nil || cleared || len(repos) != 1 || repos[0].FullName != "ada/site" {
		t.Fatal(jsonOf(repos), cleared, err)
	}
}

// An expires_in too large for a time.Duration reads as never expiring, not as a time in the past.
func TestSignInWithAnAbsurdExpirySavesNoExpiry(t *testing.T) {
	saved := signInWith(t, obj{"access_token": "ghu_x", "token_type": "bearer", "expires_in": uint64(1) << 62, "refresh_token": "ghr_x"}, nil)
	if _, ok := saved["expiresAt"]; ok || saved["refreshToken"] != "ghr_x" {
		t.Fatal(saved)
	}
}
