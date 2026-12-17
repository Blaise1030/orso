package review

// Ports of the src/review/http.rs route tests. Rust runs them against a mock GitHub REST server;
// here the same fixture data sits behind a fake GitHub (the REST mapping is the github port's).

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

type pull struct {
	author, state string
	draft         bool
	labels        []string
}

// pulls is the mock's /repos/acme/site/pulls/{n}.
func pullOf(n uint64) pull {
	orso := []string{"orso"}
	switch n {
	case 7, 12, 13:
		return pull{"bob", "open", false, orso}
	case 8:
		return pull{"ADA", "open", false, orso}
	case 9:
		return pull{"bob", "closed", false, orso}
	case 11:
		return pull{"bob", "open", false, nil}
	}
	return pull{"bob", "open", true, orso}
}

type fakeGitHub struct {
	push    bool
	mu      sync.Mutex
	reviews []map[string]string
	commits int
	cleaned chan string
}

func (f *fakeGitHub) SignedInLogin() (string, error) { return "ada", nil }
func (f *fakeGitHub) CanPush(string) (bool, error)   { return f.push, nil }
func (f *fakeGitHub) GitEnv() ([]string, error)      { return nil, nil }
func (f *fakeGitHub) WorkerName(string) string       { return "" }
func (f *fakeGitHub) LiveURL(string, string, string) (string, error) {
	return "https://site.test/", nil
}

func row(n uint64, p pull, me string, comments int, state string) map[string]any {
	var labels []map[string]string
	for _, l := range p.labels {
		labels = append(labels, map[string]string{"name": l, "color": ""})
	}
	return map[string]any{"number": n, "author": p.author, "mine": strings.EqualFold(p.author, me),
		"headSha": fmt.Sprintf("h%d", n), "labels": labels, "comments": comments, "state": state,
		"draft": p.draft, "checksPassed": 0, "checksTotal": 0}
}

func hasLabel(p pull, labels []string) bool {
	for _, l := range p.labels {
		for _, w := range labels {
			if strings.EqualFold(l, w) {
				return true
			}
		}
	}
	return false
}

func (f *fakeGitHub) ReviewInbox(repo string, labels []string, me string) (Inbox, error) {
	var rows []map[string]any
	for _, n := range []uint64{7, 8, 9} {
		p := pullOf(n)
		p.author = map[uint64]string{7: "bob", 8: "ada", 9: "carol"}[n]
		c := 0
		if n == 7 {
			c = 3
		}
		rows = append(rows, row(n, p, me, c, "open"))
	}
	return Inbox{rows, []uint64{7, 8, 9}}, nil
}

func (f *fakeGitHub) ClosedReviews(repo string, labels []string, me string) (Closed, error) {
	var rows []map[string]any
	for _, c := range []struct {
		n     uint64
		p     pull
		state string
		cmts  int
	}{{20, pull{"bob", "closed", false, []string{"orso"}}, "merged", 1},
		{21, pull{"bob", "closed", false, []string{"release"}}, "closed", 0},
		{22, pull{"cy", "closed", false, []string{"orso"}}, "closed", 0}} {
		if hasLabel(c.p, labels) {
			rows = append(rows, row(c.n, c.p, me, c.cmts, c.state))
		}
	}
	return Closed{rows, false}, nil
}

func (f *fakeGitHub) ReviewDetail(repo string, n uint64, me string) (Detail, error) {
	p := pullOf(n)
	view := row(n, p, me, 0, p.state)
	view["description"], view["open"], view["merged"] = "why", p.state == "open", false
	return Detail{View: view, Author: p.author, HeadSha: fmt.Sprintf("h%d", n), Open: p.state == "open",
		Draft: p.draft, Labels: p.labels, Branch: "feature"}, nil
}

