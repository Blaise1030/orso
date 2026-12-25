package github

// Ports of the src/github/mod.rs unit tests for the pull request, review, deploy and
// assets-branch client (pulls.go).

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// routes serves a ServeMux of pattern → handler as a mock GitHub API.
func routes(t *testing.T, rs map[string]http.HandlerFunc) string {
	mux := http.NewServeMux()
	for p, h := range rs {
		mux.HandleFunc(p, h)
	}
	return mockAPI(t, mux)
}

func reply(status int, v any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { jsonReply(w, status, v) }
}

func ok(v any) http.HandlerFunc { return reply(200, v) }

type obj = map[string]any
type arr = []any

func decodeBody(t *testing.T, r *http.Request) obj {
	var v obj
	if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
		t.Error(err)
	}
	return v
}

// recorder keeps request bodies.
type recorder struct {
	mu     sync.Mutex
	bodies []obj
}

func (rc *recorder) add(b obj) { rc.mu.Lock(); rc.bodies = append(rc.bodies, b); rc.mu.Unlock() }
func (rc *recorder) all() []obj {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	return append([]obj(nil), rc.bodies...)
}

func jsonEq(t *testing.T, got any, want string) {
	t.Helper()
	g, _ := json.Marshal(got)
	var a, b any
	_ = json.Unmarshal(g, &a)
	if err := json.Unmarshal([]byte(want), &b); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("got %s\nwant %s", g, want)
	}
}

// ghWithAPI is a logged-in fake gh: `api user` answers Ada; other calls log their args to
// gh.calls, their stdin to gh.stdin, and run rest.
func ghWithAPI(t *testing.T, dir, rest string) *Auth {
	cfg := testCfg()
	cfg.GitGlobalConfig = filepath.Join(dir, "none")
	cfg.GhPath = writeGh(t, dir, `if [ "$1 $2" = "api user" ]; then `+okGh+`; exit 0; fi
echo "$@" >> "$0.calls"
cat > "$0.stdin"
`+rest)
	return Open(cfg, dir)
}

func readFile(t *testing.T, p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestRawFileThroughGhAsksForPlainRawBytes(t *testing.T) {
	// Like real gh: a +json Accept makes it parse binary as JSON and fail.
	dir := t.TempDir()
	cfg := testCfg()
	cfg.GitGlobalConfig = filepath.Join(dir, "none")
	cfg.GhPath = writeGh(t, dir, `case "$*" in
  *raw+json*) echo 'transform: short source buffer' >&2; exit 1 ;;
  *vnd.github.raw*) printf '\211PNG\r\n' ;;
  *) echo "unexpected: $*" >&2; exit 1 ;;
esac`)
	b, err := Open(cfg, dir).RawFile("acme/site", "abc123", "uploads/7/2026-11-19/x.png")
	if err != nil || string(b) != "\x89PNG\r\n" {
		t.Fatalf("%q %v", b, err)
	}
}

func TestCreateDraftPRSendsTitleBodyAndDraft(t *testing.T) {
	var seen, labels recorder
	base := routes(t, map[string]http.HandlerFunc{
		"POST /repos/acme/site/issues/1/labels": func(w http.ResponseWriter, r *http.Request) {
			labels.add(decodeBody(t, r))
			jsonReply(w, 200, arr{obj{"name": "orso"}})
		},
		"POST /repos/acme/site/pulls": func(w http.ResponseWriter, r *http.Request) {
			seen.add(decodeBody(t, r))
			jsonReply(w, 201, obj{"number": 1, "html_url": "https://github.com/acme/site/pull/1", "title": "Launch week", "draft": true})
		},
	})
	pr, err := statusAuth(t, base).CreateDraftPR("acme/site", "content/launch-week", "main", PRTitle("Launch week"), PRBody("Launch week", ""), []string{"orso"})
	if err != nil || pr.Number != 1 {
		t.Fatal(pr, err)
	}
	jsonEq(t, seen.all(), `[{"draft":true,"title":"Launch week","body":"Preview of change: Launch week","head":"content/launch-week","base":"main"}]`)
	jsonEq(t, labels.all(), `[{"labels":["orso"]}]`)

	// A repo whose default branch is master gets its pull requests into master.
	if _, err := statusAuth(t, base).CreateDraftPR("acme/site", "content/x", "master", "X", "b", nil); err != nil {
		t.Fatal(err)
	}
	if got := seen.all(); len(got) != 2 || got[1]["base"] != "master" {
		t.Fatal(got)
	}
}

func TestCreateDraftPRSurvivesARefusedLabel(t *testing.T) {
	base := routes(t, map[string]http.HandlerFunc{
		"POST /repos/acme/site/issues/2/labels": func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(403) },
		"POST /repos/acme/site/pulls":           reply(201, obj{"number": 2, "html_url": "https://github.com/acme/site/pull/2", "title": "X", "draft": true}),
	})
	pr, err := statusAuth(t, base).CreateDraftPR("acme/site", "content/x", "main", "X", "b", []string{"orso"})
	if err != nil || pr.Number != 2 {
		t.Fatal(pr, err)
	}
}

func TestWithoutASessionPullRequestsGoThroughGh(t *testing.T) {
	dir := t.TempDir()
	auth := ghWithAPI(t, dir, `case "$*" in
  *pulls\?head=*) printf '[]' ;;
  *) printf '%s' '{"number":7,"html_url":"https://github.com/acme/site/pull/7","title":"X","draft":true}' ;;
esac`)
	if pr, err := auth.FindPR("acme/site", "content/x"); pr != nil || err != nil {
		t.Fatal(pr, err)
	}
	pr, err := auth.CreateDraftPR("acme/site", "content/x", "main", "X", "Preview of change: X", []string{"orso"})
	if err != nil || pr.Number != 7 {
		t.Fatal(pr, err)
	}
	calls := readFile(t, filepath.Join(dir, "gh.calls"))
	for _, want := range []string{
		"api --method GET /repos/acme/site/pulls?head=acme:content%2Fx&state=open",
		"api --method POST /repos/acme/site/pulls --input -",
		"api --method POST /repos/acme/site/issues/7/labels --input -",
	} {
		if !strings.Contains(calls, want) {
			t.Fatalf("%q not in %s", want, calls)
		}
	}
	// gh.stdin holds the last call's body: the label request after the PR create.
	var sent obj
	_ = json.Unmarshal([]byte(readFile(t, filepath.Join(dir, "gh.stdin"))), &sent)
	jsonEq(t, sent["labels"], `["orso"]`)
}

func TestNoLabelsMeansNoLabelRequest(t *testing.T) {
	dir := t.TempDir()
	auth := ghWithAPI(t, dir, `printf '%s' '{"number":7,"html_url":"https://github.com/acme/site/pull/7","title":"X","draft":true}'`)
	if _, err := auth.CreateDraftPR("acme/site", "content/x", "main", "X", "b", nil); err != nil {
		t.Fatal(err)
	}
	calls := readFile(t, filepath.Join(dir, "gh.calls"))
	if !strings.Contains(calls, "api --method POST /repos/acme/site/pulls --input -") || strings.Contains(calls, "/labels") {
		t.Fatal(calls)
	}
}

func TestGhAPIHTTPErrorsMapLikeDirectResponses(t *testing.T) {
	auth := ghWithAPI(t, t.TempDir(), `printf '{"message":"Validation Failed"}'; echo 'gh: Validation Failed (HTTP 422)' >&2; exit 1`)
	_, err := auth.CreateDraftPR("acme/site", "content/x", "main", "X", "b", []string{"orso"})
	if e := errCode(t, err); e.Code != "CONFLICT" {
		t.Fatal(e)
	}
}

func TestWithoutASessionMarkReadyGoesThroughGhGraphql(t *testing.T) {
	dir := t.TempDir()
	auth := ghWithAPI(t, dir, `printf '%s' '{"data":{"markPullRequestReadyForReview":{"pullRequest":{"isDraft":false}}}}'`)
	if err := auth.setPRDraft("PR_1", false); err != nil {
		t.Fatal(err)
	}
	if calls := readFile(t, filepath.Join(dir, "gh.calls")); !strings.Contains(calls, "api --method POST graphql --input -") {
		t.Fatal(calls)
	}
	var sent struct {
		Variables struct{ ID string } `json:"variables"`
	}
	_ = json.Unmarshal([]byte(readFile(t, filepath.Join(dir, "gh.stdin"))), &sent)
	if sent.Variables.ID != "PR_1" {
		t.Fatal(sent)
	}
}

func review(login, state string) apiReview {
	return apiReview{User: &apiLogin{Login: login}, State: state}
}

func TestPrStateMapsDraftOpenMergedClosed(t *testing.T) {
	approvals := []apiReview{review("grace", "APPROVED")}
	for i, c := range []struct {
		draft, closed, merged bool
		reviews               []apiReview
		want                  PrState
	}{
		{true, false, false, nil, PrDraft},
		{false, false, false, nil, PrOpen},
		{false, true, true, nil, PrMerged},
		{false, true, false, nil, PrClosed},
		// A merged/closed PR stays merged/closed whatever its reviews said.
		{false, true, true, approvals, PrMerged},
		{false, true, false, approvals, PrClosed},
	} {
		if got := prState(c.draft, c.closed, c.merged, c.reviews); got != c.want {
			t.Errorf("%d: %s want %s", i, got, c.want)
		}
	}
}

func TestPrStateIsApprovedViaEachReviewersLatestReview(t *testing.T) {
	r := review
	for i, c := range []struct {
		reviews []apiReview
		want    PrState
	}{
		{[]apiReview{r("grace", "APPROVED")}, PrApproved},
		{[]apiReview{r("grace", "APPROVED"), r("grace", "COMMENTED")}, PrApproved},                 // comments don't override
		{[]apiReview{r("grace", "APPROVED"), r("grace", "CHANGES_REQUESTED")}, PrChangesRequested}, // withdrawn
		{[]apiReview{r("grace", "APPROVED"), r("alan", "CHANGES_REQUESTED")}, PrChangesRequested},
		{[]apiReview{r("alan", "CHANGES_REQUESTED"), r("alan", "APPROVED")}, PrApproved}, // re-approved
		{[]apiReview{r("grace", "DISMISSED")}, PrOpen},
	} {
		if got := prState(false, false, false, c.reviews); got != c.want {
			t.Errorf("%d: %s want %s", i, got, c.want)
		}
	}
	if prState(true, false, false, []apiReview{r("grace", "APPROVED")}) != PrDraft {
		t.Error("drafts stay drafts")
	}
}

func TestPrStateChangesRequestedBeatsApproval(t *testing.T) {
	if prState(false, false, false, []apiReview{review("alan", "CHANGES_REQUESTED")}) != PrChangesRequested ||
		prState(false, false, false, []apiReview{review("grace", "APPROVED"), review("alan", "CHANGES_REQUESTED")}) != PrChangesRequested {
		t.Fatal("approval won")
	}
	jsonEq(t, PrChangesRequested, `"changes_requested"`)
}

