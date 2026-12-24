package changes

// Drafts instead of tasks, F6 (#572): the pull request title the writer confirms, GitHub's reason
// when it refuses a merge, and whether main is protected.

import (
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

// publishGitHub opens pull requests (recording their titles), merges or refuses, and answers
// main's protection.
type publishGitHub struct {
	fakeGitHub
	titles     []string
	mergeErr   error
	protection BranchProtection
	lookups    atomic.Int64
}

func (g *publishGitHub) CreateDraftPR(repo, branch, _, title, _ string, _ []string) (*PullRequest, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.titles = append(g.titles, title)
	n := uint64(len(g.pulls) + 1)
	g.pulls = append(g.pulls, fakePR{Number: n, Title: title, Branch: branch})
	return &PullRequest{Number: n, HTMLURL: fmt.Sprintf("https://github.com/%s/pull/%d", repo, n), Title: title}, nil
}

func (g *publishGitHub) MergePR(repo, _, _ string) (*PublishResult, error) {
	if g.mergeErr != nil {
		return nil, g.mergeErr
	}
	return &PublishResult{Number: 1, URL: "https://github.com/" + repo + "/pull/1", State: PRMerged}, nil
}

func (g *publishGitHub) MainProtection(string, string) BranchProtection {
	g.lookups.Add(1)
	return g.protection
}

func publishProject(t *testing.T) (*ghProject, *publishGitHub) {
	p := newGHProject(t)
	gh := &publishGitHub{fakeGitHub: fakeGitHub{signedIn: true}}
	p.svc.GitHub = gh
	return p, gh
}

// F6.1: the title the writer confirmed names the pull request share and publish open.
func TestShareAndPublishOpenThePullRequestWithTheConfirmedTitle(t *testing.T) {
	for _, action := range []string{"share", "publish"} {
		t.Run(action, func(t *testing.T) {
			p, gh := publishProject(t)
			s, v := p.call("POST", "/api/changes/content%2Flaunch/"+action, map[string]any{"project": "site", "title": "  Spring launch "})
			if s != 200 || len(gh.titles) != 1 || gh.titles[0] != "Spring launch" {
				t.Fatal(s, v, gh.titles)
			}
		})
	}
}

// Share preview sends no title: the pull request is named after the draft, as before.
func TestShareWithoutATitleNamesThePullRequestAfterTheDraft(t *testing.T) {
	p, gh := publishProject(t)
	if s, v := p.call("POST", "/api/changes/content%2Flaunch/share", map[string]any{"project": "site"}); s != 200 || gh.titles[0] != "Launch" {
		t.Fatal(s, v, gh.titles)
	}
}

// F6.5: GitHub's reason comes back with the pull request's address, and the draft stays.
func TestARefusedMergeAnswersGitHubsReasonAndThePullRequest(t *testing.T) {
	p, gh := publishProject(t)
	reason := `Couldn't publish. GitHub says: Required status check "build" is failing.`
	gh.mergeErr = platform.Conflict(reason).WithReason("merge_refused")

	s, v := p.call("POST", "/api/changes/content%2Flaunch/publish", map[string]any{"project": "site", "title": "Launch"})
	e, _ := v["error"].(map[string]any)
	if s != 409 || e["message"] != reason || e["reason"] != "merge_refused" ||
		toJSON(e["details"]) != `[{"message":"https://github.com/acme/site/pull/1","path":["prUrl"]}]` {
		t.Fatal(s, v)
	}
	if !refExists(p.dir, "refs/heads/content/launch") || current(t, p.dir) != "content/launch" {
		t.Fatal("the draft must stay")
	}
}

// F6.2, F6.3: the draft list says whether main is protected; "can't tell" reads as not protected.
func TestListSaysWhetherMainIsProtected(t *testing.T) {
	for _, c := range []struct {
		protection BranchProtection
		want       bool
	}{{Protected, true}, {Unprotected, false}, {ProtectionUnknown, false}} {
		p, gh := publishProject(t)
		gh.protection = c.protection
		if s, v := p.call("GET", "/api/changes?project=site", nil); s != 200 || v["mainProtected"] != c.want {
			t.Fatal(c.protection, s, v)
		}
	}
}

// Listing drafts doesn't ask GitHub every time: a known answer is remembered (the protection
// hint on share uses it too); "can't tell" is asked again.
func TestMainProtectionIsRememberedOnlyWhenGitHubAnswered(t *testing.T) {
	p, gh := publishProject(t)
	gh.protection = Protected
	p.call("GET", "/api/changes?project=site", nil)
	p.call("GET", "/api/changes?project=site", nil)
	p.call("POST", "/api/changes/content%2Flaunch/share", map[string]any{"project": "site"})
	if n := gh.lookups.Load(); n != 1 {
		t.Fatal("lookups", n)
	}

	p, gh = publishProject(t)
	p.call("GET", "/api/changes?project=site", nil)
	p.call("GET", "/api/changes?project=site", nil)
	if n := gh.lookups.Load(); n != 2 {
		t.Fatal("lookups", n)
	}
}

// GitHub caps a pull request title at 256 characters: a longer one is refused before anything is
// pushed, with a plain reason instead of GitHub's generic failure.
func TestATitleOverGitHubsLimitIsRefusedBeforePushing(t *testing.T) {
	for _, action := range []string{"share", "publish"} {
		t.Run(action, func(t *testing.T) {
			p, gh := publishProject(t)
			commitFile(t, p.dir, "more.md", "more\n", "checkpoint: more.md")
			before := rev(t, p.remote, "refs/heads/content/launch")
			s, v := p.call("POST", "/api/changes/content%2Flaunch/"+action, map[string]any{"project": "site", "title": strings.Repeat("é", 257)})
			if s != 400 || len(gh.titles) != 0 || rev(t, p.remote, "refs/heads/content/launch") != before {
				t.Fatal(s, v, gh.titles)
			}
			if s, v := p.call("POST", "/api/changes/content%2Flaunch/share", map[string]any{"project": "site", "title": strings.Repeat("é", 256)}); s != 200 {
				t.Fatal(s, v)
			}
		})
	}
}