func (f *fakeGitHub) Conversation(string, uint64) (any, error) {
	return map[string]any{"items": []map[string]any{{"kind": "comment", "id": 1, "author": "carol",
		"at": "2026-01-02T00:00:00Z", "body": "Nice", "url": "c1"}}, "checks": []any{}, "reviewers": []any{}}, nil
}

func (f *fakeGitHub) AddComment(_ string, _ uint64, body string) (any, error) {
	return map[string]any{"kind": "comment", "id": 2, "author": "ada", "at": "2026-01-03T00:00:00Z", "body": body, "url": "c2"}, nil
}

func headMoved(n uint64, sha string) error {
	if sha != fmt.Sprintf("h%d", n) {
		return platform.Conflict("This change has new commits since you opened it").WithReason("head_moved")
	}
	return nil
}

func (f *fakeGitHub) EnsureHead(_ string, n uint64, sha string) error { return headMoved(n, sha) }

func (f *fakeGitHub) SubmitReviewEvent(_ string, n uint64, sha, event, body string) error {
	if err := headMoved(n, sha); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reviews = append(f.reviews, map[string]string{"event": event, "commit_id": sha, "body": body})
	return nil
}

func (f *fakeGitHub) reviewWith(text string) map[string]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.reviews {
		if strings.Contains(r["body"], text) {
			return r
		}
	}
	return nil
}

func (f *fakeGitHub) CommitFilesToBranch(repo, branch, msg string, files []File) (string, error) {
	f.mu.Lock()
	f.commits++
	f.mu.Unlock()
	if branch != AssetsBranch {
		return "", errors.New("wrong branch " + branch)
	}
	return "commits-sha", nil
}

func (f *fakeGitHub) RawBlobURL(repo, commit, path string) string {
	return "https://github.test/" + repo + "/blob/" + commit + "/" + path + "?raw=true"
}

func (f *fakeGitHub) RawFile(repo, sha, path string) ([]byte, error) {
	// One real PNG and one file whose bytes are not an image.
	if strings.Contains(path, "0f8fad5b") {
		return []byte("\x89PNG\r\n\x1a\nIHDR"), nil
	}
	return []byte("<svg onload=alert(1)>"), nil
}

func (f *fakeGitHub) CleanReviewAssets(repo, branch string, keep func(uint64) bool) error {
	if f.cleaned != nil {
		f.cleaned <- fmt.Sprintf("%s keep9=%v keep20=%v", repo, keep(9), keep(20))
	}
	return nil
}

func (f *fakeGitHub) PreviewURL(repo, sha string) (string, error) {
	if sha == "h7" {
		return "https://pr-7.site.test/", nil
	}
	return "", nil
}

func (f *fakeGitHub) DeployState(repo, sha string) string {
	switch sha {
	case "h12":
		return DeployBuilding
	case "h13":
		return DeployFailed
	}
	return DeployUnknown
}

type env struct {
	srv  *httptest.Server
	gh   *fakeGitHub
	work string
	head string
	// framed: the (project, change, deployment URL) of each Frame call.
	framed *[]string
	// frameErr, when set, is what Frame fails with.
	frameErr *error
}

// setup: signed in as ada, project "site" cloned from a local origin (refs/pull/7/head), and
// "local" without a GitHub remote.
func setup(t *testing.T, push bool) *env {
	work, head := fixture(t)
	gh := &fakeGitHub{push: push}
	mux := http.NewServeMux()
	framed, frameErr := &[]string{}, new(error)
	Register(mux, Deps{
		Projects: platform.ProjectMap{"site": {Dir: work, Repo: "acme/site"}, "local": {Dir: work}},
		GitHub:   gh,
		Frame: func(_ *http.Request, project string, n uint64, deploy string) (string, error) {
			*framed = append(*framed, fmt.Sprintf("%s %d %s", project, n, deploy))
			if *frameErr != nil {
				return "", *frameErr
			}
			return "http://127.0.0.1:5999/?t=abc", nil
		},
		Labels: func(string) []string { return []string{"orso"} },
		Scope:  func(string) string { return "site/" },
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &env{srv, gh, work, head, framed, frameErr}
}

func (e *env) do(t *testing.T, method, path string, body any) (*http.Response, []byte) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = strings.NewReader(string(b))
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, r)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, b
}