func TestSentBackIsTheNewestOutstandingRequest(t *testing.T) {
	withBody := func(r apiReview, b string) apiReview { r.Body = &b; return r }
	first := withBody(review("alan", "CHANGES_REQUESTED"), "fix the title")
	second := withBody(review("grace", "CHANGES_REQUESTED"), "and the image")
	resolved := withBody(review("alan", "CHANGES_REQUESTED"), "old")
	if got := sentBack([]apiReview{first, second}); got == nil || *got != (SentBack{"grace", "and the image"}) {
		t.Fatal(got)
	}
	if got := sentBack([]apiReview{resolved, review("alan", "APPROVED")}); got != nil {
		t.Fatal(got)
	}
}

// reviewRoutes: pulls/4 (head), the pulls listing, pulls/4/reviews (GET reviews, POST recorded)
// and empty checks / deployments.
func reviewRoutes(t *testing.T, head string, reviews any, posts *recorder) string {
	pull := obj{"number": 4, "html_url": "u", "title": "t", "state": "open", "head": obj{"sha": head}}
	return routes(t, map[string]http.HandlerFunc{
		"GET /repos/acme/site/pulls/4":         ok(pull),
		"GET /repos/acme/site/pulls":           ok(arr{pull}),
		"GET /repos/acme/site/pulls/4/reviews": ok(reviews),
		"POST /repos/acme/site/pulls/4/reviews": func(w http.ResponseWriter, r *http.Request) {
			posts.add(decodeBody(t, r))
			jsonReply(w, 200, obj{"id": 1})
		},
		"GET /repos/acme/site/commits/{sha}/check-runs": ok(obj{"check_runs": arr{}}),
		"GET /repos/acme/site/commits/{sha}/status":     ok(obj{}),
		"GET /repos/acme/site/deployments":              ok(arr{}),
	})
}

func TestSubmitReviewPinsCommitID(t *testing.T) {
	var posts recorder
	auth := statusAuth(t, reviewRoutes(t, "h1", arr{}, &posts))
	if err := auth.SubmitReview("acme/site", 4, "h1", SendBack, "fix it"); err != nil {
		t.Fatal(err)
	}
	if err := auth.SubmitReview("acme/site", 4, "h1", Greenlight, ""); err != nil {
		t.Fatal(err)
	}
	jsonEq(t, posts.all(), `[{"event":"REQUEST_CHANGES","body":"fix it","commit_id":"h1"},{"event":"APPROVE","body":"","commit_id":"h1"}]`)
}

func TestSubmitReviewRefusesMovedHead(t *testing.T) {
	var posts recorder
	auth := statusAuth(t, reviewRoutes(t, "h2", arr{}, &posts))
	e := errCode(t, auth.SubmitReview("acme/site", 4, "h1", Greenlight, ""))
	if e.Message != "This change was updated since you opened it" || e.Reason != "head_moved" || e.Status != 409 || len(posts.all()) != 0 {
		t.Fatal(e, posts.all())
	}
}

func TestPrStatusCarriesSendBackComment(t *testing.T) {
	reviews := arr{obj{"user": obj{"login": "alan"}, "state": "CHANGES_REQUESTED", "commit_id": "h1", "body": "Please fix the headline"}}
	st, err := statusAuth(t, reviewRoutes(t, "h1", reviews, &recorder{})).PRStatus("acme/site", "content/x")
	if err != nil || st.State != PrChangesRequested || st.SentBack == nil || *st.SentBack != (SentBack{"alan", "Please fix the headline"}) {
		t.Fatal(st, err)
	}
	b, _ := json.Marshal(st)
	var j obj
	_ = json.Unmarshal(b, &j)
	if j["sentBack"].(obj)["reviewer"] != "alan" || j["state"] != "changes_requested" {
		t.Fatal(string(b))
	}
}

func run(status string, conclusion ...string) apiCheckRun {
	return named("test", status, conclusion...)
}

func named(name, status string, conclusion ...string) apiCheckRun {
	r := apiCheckRun{Name: name, Status: status}
	if len(conclusion) > 0 {
		r.Conclusion = &conclusion[0]
	}
	return r
}

func TestChecksAggregateFailingOverPendingOverPassing(t *testing.T) {
	if aggregateChecks(nil) != ChecksNone ||
		aggregateChecks([]apiCheckRun{run("completed", "success"), run("completed", "skipped")}) != ChecksPassing ||
		aggregateChecks([]apiCheckRun{run("completed", "success"), run("in_progress")}) != ChecksPending ||
		aggregateChecks([]apiCheckRun{run("queued")}) != ChecksPending {
		t.Fatal("aggregate")
	}
	for _, bad := range []string{"failure", "timed_out", "cancelled", "action_required"} {
		if aggregateChecks([]apiCheckRun{run("in_progress"), run("completed", bad)}) != ChecksFailing {
			t.Error(bad)
		}
	}
}

func TestDeployIsLiveOnlyWhenItsCheckSucceeds(t *testing.T) {
	if deployStateOf([]apiCheckRun{named("deploy", "completed", "success"), named("test", "completed", "failure")}) != DeployLive {
		t.Error("an unrelated failing check is not a failed deploy")
	}
	if deployStateOf([]apiCheckRun{named("pages build and deployment", "completed", "success")}) != DeployLive {
		t.Error("pages")
	}
}

func TestDeployIsBuildingWhileItsCheckRuns(t *testing.T) {
	for _, s := range []string{"queued", "in_progress", "waiting", "requested"} {
		if deployStateOf([]apiCheckRun{named("deploy", s)}) != DeployBuilding {
			t.Error(s)
		}
	}
}

func TestDeployFailsWhenItsCheckFailsEvenBesideARunningOne(t *testing.T) {
	for _, bad := range []string{"failure", "timed_out", "cancelled", "action_required"} {
		if deployStateOf([]apiCheckRun{named("deploy", "completed", bad), named("deploy preview", "in_progress")}) != DeployFailed {
			t.Error(bad)
		}
	}
}

func TestDeployIsUnknownWithoutADeployCheck(t *testing.T) {
	if deployStateOf(nil) != DeployUnknown || deployStateOf([]apiCheckRun{named("test", "completed", "success")}) != DeployUnknown {
		t.Fatal("want unknown")
	}
}

// F3.3: the Astro starter's run without Cloudflare secrets (its "cloudflare" job passes, "deploy"
// is skipped) deployed nothing, so it isn't live.
func TestDeployIsNotSetUpWhenEveryDeployCheckWasSkipped(t *testing.T) {
	skipped, passed := named("deploy", "completed", "skipped"), named("deploy preview", "completed", "success")
	failed := named("release", "completed", "failure")
	for _, c := range []struct {
		name string
		runs []apiCheckRun
		want DeployState
	}{
		{"skipped beside a passing secrets check", []apiCheckRun{named("cloudflare", "completed", "success"), skipped}, "not_set_up"},
		{"every deploy skipped", []apiCheckRun{skipped, named("publish", "completed", "skipped")}, "not_set_up"},
		{"skipped then passed", []apiCheckRun{skipped, passed}, "live"},
		{"passed then skipped", []apiCheckRun{passed, skipped}, "live"},
		{"skipped and running", []apiCheckRun{skipped, named("release", "in_progress")}, "building"},
		{"skipped then failed", []apiCheckRun{skipped, failed}, "failed"},
		{"failed then skipped", []apiCheckRun{failed, skipped}, "failed"},
		{"passed then failed", []apiCheckRun{passed, failed}, "failed"},
		{"failed then passed", []apiCheckRun{failed, passed}, "failed"},
	} {
		if got := deployStateOf(c.runs); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

type write struct {
	method, path string
	body         obj
}

type writeLog struct {
	mu sync.Mutex
	w  []write
}

func (l *writeLog) add(t *testing.T, r *http.Request) {
	var b obj
	_ = json.NewDecoder(r.Body).Decode(&b)
	l.mu.Lock()
	l.w = append(l.w, write{r.Method, r.URL.Path, b})
	l.mu.Unlock()
}

func (l *writeLog) all() []write {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]write(nil), l.w...)
}

// ops lists the writes as "METHOD path" with prefix trimmed off the path.
func (l *writeLog) ops(prefix string) []string {
	var out []string
	for _, w := range l.all() {
		out = append(out, w.method+" "+strings.TrimPrefix(w.path, prefix))
	}
	return out
}

const (
	refuseAll   = -1 // no push access: blobs are refused
	refuseRules = -2 // a ruleset restricts creating or moving the branch
)

// gitDataMock is a Git Data API for acme/site: tip is the assets branch's commit ("" = no
// branch); refuse ref updates are refused (422 not a fast forward) before one is accepted.
func gitDataMock(t *testing.T, tip string, refuse int) (string, *writeLog) {
	log := &writeLog{}
	var mu sync.Mutex
	refused := 0
	base := mockAPI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if r.Method != http.MethodGet {
			log.add(t, r)
		}
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == "GET" && p == "/repos/acme/site/git/ref/heads/orso-review-assets":
			if tip == "" {
				w.WriteHeader(404)
				return
			}
			jsonReply(w, 200, obj{"object": obj{"sha": tip}})
		case r.Method == "GET" && strings.HasPrefix(p, "/repos/acme/site/git/commits/"):
			jsonReply(w, 200, obj{"tree": obj{"sha": "tree-of-" + p[strings.LastIndex(p, "/")+1:]}})
		case r.Method == "POST" && p == "/repos/acme/site/git/blobs":
			if refuse == refuseAll {
				w.WriteHeader(403)
				return
			}
			jsonReply(w, 200, obj{"sha": "blob1"})
		case r.Method == "POST" && p == "/repos/acme/site/git/trees":
			jsonReply(w, 200, obj{"sha": "tree1"})
		case r.Method == "POST" && p == "/repos/acme/site/git/commits":
			jsonReply(w, 200, obj{"sha": "commit1"})
		case r.Method == "POST" && p == "/repos/acme/site/git/refs", r.Method == "PATCH" && p == "/repos/acme/site/git/refs/heads/orso-review-assets":
			if refuse == refuseRules {
				jsonReply(w, 422, obj{"message": "Repository rule violations found"})
				return
			}
			if refused < refuse {
				refused++
				tip = "moved" // the branch has moved on
				jsonReply(w, 422, obj{"message": "Update is not a fast forward"})
				return
			}
			jsonReply(w, 200, obj{"object": obj{"sha": "commit1"}})
		default:
			w.WriteHeader(404)
		}
	}))
	return base, log
}

const gitPrefix = "/repos/acme/site/git/"

func TestCommitFilesCreatesTheAssetsBranchAsAnOrphan(t *testing.T) {
	base, log := gitDataMock(t, "", 0)
	sha, err := statusAuth(t, base).CommitFilesToBranch("acme/site", "orso-review-assets", "Add review images", []BranchFile{{"shots/3/2026-11-19/a.png", []byte("png")}})
	if err != nil || sha != "commit1" {
		t.Fatal(sha, err)
	}
	if got := log.ops(gitPrefix); !reflect.DeepEqual(got, []string{"POST blobs", "POST trees", "POST commits", "POST refs"}) {
		t.Fatal(got)
	}
	w := log.all()
	if w[0].body["content"] != "cG5n" || w[0].body["encoding"] != "base64" {
		t.Fatal(w[0].body)
	}
	// No base tree and no parent: the branch shares nothing with the site's history.
	if _, has := w[1].body["base_tree"]; has || w[1].body["tree"].([]any)[0].(obj)["path"] != "shots/3/2026-11-19/a.png" {
		t.Fatal(w[1].body)
	}
	jsonEq(t, w[2].body["parents"], `[]`)
	if w[3].body["ref"] != "refs/heads/orso-review-assets" {
		t.Fatal(w[3].body)
	}
}

