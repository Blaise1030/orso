package server

// Ports of tests/changes/remote_tasks.rs rows run through the real wails/github task-PR filter,
// against the fake GitHub REST server of changes_port_test.go.

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Blaise1030/orso/wails/changes"
)

func changesListURL(p *changesProject) string { return "/api/changes?project=" + p.id }

func changesSetPRLabels(t *testing.T, p *changesProject, labels string) {
	if err := os.WriteFile(filepath.Join(p.dir, "orso.yml"), []byte("prLabels: ["+labels+"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Port of tests/changes/remote_tasks.rs::list_adds_a_remote_row_for_each_task_pr_with_no_local_branch.
func TestRealGithubListAddsARemoteRowForEachTaskPRWithNoLocalBranch(t *testing.T) {
	p := changesRemoteTasksProject(t, "")
	draft := changesTaskPR(3, "Draft notes", "content/draft-notes", "d")
	draft["draft"] = true
	launch := changesTaskPR(2, "Launch", "content/launch", changesGit(t, p.dir, "rev-parse", "content/launch"))
	launch["user"] = map[string]any{"login": "ada"} // the signed-in user's own PR, as in Rust
	p.gh.set(false,
		changesTaskPR(1, "Fix the typo", "content/fix-typo", "f"),
		launch,
		draft,
		changesTaskPR(4, "Feature", "feature/x", "x"))
	s, v := p.call(t, "GET", changesListURL(p), nil)
	if s != 200 || !slices.Equal(changesBranches(v), []string{"content/launch", "content/fix-typo", "content/draft-notes", "feature/x"}) {
		t.Fatal(s, v)
	}
	rows := v["changes"].([]any)
	first := rows[0].(map[string]any)
	if _, remote := first["remote"]; first["prState"] != "open" || remote {
		t.Fatalf("the local change's row: %v", first)
	}
	if b, _ := json.Marshal(rows[1]); string(b) != `{"branch":"content/fix-typo","prState":"open","remote":true,"title":"Fix the typo"}` {
		t.Fatalf("remote row: %s", b)
	}
	if r := rows[2].(map[string]any); r["remote"] != true || r["prState"] != "draft" {
		t.Fatalf("draft row: %v", r)
	}
}

// Port of tests/changes/remote_tasks.rs::switch_remote_fetches_with_the_signed_in_token.
// The real GitHub git auth (GitAuthEnv of the signed-in session) must reach the git host.
func TestRealGithubSwitchRemoteFetchesWithTheSignedInToken(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Header.Get("Authorization"))
		mu.Unlock()
		w.WriteHeader(404)
	}))
	defer host.Close()
	p := changesRemoteTasksProject(t, host.URL)
	changesGit(t, p.dir, "remote", "set-url", "origin", host.URL+"/acme/site.git")
	p.gh.set(false, changesTaskPR(1, "Fix the typo", "content/fix-typo", "f"))

	s, v := p.call(t, "POST", "/api/changes/content%2Ffix-typo/switch", map[string]any{"project": p.id, "remote": true})
	e, _ := v["error"].(map[string]any)
	msg, _ := e["message"].(string)
	if s == 200 || !strings.Contains(msg, "content/fix-typo") {
		t.Fatal(s, v)
	}
	if p.current(t) != "content/launch" || changesRefExists(p.dir, "refs/heads/content/fix-typo") {
		t.Fatal("the failed pick-up moved the checkout")
	}
	expected := "basic " + base64.StdEncoding.EncodeToString([]byte("x-access-token:tok"))
	mu.Lock()
	defer mu.Unlock()
	if len(seen) == 0 {
		t.Fatal("git never reached the host")
	}
	for _, a := range seen {
		if !strings.EqualFold(a, expected) {
			t.Fatalf("git sent %q, want %q (all: %q)", a, expected, seen)
		}
	}
}

// Port of tests/changes/remote_tasks.rs::list_offers_prs_with_the_projects_labels_on_any_branch.
func TestRealGithubListOffersPRsWithTheProjectsLabelsOnAnyBranch(t *testing.T) {
	p := changesRemoteTasksProject(t, "")
	changesSetPRLabels(t, p, "content, review")
	p.gh.set(false,
		changesLabelledPR(1, "feature/a", "Content"),
		changesLabelledPR(2, "feature/b", "REVIEW"),
		changesLabelledPR(3, "feature/c", "orso"),
		changesLabelledPR(4, "main", "content"))
	if s, v := p.call(t, "GET", changesListURL(p), nil); s != 200 || !slices.Equal(changesBranches(v), []string{"content/launch", "feature/a", "feature/b"}) {
		t.Fatal(s, v)
	}
}