func (e *env) json(t *testing.T, method, path string, body any) (int, map[string]any) {
	t.Helper()
	res, b := e.do(t, method, path, body)
	var v map[string]any
	if len(b) > 0 {
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatalf("%s: %s", path, b)
		}
	}
	return res.StatusCode, v
}

func errOf(v map[string]any) map[string]any { e, _ := v["error"].(map[string]any); return e }

const pngB64 = "iVBORw0KGgpyZXN0" // \x89PNG\r\n\x1a\n + "rest"

func shotsReq(event, body, head string, items any) map[string]any {
	return map[string]any{"event": event, "body": body, "headSha": head, "items": items}
}

func TestScreenshotCommentsBecomeOneReviewWithTheirImages(t *testing.T) {
	e := setup(t, false) // commenting needs no push access
	st, _ := e.json(t, "POST", "/api/projects/site/reviews/7/review-with-shots", shotsReq("COMMENT", "A few things", "h7", []any{
		map[string]any{"note": "Hero is cut off", "path": "/pricing", "side": "change", "viewport": "mobile 390px",
			"imageBase64": pngB64, "mime": "image/png", "area": map[string]any{"x": 12.2, "y": 1800, "width": 300, "height": 120.6}},
		map[string]any{"note": "Old copy", "path": "/", "side": "live", "viewport": "desktop"},
	}))
	if st != 204 {
		t.Fatal(st)
	}
	sent := e.gh.reviewWith("A few things")
	if sent == nil || sent["event"] != "COMMENT" || sent["commit_id"] != "h7" {
		t.Fatal(sent)
	}
	body := sent["body"]
	for _, want := range []string{"Page: `/pricing` (change, mobile 390px)", "/acme/site/blob/commits-sha/shots/7/", "### 2. Old copy",
		`"x":12`, `"y":1800`, `"w":300`, `"h":121`} {
		if !strings.Contains(body, want) {
			t.Fatal(want, body)
		}
	}
	if !strings.HasPrefix(body, "A few things\n\n### 1. Hero is cut off") || strings.Count(body, "![screenshot]") != 1 ||
		strings.Count(body, "<!-- orso:pin ") != 1 {
		t.Fatal(body)
	}
}

func TestScreenshotReviewsCheckTheHeadAndTheRulesBeforeStoring(t *testing.T) {
	e := setup(t, true)
	note := []any{map[string]any{"note": "x", "path": "/", "side": "change"}}
	path := "/api/projects/site/reviews/%d/review-with-shots"
	st, v := e.json(t, "POST", fmt.Sprintf(path, 7), shotsReq("COMMENT", "moved-head probe", "old", note))
	if st != 409 || errOf(v)["reason"] != "head_moved" || e.gh.reviewWith("moved-head probe") != nil {
		t.Fatal(st, v)
	}
	if st, _ := e.json(t, "POST", fmt.Sprintf(path, 7), shotsReq("REQUEST_CHANGES", " ", "h7", note)); st != 400 {
		t.Fatal(st)
	}
	// Your own change (#8 is ada's) can't be greenlit.
	if _, v := e.json(t, "POST", fmt.Sprintf(path, 8), shotsReq("APPROVE", "", "h8", note)); errOf(v)["message"] != ownChange {
		t.Fatal(v)
	}
	if st, _ := e.json(t, "POST", fmt.Sprintf(path, 7), shotsReq("APPROVE", "greenlight probe", "h7", note)); st != 204 {
		t.Fatal(st)
	}
	if e.gh.reviewWith("greenlight probe")["event"] != "APPROVE" {
		t.Fatal(e.gh.reviews)
	}
	// Nothing had an image: nothing was committed.
	if e.gh.commits != 0 {
		t.Fatal(e.gh.commits)
	}
}