func TestCommitFilesAppendsToAnExistingAssetsBranch(t *testing.T) {
	base, log := gitDataMock(t, "tip0", 0)
	if _, err := statusAuth(t, base).CommitFilesToBranch("acme/site", "orso-review-assets", "m", []BranchFile{{"shots/3/2026-11-19/b.png", []byte("png")}}); err != nil {
		t.Fatal(err)
	}
	if got := log.ops(gitPrefix); !reflect.DeepEqual(got, []string{"POST blobs", "POST trees", "POST commits", "PATCH refs/heads/orso-review-assets"}) {
		t.Fatal(got)
	}
	w := log.all()
	if w[1].body["base_tree"] != "tree-of-tip0" || w[3].body["force"] != false {
		t.Fatal(w)
	}
	jsonEq(t, w[2].body["parents"], `["tip0"]`)
}

func TestCommitFilesRetriesOnceWhenTheBranchMoved(t *testing.T) {
	base, log := gitDataMock(t, "tip0", 1)
	if _, err := statusAuth(t, base).CommitFilesToBranch("acme/site", "orso-review-assets", "m", []BranchFile{{"shots/3/2026-11-19/c.png", []byte("png")}}); err != nil {
		t.Fatal(err)
	}
	// The blob is uploaded once; tree, commit and ref are redone on the moved tip.
	want := []string{"POST blobs", "POST trees", "POST commits", "PATCH refs/heads/orso-review-assets", "POST trees", "POST commits", "PATCH refs/heads/orso-review-assets"}
	if got := log.ops(gitPrefix); !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
	jsonEq(t, log.all()[5].body["parents"], `["moved"]`)
}

func TestCommitFilesGivesUpAfterASecondRefusal(t *testing.T) {
	base, log := gitDataMock(t, "tip0", 2)
	_, err := statusAuth(t, base).CommitFilesToBranch("acme/site", "orso-review-assets", "m", []BranchFile{{"shots/3/x.png", []byte("png")}})
	if e := errCode(t, err); e.Status != 409 {
		t.Fatal(e)
	}
	patches := 0
	for _, op := range log.ops(gitPrefix) {
		if strings.HasPrefix(op, "PATCH") {
			patches++
		}
	}
	if patches != 2 {
		t.Fatal(log.ops(gitPrefix))
	}
}

func TestCommitFilesReportsARefusedBranchWithoutRetrying(t *testing.T) {
	files := []BranchFile{{"uploads/3/x.png", []byte("png")}}
	// A ruleset refuses creating the branch: no second attempt.
	base, log := gitDataMock(t, "", refuseRules)
	_, err := statusAuth(t, base).CommitFilesToBranch("acme/site", "orso-review-assets", "m", files)
	if e := errCode(t, err); e.Reason != "assets_refused" || e.Message != AssetsRefused {
		t.Fatal(e)
	}
	refs := 0
	for _, op := range log.ops(gitPrefix) {
		if strings.HasPrefix(op, "POST refs") {
			refs++
		}
	}
	if refs != 1 {
		t.Fatal(log.ops(gitPrefix))
	}

	// No push access: refused at the first blob.
	base, log = gitDataMock(t, "", refuseAll)
	_, err = statusAuth(t, base).CommitFilesToBranch("acme/site", "orso-review-assets", "m", files)
	if e := errCode(t, err); e.Reason != "assets_refused" || e.Status != 403 {
		t.Fatal(e)
	}
	if got := log.ops(gitPrefix); !reflect.DeepEqual(got, []string{"POST blobs"}) {
		t.Fatal(got)
	}
}

var assetFiles = []string{"shots/3/2026-11-19/a.png", "uploads/3/2026-11-19/b.png", "shots/5/2026-11-19/c.png", "README.md"}

// assetsTreeMock is an assets branch at tip0 holding assetFiles, recording writes.
func assetsTreeMock(t *testing.T) (string, *writeLog) {
	log := &writeLog{}
	base := mockAPI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if r.Method != http.MethodGet {
			log.add(t, r)
		}
		switch {
		case r.Method == "GET" && p == "/repos/acme/site/git/ref/heads/orso-review-assets":
			jsonReply(w, 200, obj{"object": obj{"sha": "tip0"}})
		case r.Method == "GET" && p == "/repos/acme/site/git/commits/tip0":
			jsonReply(w, 200, obj{"tree": obj{"sha": "tree0"}})
		case r.Method == "GET" && p == "/repos/acme/site/git/trees/tree0":
			entries := arr{obj{"path": "shots", "type": "tree"}}
			for _, f := range assetFiles {
				entries = append(entries, obj{"path": f, "type": "blob"})
			}
			jsonReply(w, 200, obj{"tree": entries})
		case r.Method == "POST":
			jsonReply(w, 200, obj{"sha": "new1"})
		case r.Method == "PATCH":
			jsonReply(w, 200, obj{})
		case r.Method == "DELETE":
			w.WriteHeader(204)
		default:
			w.WriteHeader(404)
		}
	}))
	return base, log
}

func TestCleanupRemovesClosedChangesImagesInOneCommit(t *testing.T) {
	base, log := assetsTreeMock(t)
	done, err := statusAuth(t, base).CleanReviewAssets("acme/site", "orso-review-assets", func(pr uint64) bool { return pr == 5 })
	if err != nil || !reflect.DeepEqual(done, AssetsCleanup{Removed: []uint64{3}}) {
		t.Fatal(done, err)
	}
	if got := log.ops(""); !reflect.DeepEqual(got, []string{"POST /repos/acme/site/git/trees", "POST /repos/acme/site/git/commits", "PATCH /repos/acme/site/git/refs/heads/orso-review-assets"}) {
		t.Fatal(got)
	}
	w := log.all()
	if w[0].body["base_tree"] != "tree0" || w[2].body["force"] != false {
		t.Fatal(w)
	}
	jsonEq(t, w[0].body["tree"], `[{"path":"shots/3/2026-11-19/a.png","mode":"100644","type":"blob","sha":null},{"path":"uploads/3/2026-11-19/b.png","mode":"100644","type":"blob","sha":null}]`)
	jsonEq(t, w[1].body["parents"], `["tip0"]`)
}

func TestCleanupDeletesTheBranchWhenNoOpenChangeHasImages(t *testing.T) {
	base, log := assetsTreeMock(t)
	done, err := statusAuth(t, base).CleanReviewAssets("acme/site", "orso-review-assets", func(uint64) bool { return false })
	if err != nil || !done.DeletedBranch {
		t.Fatal(done, err)
	}
	if got := log.ops(""); !reflect.DeepEqual(got, []string{"DELETE /repos/acme/site/git/refs/heads/orso-review-assets"}) {
		t.Fatal(got)
	}
}

func TestCleanupLeavesOpenChangesAlone(t *testing.T) {
	base, log := assetsTreeMock(t)
	done, err := statusAuth(t, base).CleanReviewAssets("acme/site", "orso-review-assets", func(pr uint64) bool { return pr == 3 || pr == 5 })
	if err != nil || !reflect.DeepEqual(done, AssetsCleanup{}) || len(log.all()) != 0 {
		t.Fatal(done, err, log.all())
	}
}

func TestRawBlobURLPointsAtTheSiteNotTheAPI(t *testing.T) {
	// WebURL falls back to the API URL; image links must still open on github.com.
	auth := statusAuth(t, "https://api.github.com")
	if got := auth.RawBlobURL("acme/site", "abc123", "uploads/7/x.png"); got != "https://github.com/acme/site/blob/abc123/uploads/7/x.png?raw=true" {
		t.Fatal(got)
	}
}

func reviewOn(user, state, commit string) apiReview {
	return apiReview{User: &apiLogin{Login: user}, State: state, CommitID: commit}
}

func TestMyReviewStateUsesLatestReviewOnCurrentHead(t *testing.T) {
	rs := []apiReview{reviewOn("ada", "APPROVED", "aaa"), reviewOn("ada", "CHANGES_REQUESTED", "bbb")}
	commented := []apiReview{reviewOn("ada", "APPROVED", "bbb"), reviewOn("ada", "COMMENTED", "bbb")}
	for i, c := range []struct {
		rs       []apiReview
		me, head string
		want     MyReviewState
	}{
		{rs, "ada", "bbb", ReviewSentBack},
		{rs, "ada", "aaa", ReviewGreenlit},
		{rs, "ada", "ccc", ReviewNew},
		{[]apiReview{reviewOn("bob", "APPROVED", "bbb")}, "ada", "bbb", ReviewNew},
		{rs, "Ada", "bbb", ReviewSentBack},
		{commented, "ada", "bbb", ReviewGreenlit},
	} {
		if got := myReviewState(c.rs, c.me, c.head); got != c.want {
			t.Errorf("%d: %s want %s", i, got, c.want)
		}
	}
	jsonEq(t, ReviewSentBack, `"sent_back"`)
}

func submitted(user, state, at, body string) apiReview {
	r := apiReview{User: &apiLogin{Login: user}, State: state, CommitID: "h", Body: &body}
	if at != "" {
		r.SubmittedAt = &at
	}
	return r
}

func commit(sha, message, date string) apiPullCommit {
	var c apiPullCommit
	c.SHA = sha
	c.Commit.Message = message
	c.Commit.Author = &apiCommitPerson{Name: "Bob B", Date: date}
	c.Commit.Committer = &apiCommitPerson{Name: "Bob B", Date: date}
	c.Author = &apiLogin{Login: "bob"}
	return c
}

func TestTimelineIsOldestFirstAndGroupsConsecutiveCommits(t *testing.T) {
	comments := []apiIssueComment{{ID: 9, User: &apiLogin{Login: "ada"}, CreatedAt: "2026-01-02T00:00:00Z", Body: ptr("Looks close"), HTMLURL: "https://gh/c/9"}}
	reviews := []apiReview{
		submitted("ada", "COMMENTED", "2026-01-02T01:00:00Z", ""),
		submitted("ada", "PENDING", "", "draft"),
		submitted("ada", "CHANGES_REQUESTED", "2026-01-03T00:00:00Z", "Fix title"),
		submitted("cy", "COMMENTED", "2026-01-03T01:00:00Z", "nit"),
		submitted("ada", "APPROVED", "2026-01-05T00:00:00Z", ""),
	}
	commits := []apiPullCommit{
		commit("aaaaaaaaaa", "First\n\nbody", "2026-01-01T00:00:00Z"),
		commit("bbbbbbbbbb", "Second", "2026-01-01T01:00:00Z"),
		commit("cccccccccc", "Fix the title", "2026-01-04T00:00:00Z"),
	}
	items := timeline(comments, reviews, commits, "2026-01-06T00:00:00Z", true)
	var kinds []string
	for _, it := range items {
		b, _ := json.Marshal(it)
		var j obj
		_ = json.Unmarshal(b, &j)
		kinds = append(kinds, j["kind"].(string))
	}
	if !reflect.DeepEqual(kinds, []string{"push", "comment", "review", "review", "push", "review", "state"}) {
		t.Fatal(kinds)
	}
	// A group is dated by its latest commit; its commits keep their own order.
	if items[0].At != "2026-01-01T01:00:00Z" || !reflect.DeepEqual(items[0].Commits, []PushedCommit{{"aaaaaaa", "First", "bob"}, {"bbbbbbb", "Second", "bob"}}) {
		t.Fatal(items[0])
	}
	jsonEq(t, items[2], `{"kind":"review","author":"ada","at":"2026-01-03T00:00:00Z","verdict":"sent_back","body":"Fix title"}`)
	if items[3].Verdict != VerdictCommented || items[3].Author != "cy" {
		t.Fatal(items[3])
	}
	if items[5].Verdict != VerdictGreenlit || items[5].Body != nil {
		t.Fatal(items[5])
	}
	jsonEq(t, items[6], `{"kind":"state","at":"2026-01-06T00:00:00Z","state":"merged"}`)
}