// Port of tests/changes/remote_tasks.rs::list_with_no_labels_offers_content_heads_only.
func TestRealGithubListWithNoLabelsOffersContentHeadsOnly(t *testing.T) {
	p := changesRemoteTasksProject(t, "")
	changesSetPRLabels(t, p, "")
	p.gh.set(false, changesLabelledPR(1, "feature/a", "orso"), changesLabelledPR(2, "content/fix-typo"))
	if s, v := p.call(t, "GET", changesListURL(p), nil); s != 200 || !slices.Equal(changesBranches(v), []string{"content/launch", "content/fix-typo"}) {
		t.Fatal(s, v)
	}
}

// Port of tests/changes/remote_tasks.rs::switch_remote_picks_up_a_labelled_pr_on_any_branch.
func TestRealGithubSwitchRemotePicksUpALabelledPROnAnyBranch(t *testing.T) {
	p := changesRemoteTasksProject(t, "")
	changesPushTeammateBranch(t, p, "feature/x", "feature.md")
	p.gh.set(false, changesTaskPR(7, "Feature X", "feature/x", "x"))

	s, v := p.call(t, "POST", "/api/changes/feature%2Fx/switch", map[string]any{"project": p.id, "remote": true})
	if b, _ := json.Marshal(v); s != 200 || string(b) != `{"branch":"feature/x","title":"Feature X"}` {
		t.Fatal(s, v)
	}
	if p.current(t) != "feature/x" {
		t.Fatal(p.current(t))
	}
	active := "/api/changes/active?project=" + p.id
	if s, v := p.call(t, "GET", active, nil); s != 200 || v["title"] != "Feature/x" {
		t.Fatal(s, v)
	}
	p.gh.set(true)
	if s, v := p.call(t, "GET", active, nil); s != 200 || v["branch"] != "feature/x" {
		t.Fatal("without GitHub:", s, v)
	}
	p.gh.set(false, changesTaskPR(7, "Feature X", "feature/x", "x"))
	_, v = p.call(t, "GET", changesListURL(p), nil)
	var row map[string]any
	for _, r := range v["changes"].([]any) {
		if r.(map[string]any)["branch"] == "feature/x" {
			row = r.(map[string]any)
		}
	}
	if row == nil {
		t.Fatalf("feature/x not listed: %v", v)
	}
	if _, remote := row["remote"]; remote {
		t.Fatalf("still a remote row: %v", v)
	}
}

// Port of tests/changes/remote_tasks.rs::switch_remote_refuses_a_branch_whose_pr_lacks_the_projects_labels.
func TestRealGithubSwitchRemoteRefusesABranchWhosePRLacksTheProjectsLabels(t *testing.T) {
	p := changesRemoteTasksProject(t, "")
	changesPushTeammateBranch(t, p, "feature/z", "z.md")
	p.gh.set(false, changesLabelledPR(9, "feature/z", "wip"))
	if s, v := p.call(t, "POST", "/api/changes/feature%2Fz/switch", map[string]any{"project": p.id, "remote": true}); s != 400 {
		t.Fatal(s, v)
	}
	if p.current(t) != "content/launch" || changesRefExists(p.dir, "refs/heads/feature/z") ||
		changesRefExists(p.dir, "refs/remotes/origin/feature/z") || changesMarked(p.dir, "feature/z") {
		t.Fatal("feature/z was fetched, checked out or marked")
	}
}

// Port of tests/changes/remote_tasks.rs::main_in_any_letter_case_is_never_a_task.
// Rust also calls pick_up(work, "Main") directly; wails/changes/remote_tasks_test.go::TestMainInAnyLetterCaseIsNeverATask covers that half.
func TestRealGithubMainInAnyLetterCaseIsNeverATask(t *testing.T) {
	p := changesRemoteTasksProject(t, "")
	p.gh.set(false, changesTaskPR(5, "Main", "Main", "m"), changesTaskPR(6, "MAIN", "MAIN", "n"))
	if s, v := p.call(t, "GET", changesListURL(p), nil); s != 200 || !slices.Equal(changesBranches(v), []string{"content/launch"}) {
		t.Fatal(s, v)
	}
	if s, v := p.call(t, "POST", "/api/changes/Main/switch", map[string]any{"project": p.id, "remote": true}); s != 400 {
		t.Fatal(s, v)
	}
	if p.current(t) != "content/launch" || changesMarked(p.dir, "Main") {
		t.Fatal("Main was picked up")
	}
	changesGit(t, p.dir, "config", "branch.Main.orsoTask", "true")
	if changes.IsTaskBranch(p.dir, "Main") || changes.IsTaskBranch(p.dir, "MAIN") {
		t.Fatal("a marked letter case of main is a task")
	}
}