func TestShotsBodyNeedsSerdesRequiredFields(t *testing.T) {
	e := setup(t, true)
	for _, b := range []map[string]any{
		{"event": "COMMENT", "body": "x"},                                                  // no headSha
		{"event": "NOPE", "body": "x", "headSha": "h7"},                                    // bad event
		{"event": "COMMENT", "headSha": "h7", "items": []any{map[string]any{"note": "x"}}}, // no side
	} {
		if st, _ := e.json(t, "POST", "/api/projects/site/reviews/7/review-with-shots", b); st != 400 {
			t.Fatal(b, st)
		}
	}
}

func TestAssetsServeOnlyOrsoImagesWithTheirRealType(t *testing.T) {
	e := setup(t, true)
	q := func(path, sha string) string { return "/api/projects/site/reviews/assets?path=" + path + "&sha=" + sha }
	res, _ := e.do(t, "GET", q("shots/7/2026-11-19/0f8fad5b-d9cb-469f-a165-70867728950e.png", "abc1234"), nil)
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/png" || res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal(res.StatusCode, res.Header)
	}
	for _, c := range [][2]string{
		{"uploads/7/2026-11-19/11111111-d9cb-469f-a165-70867728950e.png", "abc1234"}, // not image bytes
		{".github/workflows/deploy.yml", "abc1234"},
		{"shots/7/2026-11-19/0f8fad5b-d9cb-469f-a165-70867728950e.png", "main"},
	} {
		if res, _ := e.do(t, "GET", q(c[0], c[1]), nil); res.StatusCode != 400 {
			t.Fatal(c, res.StatusCode)
		}
	}
}

func numbers(v map[string]any) []uint64 {
	var out []uint64
	for _, r := range v["reviews"].([]any) {
		out = append(out, uint64(r.(map[string]any)["number"].(float64)))
	}
	return out
}

func TestListReturnsEveryLabelledChangeMarkingYourOwn(t *testing.T) {
	e := setup(t, true)
	_, v := e.json(t, "GET", "/api/projects/site/reviews", nil)
	rows := v["reviews"].([]any)
	if !reflect.DeepEqual(v["labels"], []any{"orso"}) || !reflect.DeepEqual(numbers(v), []uint64{7, 8, 9}) ||
		rows[0].(map[string]any)["author"] != "bob" || rows[0].(map[string]any)["mine"] != false ||
		rows[1].(map[string]any)["mine"] != true || rows[0].(map[string]any)["headSha"] != "h7" {
		t.Fatal(v)
	}
}