func TestReviewersKeepTheirLatestDecisionAndListRequestedOnes(t *testing.T) {
	reviews := []apiReview{
		submitted("ada", "CHANGES_REQUESTED", "1", "x"),
		submitted("ada", "COMMENTED", "2", "but"),
		submitted("cy", "COMMENTED", "2", "q"),
		submitted("bo", "APPROVED", "1", ""),
		submitted("bo", "DISMISSED", "3", ""),
		submitted("ed", "APPROVED", "", ""),
	}
	got := reviewers(reviews, []apiLogin{{Login: "dee"}, {Login: "CY"}})
	want := []Reviewer{{"ada", ReviewerSentBack}, {"cy", ReviewerCommented}, {"bo", ReviewerDismissed}, {"dee", ReviewerRequested}}
	if !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
}

func TestClosedReviewsSayThereMayBeMoreAfterAFullPage(t *testing.T) {
	pulls := arr{}
	for n := 1; n <= ClosedPage; n++ {
		label := "x"
		if n == 1 {
			label = "orso"
		}
		pulls = append(pulls, obj{"number": n, "html_url": "u", "title": "t", "state": "closed", "labels": arr{obj{"name": label}}, "user": obj{"login": "bob"}, "head": obj{"sha": ""}})
	}
	base := routes(t, map[string]http.HandlerFunc{
		"GET /repos/acme/site/pulls":           ok(pulls),
		"GET /repos/acme/site/pulls/1/reviews": ok(arr{}),
	})
	closed, err := statusAuth(t, base).ClosedReviews("acme/site", []string{"orso"}, "ada")
	// No issues listing here: counts fall back to 0.
	if err != nil || !closed.More || len(closed.Reviews) != 1 || closed.Reviews[0].State != "closed" || closed.Reviews[0].Comments != 0 {
		t.Fatal(closed, err)
	}
}

func TestConversationReadsCommentsReviewsCommitsAndChecks(t *testing.T) {
	base := routes(t, map[string]http.HandlerFunc{
		"GET /repos/acme/site/pulls/3": ok(obj{"number": 3, "html_url": "u", "title": "t", "state": "open", "head": obj{"sha": "h3"}, "requested_reviewers": arr{obj{"login": "dee"}}}),
		"GET /repos/acme/site/issues/3/comments": ok(arr{obj{"id": 1, "user": obj{"login": "ada", "avatar_url": "https://avatars.example/ada"},
			"created_at": "2026-01-02T00:00:00Z", "body": "hi", "html_url": "c1"}}),
		"GET /repos/acme/site/pulls/3/reviews": ok(arr{obj{"user": obj{"login": "bo", "avatar_url": "javascript:alert(1)"}, "state": "APPROVED",
			"commit_id": "h3", "submitted_at": "2026-01-03T00:00:00Z", "html_url": "https://gh/pull/3#review-1"}}),
		"GET /repos/acme/site/pulls/3/commits":       ok(arr{obj{"sha": "abcdef123", "commit": obj{"message": "Edit", "committer": obj{"name": "b", "date": "2026-01-01T00:00:00Z"}}}}),
		"GET /repos/acme/site/commits/h3/check-runs": ok(obj{"check_runs": arr{obj{"name": "build", "status": "completed", "conclusion": "failure", "html_url": "https://gh/runs/1"}}}),
	})
	c, err := statusAuth(t, base).Conversation("acme/site", 3)
	if err != nil {
		t.Fatal(err)
	}
	// Oldest first: the push came before the comment. A review links to itself on GitHub; an
	// avatar that isn't http(s) is dropped.
	jsonEq(t, c, `{
		"items": [
			{"kind":"push","at":"2026-01-01T00:00:00Z","commits":[{"sha":"abcdef1","message":"Edit","author":"b"}]},
			{"kind":"comment","id":1,"author":"ada","avatarUrl":"https://avatars.example/ada","at":"2026-01-02T00:00:00Z","body":"hi","url":"c1"},
			{"kind":"review","author":"bo","at":"2026-01-03T00:00:00Z","verdict":"greenlit","body":null,"url":"https://gh/pull/3#review-1"}
		],
		"checks": [{"name":"build","status":"completed","conclusion":"failure","url":"https://gh/runs/1"}],
		"reviewers": [{"login":"bo","state":"greenlit"},{"login":"dee","state":"requested"}]
	}`)
}

func TestReviewInboxFiltersLabelAndDraftAndMarksMine(t *testing.T) {
	base := routes(t, map[string]http.HandlerFunc{
		"GET /repos/acme/site/pulls": ok(arr{
			obj{"number": 1, "html_url": "u1", "title": "keep", "draft": false, "labels": arr{obj{"name": "Orso"}}, "user": obj{"login": "bob"}, "updated_at": "2026-01-01T00:00:00Z", "head": obj{"sha": "h1"}},
			obj{"number": 2, "html_url": "u2", "title": "draft", "draft": true, "labels": arr{obj{"name": "orso"}}, "user": obj{"login": "bob"}},
			obj{"number": 3, "html_url": "u3", "title": "nolabel", "draft": false, "labels": arr{}, "user": obj{"login": "bob"}},
			obj{"number": 4, "html_url": "u4", "title": "mine", "draft": false, "labels": arr{obj{"name": "orso"}}, "user": obj{"login": "ADA"}},
			obj{"number": 5, "html_url": "u5", "title": "ghost", "draft": false, "labels": arr{obj{"name": "orso"}}, "user": nil},
			obj{"number": 6, "html_url": "u6", "title": "task, labels off", "draft": false, "labels": arr{}, "user": obj{"login": "bob"}, "head": obj{"sha": "h6", "ref": "content/launch-week"}},
			obj{"number": 7, "html_url": "u7", "title": "other branch", "draft": false, "labels": arr{}, "user": obj{"login": "bob"}, "head": obj{"sha": "h7", "ref": "fix/ci"}},
		}),
		"GET /repos/acme/site/pulls/1/reviews":       ok(arr{obj{"user": obj{"login": "ada"}, "state": "APPROVED", "commit_id": "h1"}}),
		"GET /repos/acme/site/pulls/4/reviews":       ok(arr{}),
		"GET /repos/acme/site/pulls/5/reviews":       ok(arr{}),
		"GET /repos/acme/site/pulls/6/reviews":       ok(arr{}),
		"GET /repos/acme/site/commits/h1/check-runs": ok(obj{"check_runs": arr{obj{"status": "completed", "conclusion": "success"}}}),
	})
	inbox, err := statusAuth(t, base).ReviewInbox("acme/site", []string{"orso"}, "ada")
	if err != nil || !reflect.DeepEqual(inbox.Open, []uint64{1, 2, 3, 4, 5, 6, 7}) {
		t.Fatal(inbox, err)
	}
	items := inbox.Reviews
	// #6 has no label but comes from an orso task branch; #7 is neither.
	if len(items) != 4 || items[3].Number != 6 {
		t.Fatal(items)
	}
	i0 := items[0]
	if i0.Number != 1 || i0.Mine || i0.Author != "bob" || i0.HeadSHA != "h1" || i0.Checks != ChecksPassing || i0.MyState != ReviewGreenlit {
		t.Fatal(i0)
	}
	if items[1].Number != 4 || !items[1].Mine {
		t.Fatal("the signed-in user's own change is listed, marked mine", items[1])
	}
	if items[2].Number != 5 || items[2].Author != "ghost" || items[2].Mine {
		t.Fatal(items[2])
	}
	b, _ := json.Marshal(i0)
	if !strings.Contains(string(b), `"headSha":"h1"`) || !strings.Contains(string(b), `"myState":"greenlit"`) {
		t.Fatal(string(b))
	}
}

func TestOpenTaskPullsListsOpenTaskPRsDraftsIncludedAndSkipsForks(t *testing.T) {
	pr := func(n int, title string, head any) obj {
		return obj{"number": n, "html_url": fmt.Sprintf("u%d", n), "title": title, "draft": false, "state": "open", "labels": arr{obj{"name": "ORSO"}}, "user": obj{"login": "bob"}, "head": head}
	}
	own := func(ref string) obj { return obj{"ref": ref, "sha": "s", "repo": obj{"full_name": "Acme/Site"}} }
	draft := pr(2, "draft", own("content/draft"))
	draft["draft"] = true
	closed := pr(6, "closed", own("content/closed"))
	closed["state"] = "closed"
	merged := pr(7, "merged", own("content/merged"))
	merged["state"], merged["merged_at"] = "closed", "2026-01-01T00:00:00Z"
	unlabelled := pr(8, "no label", own("fix/ci"))
	unlabelled["labels"] = arr{}
	base := routes(t, map[string]http.HandlerFunc{"GET /repos/acme/site/pulls": ok(arr{
		pr(1, "keep", own("content/fix-typo")), draft,
		pr(3, "fork", obj{"ref": "content/x", "sha": "s", "repo": obj{"full_name": "eve/site"}}),
		pr(4, "deleted fork", obj{"ref": "content/y", "sha": "s", "repo": nil}),
		pr(5, "main head", own("main")), closed, merged, unlabelled,
	})})
	pulls, err := statusAuth(t, base).OpenTaskPulls("acme/site", []string{"orso"}, "main")
	if err != nil || len(pulls) != 2 || pulls[0] != (TaskPull{1, "keep", "content/fix-typo", false, "u1"}) || pulls[1].Number != 2 || !pulls[1].Draft {
		t.Fatal(pulls, err)
	}
}