func TestListPrunesRefsOfClosedChangesAndTidiesAssets(t *testing.T) {
	e := setup(t, true)
	e.gh.cleaned = make(chan string, 1)
	git(t, e.work, "update-ref", "refs/orso/review/5", "HEAD")
	cleanupMu.Lock()
	delete(lastCleanup, "acme/site")
	cleanupMu.Unlock()
	e.json(t, "GET", "/api/projects/site/reviews", nil)
	if refs(t, e.work, "refs/orso/review/") != "" {
		t.Fatal("ref of #5 kept")
	}
	select {
	case got := <-e.gh.cleaned:
		if got != "acme/site keep9=true keep20=false" {
			t.Fatal(got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("assets not tidied")
	}
}

func TestDetailOfOwnChangeCannotBeDecided(t *testing.T) {
	_, v := setup(t, true).json(t, "GET", "/api/projects/site/reviews/8", nil)
	if v["canDecide"] != false || v["reason"] != ownChange {
		t.Fatal(v)
	}
}

func TestDetailWithoutPushAccessExplainsWhy(t *testing.T) {
	_, v := setup(t, false).json(t, "GET", "/api/projects/site/reviews/7", nil)
	if v["canDecide"] != false || v["reason"] != needsEditAccess || v["description"] != "why" {
		t.Fatal(v)
	}
}

func TestDetailWithPushAccessCanBeDecided(t *testing.T) {
	_, v := setup(t, true).json(t, "GET", "/api/projects/site/reviews/7", nil)
	if r, ok := v["reason"]; v["canDecide"] != true || !ok || r != nil || v["number"] != 7.0 {
		t.Fatal(v)
	}
}

func TestDetailOfAnOpenDraftIsGone(t *testing.T) {
	st, v := setup(t, true).json(t, "GET", "/api/projects/site/reviews/10", nil)
	if st != 404 || errOf(v)["message"] != gone {
		t.Fatal(st, v)
	}
}

func TestDetailOfAClosedLabelledChangeReadsWithoutDecisions(t *testing.T) {
	_, v := setup(t, true).json(t, "GET", "/api/projects/site/reviews/9", nil)
	if v["open"] != false || v["state"] != "closed" || v["canDecide"] != false || v["reason"] != closedChange {
		t.Fatal(v)
	}
}

func TestListRowsCarryLabelsCountsAndState(t *testing.T) {
	_, v := setup(t, true).json(t, "GET", "/api/projects/site/reviews", nil)
	row := v["reviews"].([]any)[0].(map[string]any)
	if row["number"] != 7.0 || !reflect.DeepEqual(row["labels"], []any{map[string]any{"name": "orso", "color": ""}}) ||
		row["comments"] != 3.0 || row["state"] != "open" || row["draft"] != false || row["checksPassed"] != 0.0 ||
		row["checksTotal"] != 0.0 || v["reviews"].([]any)[1].(map[string]any)["comments"] != 0.0 {
		t.Fatal(row)
	}
}

func TestClosedListHasLabelledClosedAndMergedChanges(t *testing.T) {
	_, v := setup(t, true).json(t, "GET", "/api/projects/site/reviews?state=closed", nil)
	rows := v["reviews"].([]any)
	if !reflect.DeepEqual(v["labels"], []any{"orso"}) || !reflect.DeepEqual(numbers(v), []uint64{20, 22}) ||
		rows[0].(map[string]any)["state"] != "merged" || rows[1].(map[string]any)["state"] != "closed" ||
		rows[0].(map[string]any)["comments"] != 1.0 || v["more"] != false {
		t.Fatal(v)
	}
}

func TestProjectWithoutGithubRemoteIsABadRequest(t *testing.T) {
	st, v := setup(t, true).json(t, "GET", "/api/projects/local/reviews", nil)
	if st != 400 || errOf(v)["message"] != "this project has no GitHub remote — open a repository first" {
		t.Fatal(st, v)
	}
}

func TestDiffIsPlainTextWithTheChangedPath(t *testing.T) {
	e := setup(t, true)
	res, b := e.do(t, "GET", "/api/projects/site/reviews/7/diff", nil)
	text := string(b)
	if res.Header.Get("Content-Type") != "text/plain; charset=utf-8" || res.Header.Get("x-head-sha") != e.head ||
		!strings.Contains(text, "a.md") || !strings.Contains(text, "+two") {
		t.Fatal(res.StatusCode, res.Header, text)
	}
}

func decision(d string, comment any, head string) map[string]any {
	return map[string]any{"decision": d, "comment": comment, "headSha": head}
}

func TestSendBackNeedsAComment(t *testing.T) {
	e := setup(t, true)
	for _, c := range []any{nil, "", "  \n "} {
		if st, _ := e.json(t, "POST", "/api/projects/site/reviews/7/decision", decision("send_back", c, "h7")); st != 400 {
			t.Fatal(c, st)
		}
	}
}

func TestDecidingOnYourOwnChangeIsRefused(t *testing.T) {
	st, v := setup(t, true).json(t, "POST", "/api/projects/site/reviews/8/decision", decision("greenlight", nil, "h8"))
	if st != 403 || errOf(v)["message"] != ownChange {
		t.Fatal(st, v)
	}
}

func TestDecidingWithoutPushAccessIsRefused(t *testing.T) {
	st, v := setup(t, false).json(t, "POST", "/api/projects/site/reviews/7/decision", decision("greenlight", nil, "h7"))
	if st != 403 || errOf(v)["message"] != needsEditAccess {
		t.Fatal(st, v)
	}
}

func TestDecidingOnAClosedChangeIsGone(t *testing.T) {
	st, v := setup(t, true).json(t, "POST", "/api/projects/site/reviews/9/decision", decision("greenlight", nil, "h9"))
	if st != 404 || errOf(v)["message"] != gone {
		t.Fatal(st, v)
	}
}

func TestAMovedHeadIsAConflictWithAReason(t *testing.T) {
	st, v := setup(t, true).json(t, "POST", "/api/projects/site/reviews/7/decision", decision("greenlight", nil, "old"))
	if st != 409 || errOf(v)["reason"] != "head_moved" {
		t.Fatal(st, v)
	}
}

func TestADecisionIsPostedAndAnswersNoContent(t *testing.T) {
	e := setup(t, true)
	st, _ := e.json(t, "POST", "/api/projects/site/reviews/7/decision", decision("send_back", " fix it ", "h7"))
	if r := e.gh.reviewWith("fix it"); st != 204 || r["event"] != "REQUEST_CHANGES" || r["body"] != "fix it" {
		t.Fatal(st, r)
	}
}

func preview(t *testing.T, e *env, n int) (int, map[string]any) {
	return e.json(t, "GET", "/api/projects/site/reviews/"+strconv.Itoa(n)+"/preview", nil)
}

// Catches: the frame getting the deployment's own address (no bridge, so a screenshot asks to
// share the screen), or the route taking the target from the client.
func TestPreviewFramesTheHeadsDeploymentThroughTheRemotePreviewOrigin(t *testing.T) {
	e := setup(t, true)
	_, v := preview(t, e, 7)
	want := map[string]any{"state": "ready", "headSha": "h7", "url": "http://127.0.0.1:5999/?t=abc",
		"deployUrl": "https://pr-7.site.test/", "liveUrl": "https://site.test/"}
	if !reflect.DeepEqual(v, want) {
		t.Fatal(v)
	}
	if !reflect.DeepEqual(*e.framed, []string{"site 7 https://pr-7.site.test/"}) {
		t.Fatal(*e.framed)
	}
}

// Catches: a route that falls back to the deployment's own address when its origin can't open
// (the frame would load it with no bridge, outside the proxy).
func TestPreviewThatCannotOpenAnOriginFailsRatherThanFramingTheDeployment(t *testing.T) {
	e := setup(t, true)
	*e.frameErr = platform.IOErr("cannot open a preview port")
	status, body := e.do(t, "GET", "/api/projects/site/reviews/7/preview", nil)
	if status.StatusCode == 200 || strings.Contains(string(body), "pr-7.site.test") {
		t.Fatal(status.StatusCode, string(body))
	}
}

// Catches: an origin opened, or a url shown, for a change with nothing deployed.
func TestPreviewWithNoDeploymentHasNoUrlAndOpensNoOrigin(t *testing.T) {
	e := setup(t, true)
	_, v := preview(t, e, 8)
	if u, ok := v["url"]; !ok || u != "" || v["state"] != "none" || len(*e.framed) != 0 {
		t.Fatal(v, *e.framed)
	}
}

func TestPreviewFollowsTheDeployCheckUntilADeploymentExists(t *testing.T) {
	e := setup(t, true)
	_, building := preview(t, e, 12)
	_, failed := preview(t, e, 13)
	_, none := preview(t, e, 8)
	if building["state"] != "deploying" || building["url"] != "" || building["liveUrl"] != "https://site.test/" ||
		failed["state"] != "failed" || none["state"] != "none" || none["url"] != "" {
		t.Fatal(building, failed, none)
	}
}

func TestConversationIsReadableForAnyLabelledChange(t *testing.T) {
	e := setup(t, true)
	for _, n := range []int{7, 9} {
		_, v := e.json(t, "GET", fmt.Sprintf("/api/projects/site/reviews/%d/conversation", n), nil)
		item := v["items"].([]any)[0].(map[string]any)
		if item["kind"] != "comment" || item["author"] != "carol" {
			t.Fatal(n, v)
		}
	}
	if st, _ := e.json(t, "GET", "/api/projects/site/reviews/11/conversation", nil); st != 404 {
		t.Fatal(st)
	}
}

func TestACommentWithImagesStoresThemAndAppendsTheirLinks(t *testing.T) {
	e := setup(t, false)
	_, v := e.json(t, "POST", "/api/projects/site/reviews/7/comments", map[string]any{"body": "",
		"images": []any{map[string]any{"base64": pngB64, "mime": "image/png", "name": "hero.png"}}})
	text, _ := v["body"].(string)
	if !strings.HasPrefix(text, "![image](") || !strings.Contains(text, "/acme/site/blob/commits-sha/uploads/7/") ||
		!strings.HasSuffix(text, ".png?raw=true)") {
		t.Fatal(v)
	}
}

func TestACommentWithABadImageIsRefusedBeforeAnythingIsStored(t *testing.T) {
	e := setup(t, false)
	st, v := e.json(t, "POST", "/api/projects/site/reviews/7/comments", map[string]any{"body": "look",
		"images": []any{map[string]any{"base64": "PHN2Zz4=", "mime": "image/png", "name": "x.png"}}})
	if m, _ := errOf(v)["message"].(string); st != 400 || !strings.Contains(m, "isn't the image type") || e.gh.commits != 0 {
		t.Fatal(st, v)
	}
}

func TestACommentIsPostedAndComesBackAsATimelineEntry(t *testing.T) {
	_, v := setup(t, false).json(t, "POST", "/api/projects/site/reviews/7/comments", map[string]any{"body": "  Looks good  "})
	if v["kind"] != "comment" || v["author"] != "ada" || v["body"] != "Looks good" {
		t.Fatal(v)
	}
}

func TestABlankCommentOrOneOnAClosedChangeIsRefused(t *testing.T) {
	e := setup(t, true)
	if st, _ := e.json(t, "POST", "/api/projects/site/reviews/7/comments", map[string]any{"body": "  \n "}); st != 400 {
		t.Fatal(st)
	}
	st, v := e.json(t, "POST", "/api/projects/site/reviews/9/comments", map[string]any{"body": "late"})
	if st != 404 || errOf(v)["message"] != gone {
		t.Fatal(st, v)
	}
}

func TestPreviewOfAChangeNotWaitingIsGone(t *testing.T) {
	e := setup(t, true)
	for _, n := range []int{10, 11} { // draft, unlabelled
		if st, v := preview(t, e, n); st != 404 || errOf(v)["message"] != gone {
			t.Fatal(n, st, v)
		}
	}
	// A closed change still answers with whatever deploy it has.
	if _, v := preview(t, e, 9); v["state"] != "none" {
		t.Fatal(v)
	}
}

func TestAMergedChangeTidiesItsImages(t *testing.T) {
	gh := &fakeGitHub{cleaned: make(chan string, 1)}
	bus := &platform.EventBus{}
	cancel := CleanAssetsOnMerge(bus, gh)
	defer cancel()
	bus.Emit(platform.ChangeMerged, map[string]any{"projectId": "p", "repo": "acme/merged", "pr": 20})
	select {
	case got := <-gh.cleaned:
		if got != "acme/merged keep9=true keep20=false" {
			t.Fatal(got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("not tidied")
	}
}