func TestReviewInboxPaginates(t *testing.T) {
	base := routes(t, map[string]http.HandlerFunc{
		"GET /repos/acme/site/pulls": func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("page") == "2" {
				jsonReply(w, 200, arr{obj{"number": 101, "html_url": "u", "title": "late", "draft": false, "labels": arr{obj{"name": "orso"}}, "user": obj{"login": "bob"}}})
				return
			}
			page := arr{}
			for n := 1; n <= 100; n++ {
				page = append(page, obj{"number": n, "html_url": "u", "title": "x", "draft": false, "labels": arr{}, "user": obj{"login": "bob"}})
			}
			jsonReply(w, 200, page)
		},
		"GET /repos/acme/site/pulls/101/reviews": ok(arr{}),
	})
	inbox, err := statusAuth(t, base).ReviewInbox("acme/site", []string{"orso"}, "ada")
	if err != nil || len(inbox.Open) != 101 || len(inbox.Reviews) != 1 || inbox.Reviews[0].Number != 101 {
		t.Fatal(inbox, err)
	}
}

func TestReviewInboxBoundsConcurrencyAndKeepsOrder(t *testing.T) {
	var live, peak atomic.Int32
	page := arr{}
	for n := 1; n <= 12; n++ {
		page = append(page, obj{"number": n, "html_url": "u", "title": "x", "draft": false, "labels": arr{obj{"name": "orso"}}, "user": obj{"login": "bob"}})
	}
	base := routes(t, map[string]http.HandlerFunc{
		"GET /repos/acme/site/pulls": ok(page),
		"GET /repos/acme/site/pulls/{n}/reviews": func(w http.ResponseWriter, r *http.Request) {
			n, _ := strconv.Atoi(r.PathValue("n"))
			now := live.Add(1)
			for p := peak.Load(); now > p && !peak.CompareAndSwap(p, now); p = peak.Load() {
			}
			// Earlier PRs answer last, so order comes from the listing, not timing.
			time.Sleep(time.Duration(5*(13-n)) * time.Millisecond)
			live.Add(-1)
			jsonReply(w, 200, arr{})
		},
	})
	inbox, err := statusAuth(t, base).ReviewInbox("acme/site", []string{"orso"}, "ada")
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range inbox.Reviews {
		if r.Number != uint64(i+1) {
			t.Fatal(inbox.Reviews)
		}
	}
	if len(inbox.Reviews) != 12 || peak.Load() < 1 || peak.Load() > inboxConcurrency {
		t.Fatal(len(inbox.Reviews), peak.Load())
	}
}

func TestProductionURLStripsThePreviewAliasUsingTheWorkerName(t *testing.T) {
	if u, ok := productionURLFromPreview("https://content-setup-orso-skill-astro-marketing.blaisetiong-dev.workers.dev", "astro-marketing"); !ok || u != "https://astro-marketing.blaisetiong-dev.workers.dev" {
		t.Fatal(u)
	}
	for _, bad := range []string{"https://other.example.com", "javascript:alert(1)"} {
		if u, ok := productionURLFromPreview(bad, "astro-marketing"); ok {
			t.Fatal(u)
		}
	}
}

func mainBranch() http.HandlerFunc { return ok(obj{"name": "main", "commit": obj{"sha": "mainsha"}}) }

func TestLiveURLIsTheSuccessfulDeploymentOfMainTip(t *testing.T) {
	base := routes(t, map[string]http.HandlerFunc{
		"GET /repos/acme/site/branches/main": mainBranch(),
		"GET /repos/acme/site/deployments": func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("sha") != "mainsha" {
				jsonReply(w, 200, arr{})
				return
			}
			jsonReply(w, 200, arr{obj{"id": 9, "sha": "mainsha"}})
		},
		"GET /repos/acme/site/deployments/{id}/statuses": ok(arr{obj{"state": "success", "environment_url": "https://acme.pages.dev"}}),
	})
	if u, err := statusAuth(t, base).LiveURL("acme/site", "main", ""); err != nil || u != "https://acme.pages.dev" {
		t.Fatal(u, err)
	}
}

func TestLiveURLIsTheNewestProductionDeploymentWhenMainTipHasNone(t *testing.T) {
	base := routes(t, map[string]http.HandlerFunc{
		"GET /repos/acme/site/branches/main": mainBranch(),
		"GET /repos/acme/site/deployments": func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			// The latest main commit didn't touch the site, so it was never deployed.
			if q.Has("sha") {
				jsonReply(w, 200, arr{})
				return
			}
			if q.Get("environment") != "production" {
				t.Error(q)
			}
			jsonReply(w, 200, arr{obj{"id": 7, "sha": "oldsha"}, obj{"id": 6, "sha": "older"}})
		},
		"GET /repos/acme/site/deployments/{id}/statuses": func(w http.ResponseWriter, r *http.Request) {
			jsonReply(w, 200, arr{obj{"state": "success", "environment_url": "https://site-" + r.PathValue("id") + ".acct.workers.dev"}})
		},
	})
	if u, err := statusAuth(t, base).LiveURL("acme/site", "main", ""); err != nil || u != "https://site-7.acct.workers.dev" {
		t.Fatal(u, err)
	}
}

func TestLiveURLDerivesProductionFromAPreviewWhenMainHasNone(t *testing.T) {
	base := routes(t, map[string]http.HandlerFunc{
		"GET /repos/acme/site/branches/main": mainBranch(),
		"GET /repos/acme/site/deployments": func(w http.ResponseWriter, r *http.Request) {
			// Neither main's tip nor production; the unfiltered list still has PR previews.
			if q := r.URL.Query(); q.Has("sha") || q.Has("environment") {
				jsonReply(w, 200, arr{})
				return
			}
			jsonReply(w, 200, arr{obj{"id": 1, "sha": "previewsha"}})
		},
		"GET /repos/acme/site/deployments/{id}/statuses": ok(arr{obj{"state": "success", "environment_url": "https://content-seo-astro-marketing.acct.workers.dev"}}),
	})
	if u, err := statusAuth(t, base).LiveURL("acme/site", "main", "astro-marketing"); err != nil || u != "https://astro-marketing.acct.workers.dev" {
		t.Fatal(u, err)
	}
}

func TestPreviewURLIsTheLatestSuccessfulDeploymentForTheHeadSHA(t *testing.T) {
	base := routes(t, map[string]http.HandlerFunc{
		"GET /repos/acme/site/deployments": func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("sha") != "abc" {
				jsonReply(w, 200, arr{})
				return
			}
			// Newest first, as GitHub lists them.
			jsonReply(w, 200, arr{obj{"id": 3, "sha": "abc"}, obj{"id": 2, "sha": "abc"}, obj{"id": 1, "sha": "abc"}})
		},
		"GET /repos/acme/site/deployments/{id}/statuses": func(w http.ResponseWriter, r *http.Request) {
			switch r.PathValue("id") {
			case "3":
				jsonReply(w, 200, arr{obj{"state": "failure", "environment_url": ""}})
			case "2":
				jsonReply(w, 200, arr{obj{"state": "success", "environment_url": "https://two.pages.dev"}, obj{"state": "in_progress"}})
			default:
				jsonReply(w, 200, arr{obj{"state": "success", "environment_url": "https://one.pages.dev"}})
			}
		},
	})
	auth := statusAuth(t, base)
	if u, err := auth.PreviewURL("acme/site", "abc"); err != nil || u != "https://two.pages.dev" {
		t.Fatal(u, err)
	}
	if u, err := auth.PreviewURL("acme/site", "other"); err != nil || u != "" {
		t.Fatal(u, err)
	}
}

func TestDeployStateSerializesAsAPlainWord(t *testing.T) {
	jsonEq(t, DeployLive, `"live"`)
	jsonEq(t, DeployUnknown, `"unknown"`)
}

func TestDeployStateReadsTheMergeCommitsCheckRuns(t *testing.T) {
	base := routes(t, map[string]http.HandlerFunc{
		"GET /repos/acme/site/commits/{sha}/check-runs": func(w http.ResponseWriter, r *http.Request) {
			switch r.PathValue("sha") {
			case "live":
				jsonReply(w, 200, obj{"check_runs": arr{obj{"name": "test", "status": "completed", "conclusion": "failure"}, obj{"name": "deploy", "status": "completed", "conclusion": "success"}}})
			case "building":
				jsonReply(w, 200, obj{"check_runs": arr{obj{"name": "deploy", "status": "in_progress", "conclusion": nil}}})
			default:
				jsonReply(w, 200, obj{"check_runs": arr{}})
			}
		},
	})
	auth := statusAuth(t, base)
	for sha, want := range map[string]DeployState{"live": DeployLive, "building": DeployBuilding, "none": DeployUnknown} {
		if got := auth.DeployState("acme/site", sha); got != want {
			t.Errorf("%s: %s", sha, got)
		}
	}
}

func TestDeployStateIsUnknownWhenGithubCannotBeRead(t *testing.T) {
	base := routes(t, map[string]http.HandlerFunc{"GET /repos/acme/site/commits/{sha}/check-runs": reply(500, obj{"message": "boom"})})
	if got := statusAuth(t, base).DeployState("acme/site", "abc"); got != DeployUnknown {
		t.Fatal(got)
	}
}

func TestPrStatusCombinesPRReviewsChecksAndDeployment(t *testing.T) {
	base := routes(t, map[string]http.HandlerFunc{
		"GET /repos/acme/site/pulls": ok(arr{obj{"number": 4, "html_url": "https://github.com/acme/site/pull/4", "title": "Launch week", "draft": false,
			"state": "open", "merged_at": nil, "mergeable": false, "mergeable_state": "dirty", "head": obj{"ref": "content/launch-week", "sha": "abc"}}}),
		"GET /repos/acme/site/pulls/4/reviews":        ok(arr{obj{"user": obj{"login": "grace"}, "state": "APPROVED"}}),
		"GET /repos/acme/site/commits/abc/check-runs": ok(obj{"total_count": 1, "check_runs": arr{obj{"status": "completed", "conclusion": "success"}}}),
		"GET /repos/acme/site/deployments":            ok(arr{obj{"id": 9, "sha": "abc"}}),
		"GET /repos/acme/site/deployments/9/statuses": ok(arr{obj{"state": "success", "environment_url": "https://lw.pages.dev"}}),
	})
	st, err := statusAuth(t, base).PRStatus("acme/site", "content/launch-week")
	if err != nil || st == nil {
		t.Fatal(st, err)
	}
	jsonEq(t, st, `{"number":4,"url":"https://github.com/acme/site/pull/4","state":"approved","checks":"passing","previewUrl":"https://lw.pages.dev","mergeable":false,"mergeableState":"dirty","upToDate":false,"sentBack":null}`)
}

func TestPrStatusIsNoneWithoutAPRForTheBranch(t *testing.T) {
	base := routes(t, map[string]http.HandlerFunc{"GET /repos/acme/site/pulls": ok(arr{})})
	if st, err := statusAuth(t, base).PRStatus("acme/site", "content/x"); st != nil || err != nil {
		t.Fatal(st, err)
	}
}

func openPullJSON(number int, head string) obj {
	return obj{"number": number, "html_url": fmt.Sprintf("https://github.com/acme/site/pull/%d", number), "title": head, "draft": false, "state": "open", "merged_at": nil, "head": obj{"ref": head, "sha": "abc"}}
}

func boom(status int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status); _, _ = w.Write([]byte("boom")) }
}

func TestPrStatusSurvivesFailingChecksAndDeploymentsCalls(t *testing.T) {
	base := routes(t, map[string]http.HandlerFunc{
		"GET /repos/acme/site/pulls":                  ok(arr{openPullJSON(4, "content/x")}),
		"GET /repos/acme/site/pulls/4/reviews":        ok(arr{}),
		"GET /repos/acme/site/commits/abc/check-runs": boom(500),
		"GET /repos/acme/site/deployments":            boom(502),
	})
	st, err := statusAuth(t, base).PRStatus("acme/site", "content/x")
	if err != nil || st.State != PrOpen || st.Checks != ChecksNone || st.PreviewURL != nil {
		t.Fatal(st, err)
	}
}

func TestPreviewURLSurvivesAFailingStatusesCall(t *testing.T) {
	base := routes(t, map[string]http.HandlerFunc{
		"GET /repos/acme/site/pulls":                  ok(arr{openPullJSON(4, "content/x")}),
		"GET /repos/acme/site/pulls/4/reviews":        ok(arr{}),
		"GET /repos/acme/site/commits/abc/check-runs": ok(obj{"check_runs": arr{obj{"status": "queued"}}}),
		"GET /repos/acme/site/deployments":            ok(arr{obj{"id": 1, "sha": "abc"}}),
		"GET /repos/acme/site/deployments/1/statuses": boom(500),
	})
	st, err := statusAuth(t, base).PRStatus("acme/site", "content/x")
	if err != nil || st.Checks != ChecksPending || st.PreviewURL != nil {
		t.Fatal(st, err)
	}
}

func TestPreviewURLOnlyAcceptsHTTPAndHTTPS(t *testing.T) {
	base := routes(t, map[string]http.HandlerFunc{
		"GET /repos/acme/site/deployments": ok(arr{obj{"id": 3, "sha": "abc"}, obj{"id": 2, "sha": "abc"}, obj{"id": 1, "sha": "abc"}}),
		"GET /repos/acme/site/deployments/{id}/statuses": func(w http.ResponseWriter, r *http.Request) {
			url := map[string]string{"3": "javascript:alert(document.cookie)", "2": "data:text/html,<script>1</script>"}[r.PathValue("id")]
			if url == "" {
				url = "http://ok.pages.dev"
			}
			jsonReply(w, 200, arr{obj{"state": "success", "environment_url": url}})
		},
	})
	if u, err := statusAuth(t, base).PreviewURL("acme/site", "abc"); err != nil || u != "http://ok.pages.dev" {
		t.Fatal(u, err)
	}
}

func TestOnlyHTTPURLsAreSafeLinks(t *testing.T) {
	if !isHTTPURL("https://x.pages.dev/a?b") || !isHTTPURL("HTTP://x.dev") {
		t.Fatal("rejected a good URL")
	}
	for _, bad := range []string{"javascript:alert(1)", " https://x", "data:text/html,x", "//x.dev", "ftp://x", ""} {
		if isHTTPURL(bad) {
			t.Error(bad)
		}
	}
}

// paged serves total items over per_page-sized pages, honouring ?page=.
func paged(r *http.Request, total int, item func(int) obj) arr {
	per, err := strconv.Atoi(r.URL.Query().Get("per_page"))
	if err != nil {
		per = 30
	}
	page, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil {
		page = 1
	}
	out := arr{}
	for i := (page - 1) * per; i < min(total, page*per); i++ {
		out = append(out, item(i))
	}
	return out
}

func TestReviewsAndCheckRunsAreReadAcrossPages(t *testing.T) {
	// 150 reviews: alan requests changes early, approves on page 2.
	base := routes(t, map[string]http.HandlerFunc{
		"GET /repos/acme/site/pulls": ok(arr{openPullJSON(4, "content/x")}),
		"GET /repos/acme/site/pulls/4/reviews": func(w http.ResponseWriter, r *http.Request) {
			jsonReply(w, 200, paged(r, 150, func(i int) obj {
				switch i {
				case 0:
					return obj{"user": obj{"login": "alan"}, "state": "CHANGES_REQUESTED"}
				case 149:
					return obj{"user": obj{"login": "alan"}, "state": "APPROVED"}
				}
				return obj{"user": obj{"login": "bob"}, "state": "COMMENTED"}
			}))
		},
		"GET /repos/acme/site/commits/abc/check-runs": func(w http.ResponseWriter, r *http.Request) {
			runs := paged(r, 130, func(i int) obj {
				if i == 129 {
					return obj{"status": "completed", "conclusion": "failure"}
				}
				return obj{"status": "completed", "conclusion": "success"}
			})
			jsonReply(w, 200, obj{"total_count": 130, "check_runs": runs})
		},
		"GET /repos/acme/site/deployments": ok(arr{}),
	})
	st, err := statusAuth(t, base).PRStatus("acme/site", "content/x")
	if err != nil || st.State != PrApproved || st.Checks != ChecksFailing {
		t.Fatal(st, err)
	}
}

func TestPrStatesRunConcurrentlyAndTimeOutPerBranch(t *testing.T) {
	base := routes(t, map[string]http.HandlerFunc{
		"GET /repos/acme/site/pulls": func(w http.ResponseWriter, r *http.Request) {
			head := r.URL.Query().Get("head")
			wait := 300 * time.Millisecond
			if strings.HasSuffix(head, "hung") {
				wait = 30 * time.Second
			}
			select {
			case <-time.After(wait):
			case <-r.Context().Done():
				return
			}
			pr := openPullJSON(1, head)
			pr["draft"] = true
			jsonReply(w, 200, arr{pr})
		},
	})
	started := time.Now()
	refs, answered := statusAuth(t, base).PRStates("acme/site", []string{"content/a", "content/b", "content/c", "content/d", "content/hung"}, time.Second)
	took := time.Since(started)
	if answered {
		t.Fatal("a hung lookup counts as answered")
	}
	for i, r := range refs {
		if (i < 4) != (r != nil) || (r != nil && r.State != PrDraft) {
			t.Fatal(i, r)
		}
	}
	// Sequential would be ≥ 1.2 s before the hung one; concurrent finishes at the timeout.
	if took >= 1500*time.Millisecond {
		t.Fatal(took)
	}
}

func TestPrStatesCarryEachPRsTitleOpenDraftOrMerged(t *testing.T) {
	base := routes(t, map[string]http.HandlerFunc{
		"GET /repos/acme/site/pulls": func(w http.ResponseWriter, r *http.Request) {
			head := strings.TrimPrefix(r.URL.Query().Get("head"), "acme:")
			pr := openPullJSON(4, head)
			pr["title"] = "Title of " + strings.TrimPrefix(head, "content/")
			switch head {
			case "content/draft":
				pr["draft"] = true
			case "content/merged":
				pr["state"], pr["merged_at"] = "closed", "2026-10-04T00:00:00Z"
			}
			jsonReply(w, 200, arr{pr})
		},
		"GET /repos/acme/site/pulls/4/reviews": ok(arr{}),
	})
	refs, answered := statusAuth(t, base).PRStates("acme/site", []string{"content/open", "content/draft", "content/merged"}, time.Second)
	if !answered {
		t.Fatal("not answered")
	}
	for i, want := range []string{"Title of open", "Title of draft", "Title of merged"} {
		if refs[i] == nil || refs[i].Title != want {
			t.Fatal(i, refs[i])
		}
	}
	if refs[1].State != PrDraft || refs[2].State != PrMerged {
		t.Fatal(refs[1], refs[2])
	}
}

// protectionWith is MainProtection against a mock answering GET /branches/main with code and
// branch, and the rulesets (nil: the rules endpoint fails with 500). Any request to the classic
// /protection endpoint, which needs Administration access, fails the test (F4.4).
func protectionWith(t *testing.T, code int, branch obj, rules any, delay time.Duration) BranchProtection {
	base := routes(t, map[string]http.HandlerFunc{
		"GET /repos/acme/site/branches/main": func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-time.After(delay):
			case <-r.Context().Done():
				return
			}
			jsonReply(w, code, branch)
		},
		"/repos/acme/site/branches/main/protection": func(w http.ResponseWriter, r *http.Request) {
			t.Errorf("asked %s %s, which needs Administration access", r.Method, r.URL.Path)
			jsonReply(w, 500, obj{"message": "boom"})
		},
		"GET /repos/acme/site/rules/branches/main": func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-time.After(delay):
			case <-r.Context().Done():
				return
			}
			if rules == nil {
				jsonReply(w, 500, obj{"message": "boom"})
				return
			}
			jsonReply(w, 200, rules)
		},
	})
	return statusAuth(t, base).MainProtection("acme/site", "main")
}

// F4.1
func TestMainProtectionReadsProtectedFromTheBranch(t *testing.T) {
	if got := protectionWith(t, 200, obj{"name": "main", "protected": true}, arr{}, 0); got != Protected {
		t.Fatal(got)
	}
}

// F4.2
func TestMainProtectionCountsARulesetThatRequiresAPullRequest(t *testing.T) {
	rules := arr{obj{"type": "deletion"}, obj{"type": "pull_request"}}
	if got := protectionWith(t, 200, obj{"name": "main", "protected": false}, rules, 0); got != Protected {
		t.Fatal(got)
	}
}

// F4.3: neither source says protected.
func TestMainProtectionIsUnprotectedWhenNeitherSourceSaysSo(t *testing.T) {
	if got := protectionWith(t, 200, obj{"name": "main", "protected": false}, arr{obj{"type": "deletion"}}, 0); got != Unprotected {
		t.Fatal(got)
	}
}

// F4.3: a call that fails, or a branch that doesn't say, is unknown, so we never nag.
func TestMainProtectionIsUnknownWhenACallFails(t *testing.T) {
	unprotected := obj{"name": "main", "protected": false}
	for _, c := range []struct {
		name   string
		code   int
		branch obj
		rules  any
	}{
		{"branch 404", 404, obj{"message": "Not Found"}, arr{}},
		{"branch 403", 403, obj{"message": "x"}, arr{}},
		{"branch 500", 500, obj{"message": "x"}, arr{}},
		{"branch without protected", 200, obj{"name": "main"}, arr{}},
		{"rules endpoint fails", 200, unprotected, nil},
	} {
		if got := protectionWith(t, c.code, c.branch, c.rules, 0); got != ProtectionUnknown {
			t.Errorf("%s: %d want unknown", c.name, got)
		}
	}
}

// F4.3 "as today": one source saying protected is enough, even when the other call fails.
func TestMainProtectionTrustsEitherSourceSayingProtected(t *testing.T) {
	if got := protectionWith(t, 500, obj{"message": "x"}, arr{obj{"type": "pull_request"}}, 0); got != Protected {
		t.Errorf("branch fails, ruleset needs a PR: %d", got)
	}
	if got := protectionWith(t, 200, obj{"name": "main", "protected": true}, nil, 0); got != Protected {
		t.Errorf("branch protected, rules fail: %d", got)
	}
}

// F4.4: nothing in the daemon calls the classic endpoint, which needs Administration access.
func TestNoCodeCallsTheClassicProtectionEndpoint(t *testing.T) {
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		src, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(src), `/protection"`) {
			t.Errorf("%s calls /branches/{branch}/protection", path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestASlowProtectionLookupGivesUpAsUnknown(t *testing.T) {
	started := time.Now()
	if got := protectionWith(t, 200, obj{"name": "main", "protected": true}, arr{}, 20*time.Second); got != ProtectionUnknown {
		t.Fatal(got)
	}
	if time.Since(started) >= 6*time.Second {
		t.Fatal(time.Since(started))
	}
}

func TestBranchSettingsURLPointsAtTheRepoSettingsPage(t *testing.T) {
	cfg := testCfg()
	cfg.WebURL = "https://github.com/"
	if got := Open(cfg, t.TempDir()).BranchSettingsURL("acme/site"); got != "https://github.com/acme/site/settings/branches" {
		t.Fatal(got)
	}
}

// oneOpenPull is GET /repos/acme/site/pulls serving one open PR with node id PR_abc, plus rs.
func oneOpenPull(t *testing.T, draft bool, rs map[string]http.HandlerFunc) string {
	if rs == nil {
		rs = map[string]http.HandlerFunc{}
	}
	rs["GET /repos/acme/site/pulls"] = ok(arr{obj{"number": 4, "node_id": "PR_abc", "html_url": "https://github.com/acme/site/pull/4",
		"title": "Launch week", "draft": draft, "state": "open", "head": obj{"ref": "content/launch-week", "sha": "abc"}}})
	return routes(t, rs)
}

type gqlBody struct {
	Query     string `json:"query"`
	Variables struct {
		ID string `json:"id"`
	} `json:"variables"`
}

func recordGraphql(t *testing.T, seen *[]gqlBody, mu *sync.Mutex, answer any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var b gqlBody
		_ = json.NewDecoder(r.Body).Decode(&b)
		mu.Lock()
		*seen = append(*seen, b)
		mu.Unlock()
		jsonReply(w, 200, answer)
	}
}

func TestConvertToDraftSendsTheGraphqlMutationWithThePRNodeID(t *testing.T) {
	var seen []gqlBody
	var mu sync.Mutex
	base := oneOpenPull(t, false, map[string]http.HandlerFunc{
		"GET /repos/acme/site/pulls/4/reviews": ok(arr{}),
		"POST /graphql":                        recordGraphql(t, &seen, &mu, obj{"data": obj{"convertPullRequestToDraft": obj{"pullRequest": obj{"isDraft": true}}}}),
	})
	st, err := statusAuth(t, base).ConvertToDraft("acme/site", "content/launch-week")
	if err != nil || st.State != PrDraft || len(seen) != 1 ||
		!strings.Contains(seen[0].Query, "convertPullRequestToDraft(input: { pullRequestId: $id })") || seen[0].Variables.ID != "PR_abc" {
		t.Fatal(st, err, seen)
	}
}

func countGraphql(calls *atomic.Int32) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { calls.Add(1); jsonReply(w, 200, obj{"data": obj{}}) }
}

func TestConvertToDraftSkipsAPRThatIsAlreadyADraft(t *testing.T) {
	var calls atomic.Int32
	base := oneOpenPull(t, true, map[string]http.HandlerFunc{"POST /graphql": countGraphql(&calls)})
	st, err := statusAuth(t, base).ConvertToDraft("acme/site", "content/launch-week")
	if err != nil || st.State != PrDraft || calls.Load() != 0 {
		t.Fatal(st, err, calls.Load())
	}
}

func TestConvertToDraftRejectsGreenlitAndSentBackChanges(t *testing.T) {
	for _, state := range []string{"APPROVED", "CHANGES_REQUESTED"} {
		base := oneOpenPull(t, false, map[string]http.HandlerFunc{
			"GET /repos/acme/site/pulls/4/reviews": ok(arr{obj{"id": 1, "user": obj{"login": "grace"}, "state": state, "body": "note", "submitted_at": "2026-01-01T00:00:00Z"}}),
		})
		_, err := statusAuth(t, base).ConvertToDraft("acme/site", "content/launch-week")
		if e := errCode(t, err); e.Code != "BADREQ" || !strings.Contains(e.Message, "waiting for a greenlight") {
			t.Error(state, e)
		}
	}
}

func TestMarkReadyForReviewSendsTheGraphqlMutationWithThePRNodeID(t *testing.T) {
	var seen []gqlBody
	var mu sync.Mutex
	base := oneOpenPull(t, true, map[string]http.HandlerFunc{
		"POST /graphql": recordGraphql(t, &seen, &mu, obj{"data": obj{"markPullRequestReadyForReview": obj{"pullRequest": obj{"isDraft": false}}}}),
	})
	if _, err := statusAuth(t, base).MarkReadyForReview("acme/site", "content/launch-week"); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 1 || !strings.Contains(seen[0].Query, "markPullRequestReadyForReview(input: { pullRequestId: $id })") || seen[0].Variables.ID != "PR_abc" {
		t.Fatal(seen)
	}
}

func TestMarkReadyForReviewSkipsAPRThatIsNotADraft(t *testing.T) {
	var calls atomic.Int32
	base := oneOpenPull(t, false, map[string]http.HandlerFunc{"POST /graphql": countGraphql(&calls)})
	if _, err := statusAuth(t, base).MarkReadyForReview("acme/site", "content/launch-week"); err != nil || calls.Load() != 0 {
		t.Fatal(err, calls.Load())
	}
}

func TestMarkReadyForReviewWithoutAnOpenPRIsNotFound(t *testing.T) {
	base := routes(t, map[string]http.HandlerFunc{"GET /repos/acme/site/pulls": ok(arr{})})
	_, err := statusAuth(t, base).MarkReadyForReview("acme/site", "content/launch-week")
	if e := errCode(t, err); e.Code != "ENOENT" {
		t.Fatal(e)
	}
}

func markReadyErr(t *testing.T, graphql http.HandlerFunc) error {
	base := oneOpenPull(t, true, map[string]http.HandlerFunc{"POST /graphql": graphql})
	_, err := statusAuth(t, base).MarkReadyForReview("acme/site", "content/launch-week")
	return err
}

func TestMarkReadyForReviewSurfaces403AndGraphqlErrors(t *testing.T) {
	// HTTP 403 from the GraphQL endpoint.
	if e := errCode(t, markReadyErr(t, reply(403, obj{"message": "Resource not accessible by integration"}))); e.Code != "SANDBOX" || e.Status != 403 {
		t.Fatal(e)
	}
	// GraphQL reports a FORBIDDEN error with HTTP 200.
	e := errCode(t, markReadyErr(t, ok(obj{"data": obj{"markPullRequestReadyForReview": nil}, "errors": arr{obj{"type": "FORBIDDEN", "message": "Ada does not have permission"}}})))
	if e.Code != "SANDBOX" || !strings.Contains(e.Message, "Ada does not have permission") {
		t.Fatal(e)
	}
	// Any other GraphQL error.
	e = errCode(t, markReadyErr(t, ok(obj{"errors": arr{obj{"type": "NOT_FOUND", "message": "Could not resolve"}}})))
	if e.Code != "GITHUB_ERR" || !strings.Contains(e.Message, "Could not resolve") {
		t.Fatal(e)
	}
}

func TestMarkReadyForReviewNeedsTheMutationToReportThePROutOfDraft(t *testing.T) {
	for _, body := range []obj{
		{"data": obj{"markPullRequestReadyForReview": nil}},
		{},
		{"data": obj{"markPullRequestReadyForReview": obj{"pullRequest": obj{"isDraft": true}}}},
	} {
		if e := errCode(t, markReadyErr(t, ok(body))); e.Code != "GITHUB_ERR" || !strings.Contains(e.Message, "for a greenlight") {
			t.Error(body, e)
		}
	}
}

func TestMarkReadyForReviewMapsPermissionErrorTypesToSandbox(t *testing.T) {
	for _, kind := range []string{"FORBIDDEN", "INSUFFICIENT_SCOPES"} {
		if e := errCode(t, markReadyErr(t, ok(obj{"errors": arr{obj{"type": kind, "message": "nope"}}}))); e.Code != "SANDBOX" || e.Status != 403 {
			t.Error(kind, e)
		}
	}
}

func TestMarkReadyForReviewHTTPErrorsSayWhatFailed(t *testing.T) {
	for _, status := range []int{403, 422, 502} {
		m := errCode(t, markReadyErr(t, reply(status, obj{"message": "nope"}))).Message
		if !strings.Contains(m, "for a greenlight") || strings.Contains(m, "push access") || strings.Contains(m, "share this change") {
			t.Error(status, m)
		}
	}
}

func TestMarkReadyForReviewReturnsAnOpenStatusEvenIfTheRereadLagsOrFails(t *testing.T) {
	okReady := obj{"data": obj{"markPullRequestReadyForReview": obj{"pullRequest": obj{"isDraft": false}}}}
	// REST still reports the PR as a draft right after the GraphQL write.
	base := oneOpenPull(t, true, map[string]http.HandlerFunc{"POST /graphql": ok(okReady)})
	st, err := statusAuth(t, base).MarkReadyForReview("acme/site", "content/launch-week")
	if err != nil || st.State != PrOpen || st.Number != 4 {
		t.Fatal(st, err)
	}

	// The follow-up status read fails outright.
	base = routes(t, map[string]http.HandlerFunc{
		"GET /repos/acme/site/pulls": func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("state") == "all" {
				jsonReply(w, 502, obj{"message": "boom"})
				return
			}
			jsonReply(w, 200, arr{obj{"number": 4, "node_id": "PR_abc", "html_url": "https://github.com/acme/site/pull/4", "title": "Launch week", "draft": true, "state": "open"}})
		},
		"POST /graphql": ok(okReady),
	})
	st, err = statusAuth(t, base).MarkReadyForReview("acme/site", "content/launch-week")
	if err != nil || !reflect.DeepEqual(*st, PrStatus{Number: 4, URL: "https://github.com/acme/site/pull/4", State: PrOpen, Checks: ChecksNone}) {
		t.Fatal(st, err)
	}
}

// mergeEndpoint: oneOpenPull, no reviews, and pulls/4/merge recording each body and answering
// status / response.
func mergeEndpoint(t *testing.T, status int, response obj, seen *recorder) string {
	return oneOpenPull(t, false, map[string]http.HandlerFunc{
		"GET /repos/acme/site/pulls/4/reviews": ok(arr{}),
		"PUT /repos/acme/site/pulls/4/merge": func(w http.ResponseWriter, r *http.Request) {
			seen.add(decodeBody(t, r))
			jsonReply(w, status, response)
		},
	})
}

func TestMergePRRefusesASentBackChangeWithoutMerging(t *testing.T) {
	var seen recorder
	base := oneOpenPull(t, false, map[string]http.HandlerFunc{
		"GET /repos/acme/site/pulls/4/reviews": ok(arr{obj{"user": obj{"login": "alan"}, "state": "CHANGES_REQUESTED", "commit_id": "abc", "body": "Fix the headline"}}),
		"PUT /repos/acme/site/pulls/4/merge": func(w http.ResponseWriter, r *http.Request) {
			seen.add(decodeBody(t, r))
			jsonReply(w, 200, obj{"merged": true, "sha": "def"})
		},
	})
	_, err := statusAuth(t, base).MergePR("acme/site", "content/launch-week", MergeSquash)
	if e := errCode(t, err); e.Status != 409 || e.Message != "A reviewer sent this change back." || len(seen.all()) != 0 {
		t.Fatal(e, seen.all())
	}
}

func TestMergePRMergesOpenPull(t *testing.T) {
	var seen recorder
	base := mergeEndpoint(t, 200, obj{"merged": true, "message": "Pull Request successfully merged", "sha": "def"}, &seen)
	merged, err := statusAuth(t, base).MergePR("acme/site", "content/launch-week", MergeSquash)
	if err != nil || !reflect.DeepEqual(*merged, PublishResult{Number: 4, URL: "https://github.com/acme/site/pull/4", State: PrMerged, MergeSHA: ptr("def")}) {
		t.Fatal(merged, err)
	}
	// The merge is a PUT on the PR found by head: a squash titled like GitHub's own.
	jsonEq(t, seen.all(), `[{"merge_method":"squash","commit_title":"Launch week (#4)"}]`)
}

func TestMergePRMakesAMergeCommitWhenOrsoJSONAsks(t *testing.T) {
	var seen recorder
	base := mergeEndpoint(t, 200, obj{"merged": true, "sha": "def"}, &seen)
	merged, err := statusAuth(t, base).MergePR("acme/site", "content/launch-week", MergeMerge)
	if err != nil || merged.SquashUnavailable {
		t.Fatal(merged, err)
	}
	jsonEq(t, seen.all(), `[{"merge_method":"merge"}]`)
}

func TestMergePRFallsBackToAMergeCommitWhenSquashIsNotAllowed(t *testing.T) {
	var seen recorder
	base := oneOpenPull(t, false, map[string]http.HandlerFunc{
		"GET /repos/acme/site/pulls/4/reviews": ok(arr{}),
		"PUT /repos/acme/site/pulls/4/merge": func(w http.ResponseWriter, r *http.Request) {
			b := decodeBody(t, r)
			seen.add(b)
			if b["merge_method"] == "squash" {
				jsonReply(w, 405, obj{"message": "Squash merges are not allowed on this repository."})
				return
			}
			jsonReply(w, 200, obj{"merged": true, "sha": "def"})
		},
	})
	merged, err := statusAuth(t, base).MergePR("acme/site", "content/launch-week", MergeSquash)
	if err != nil || !merged.SquashUnavailable || deref(merged.MergeSHA) != "def" {
		t.Fatal(merged, err)
	}
	var methods []any
	for _, b := range seen.all() {
		methods = append(methods, b["merge_method"])
	}
	if !reflect.DeepEqual(methods, []any{"squash", "merge"}) {
		t.Fatal("retried exactly once", methods)
	}
}

func TestOnlyA405NamingTheMergeMethodIsARefusedMethod(t *testing.T) {
	refused := func(status int, message string) bool {
		b, _ := json.Marshal(obj{"message": message})
		return mergeMethodRefused(status, b)
	}
	if !refused(405, "Squash merges are not allowed on this repository.") ||
		!refused(405, "Merge method squash is not allowed on this repository") ||
		refused(405, "Pull Request is not mergeable") ||
		refused(405, "Base branch was modified. Review and try the merge again.") ||
		refused(422, "Squash merges are not allowed on this repository.") {
		t.Fatal("refused")
	}
}

// assertPlainPublishCopy: none of the words the spec keeps out of writer-facing copy.
func assertPlainPublishCopy(t *testing.T, message string) {
	t.Helper()
	lower := strings.ToLower(message)
	for _, w := range []string{"branch", "commit", "merge", "conflict", "checkout", "clone"} {
		if strings.Contains(lower, w) {
			t.Errorf("%q mentions %s", message, w)
		}
	}
	words := strings.FieldsFunc(lower, func(r rune) bool { return !('a' <= r && r <= 'z' || '0' <= r && r <= '9') })
	for _, w := range words {
		if w == "pr" || w == "main" {
			t.Errorf("%q mentions %s", message, w)
		}
	}
	if strings.Contains(lower, "pull request") {
		t.Errorf("%q mentions pull request", message)
	}
}

// Drafts instead of tasks, F6.5 (#572): a refused merge says GitHub's reason, so the writer
// knows what to fix; one without a message still suggests getting latest.
func TestMergePRSaysGitHubsReasonWhenItRefuses(t *testing.T) {
	for _, status := range []int{405, 409, 422} {
		base := mergeEndpoint(t, status, obj{"message": "At least 1 approving review is required by reviewers with write access."}, &recorder{})
		_, err := statusAuth(t, base).MergePR("acme/site", "content/launch-week", MergeSquash)
		e := errCode(t, err)
		if e.Code != "CONFLICT" || e.Status != 409 || e.Reason != "merge_refused" ||
			e.Message != "Couldn't publish. GitHub says: At least 1 approving review is required by reviewers with write access." {
			t.Error(status, e)
		}
	}
	base := mergeEndpoint(t, 405, obj{}, &recorder{})
	_, err := statusAuth(t, base).MergePR("acme/site", "content/launch-week", MergeSquash)
	if e := errCode(t, err); e.Reason != "merge_refused" || e.Message != "Couldn't publish. Get latest, then try again." {
		t.Error(e)
	}
}

func TestMergePRAsksAnOwnerForPermission(t *testing.T) {
	base := mergeEndpoint(t, 403, obj{"message": "Resource not accessible by integration"}, &recorder{})
	_, err := statusAuth(t, base).MergePR("acme/site", "content/launch-week", MergeSquash)
	e := errCode(t, err)
	if e.Code != "SANDBOX" || e.Status != 403 || !strings.Contains(e.Message, "Ask an owner") {
		t.Fatal(e)
	}
	assertPlainPublishCopy(t, e.Message)
}

func TestMergePRWithoutAnOpenPullSaysShareFirst(t *testing.T) {
	base := routes(t, map[string]http.HandlerFunc{"GET /repos/acme/site/pulls": ok(arr{})})
	_, err := statusAuth(t, base).MergePR("acme/site", "content/launch-week", MergeSquash)
	e := errCode(t, err)
	if e.Code != "ENOENT" || !strings.HasPrefix(e.Message, "Couldn't publish") {
		t.Fatal(e)
	}
	assertPlainPublishCopy(t, e.Message)
}

func TestGraphqlEndpointFollowsTheRestAPIBase(t *testing.T) {
	for api, want := range map[string]string{
		"https://api.github.com":      "https://api.github.com/graphql",
		"https://ghe.acme.dev/api/v3": "https://ghe.acme.dev/api/graphql",
		"http://127.0.0.1:9":          "http://127.0.0.1:9/graphql",
	} {
		if got := graphqlURL(api); got != want {
			t.Errorf("%s: %s", api, got)
		}
	}
}

// Not a Rust test: the e2e stub's environment reaches the config like `orso serve`'s flags.
func TestConfigFromEnvReadsTheE2EOverrides(t *testing.T) {
	// A custom API host with no client ID gets none: orso's github.com app can't sign in there.
	if cfg := ConfigFromEnv(func(k string) string {
		return map[string]string{"ORSO_GITHUB_API_URL": "https://ghe.example/api/v3"}[k]
	}); cfg.ClientID != "" {
		t.Fatal(cfg)
	}
	env := map[string]string{"ORSO_GITHUB_CLIENT_ID": "cid", "ORSO_GITHUB_API_URL": "http://stub", "ORSO_GITHUB_GIT_URL": "file:///git", "ORSO_GITHUB_CACHE_TTL_MS": "0"}
	cfg := ConfigFromEnv(func(k string) string { return env[k] })
	if cfg.ClientID != "cid" || cfg.APIURL != "http://stub" || cfg.WebURL != "http://stub" || cfg.GitURL != "file:///git" || cfg.GetCacheTTL != 0 {
		t.Fatal(cfg)
	}
	env["ORSO_GITHUB_WEB_URL"] = "http://web"
	if cfg = ConfigFromEnv(func(k string) string { return env[k] }); cfg.WebURL != "http://web" {
		t.Fatal(cfg)
	}
	// Unset: the defaults with orso's own client ID, and the device flow on https://github.com,
	// not the API host.
	want := DefaultConfig()
	want.ClientID, want.AppSlug = "Iv23li4VaFpvRceC7Baa", "orso-integration"
	if cfg = ConfigFromEnv(func(string) string { return "" }); cfg != want {
		t.Fatal(cfg)
	}
}

// F1.4, F1.6 and F3 wiring: the Mac app runs orso's own app and its slug together by default; a
// custom API host or client ID gets no slug unless the environment names one.
func TestConfigFromEnvReadsTheAppSlug(t *testing.T) {
	from := func(env map[string]string) Config { return ConfigFromEnv(func(k string) string { return env[k] }) }
	if cfg := from(nil); cfg.ClientID != "Iv23li4VaFpvRceC7Baa" || cfg.AppSlug != "orso-integration" {
		t.Fatal(cfg)
	}
	if cfg := from(map[string]string{"ORSO_GITHUB_API_URL": "https://ghe.example/api/v3"}); cfg.ClientID != "" || cfg.AppSlug != "" {
		t.Fatal(cfg)
	}
	if cfg := from(map[string]string{"ORSO_GITHUB_CLIENT_ID": "cid"}); cfg.ClientID != "cid" || cfg.AppSlug != "" {
		t.Fatal(cfg)
	}
	if cfg := from(map[string]string{"ORSO_GITHUB_CLIENT_ID": "cid", "ORSO_GITHUB_APP_SLUG": "myslug"}); cfg.AppSlug != "myslug" {
		t.Fatal(cfg)
	}
}

// Not a Rust test: wrangler.toml parsing for ProjectWorkerName.
func TestWorkerNameFromWranglerReadsTheQuotedName(t *testing.T) {
	dir, site := t.TempDir(), t.TempDir()
	if _, ok := ProjectWorkerName(dir, func(string) (string, error) { return site, nil }); ok {
		t.Fatal("no wrangler.toml")
	}
	_ = os.WriteFile(filepath.Join(site, "wrangler.toml"), []byte("# name = \"x\"\nname = 'astro-marketing'\nmain = \"a\"\n"), 0o644)
	if n, ok := ProjectWorkerName(dir, func(string) (string, error) { return site, nil }); !ok || n != "astro-marketing" {
		t.Fatal(n)
	}
}

func TestGetsThroughGhAreReusedWhileFreshAndForgottenAfterAWrite(t *testing.T) {
	dir := t.TempDir()
	auth := ghWithAPI(t, dir, "echo '[]'")
	list := func() {
		t.Helper()
		if pulls, err := auth.OpenTaskPulls("acme/site", nil, "main"); err != nil || len(pulls) != 0 {
			t.Fatal(pulls, err)
		}
	}
	gets := func() int { return strings.Count(readFile(t, filepath.Join(dir, "gh.calls")), "--method GET") }
	list()
	list()
	if n := gets(); n != 1 {
		t.Fatalf("%d GETs for two lists", n)
	}
	var v any
	if err := auth.apiJSON(http.MethodPost, "/repos/acme/site/pulls", map[string]any{}, &v); err != nil {
		t.Fatal(err)
	}
	list()
	if n := gets(); n != 2 {
		t.Fatalf("%d GETs after a write", n)
	}
}
