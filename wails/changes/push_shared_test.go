package changes

// Port of tests/changes/push_shared.rs: GitHub's API is unreachable (the fake fails), git works.

import (
	"path/filepath"
	"strings"
	"testing"
)

func sharedProject(t *testing.T) *ghProject {
	p := newGHProject(t)
	p.gh.set("fail")
	return p
}

// teammateEdits: another writer commits content to file on the shared change.
func (p *ghProject) teammateEdits(t *testing.T, file, content string) {
	mate := filepath.Join(p.tmp, "mate")
	if !exists(mate) {
		gitCLI(t, p.tmp, "clone", "-q", p.remote, "mate")
		gitCLI(t, mate, "config", "user.name", "Grace")
		gitCLI(t, mate, "config", "user.email", "grace@example.com")
	}
	gitCLI(t, mate, "fetch", "-q", "origin")
	gitCLI(t, mate, "checkout", "-q", "-B", "content/launch", "origin/content/launch")
	commitFile(t, mate, file, content, "teammate edit")
	gitCLI(t, mate, "push", "-q", "origin", "content/launch")
}

func (p *ghProject) collide(t *testing.T) {
	p.teammateEdits(t, "README.md", "theirs\n")
	commitFile(t, p.dir, "README.md", "mine\n", "mine")
}

func conflictOf(v map[string]any) map[string]any {
	c, _ := v["conflict"].(map[string]any)
	return c
}

func TestShareOpensACombineSessionForACollidingRemoteChange(t *testing.T) {
	p := sharedProject(t)
	p.collide(t)
	tip := rev(t, p.dir, "refs/heads/content/launch")
	s, v := p.call("POST", "/api/changes/content%2Flaunch/share", map[string]any{"project": "site"})
	c := conflictOf(v)
	if s != 200 || v["branch"] != "content/launch" || c["branch"] != "content/launch" || c["sessionId"] == nil {
		t.Fatal(s, v)
	}
	if rev(t, p.dir, "refs/heads/content/launch") != tip {
		t.Fatal("a collision must leave the change alone")
	}
	if s, v := p.call("GET", "/api/changes/conflicts?project=site", nil); s != 200 || v["sessions"].([]any)[0].(map[string]any)["branch"] != "content/launch" {
		t.Fatal(s, v)
	}
}

func TestPublishOpensACombineSessionInsteadOfFailingThePush(t *testing.T) {
	p := sharedProject(t)
	p.collide(t)
	s, v := p.call("POST", "/api/changes/content%2Flaunch/publish", map[string]any{"project": "site"})
	if pr, has := v["pr"]; s != 200 || !has || pr != nil || conflictOf(v)["branch"] != "content/launch" || conflictOf(v)["sessionId"] == nil {
		t.Fatal(s, v)
	}
}

func TestSharePushesACleanRemoteMergeWithoutASession(t *testing.T) {
	p := sharedProject(t)
	p.teammateEdits(t, "theirs.md", "theirs\n")
	commitFile(t, p.dir, "ours.md", "ours\n", "ours")
	// The push itself must succeed even though the PR lookup fails.
	p.call("POST", "/api/changes/content%2Flaunch/share", map[string]any{"project": "site"})
	if rev(t, p.remote, "refs/heads/content/launch") != rev(t, p.dir, "refs/heads/content/launch") {
		t.Fatal("the combined change didn't reach GitHub")
	}
}

func TestAnOpenCombineOnOneChangeDoesNotBlockPublishingAnother(t *testing.T) {
	p := sharedProject(t)
	p.collide(t)
	if s, v := p.call("POST", "/api/changes/content%2Flaunch/share", map[string]any{"project": "site"}); s != 200 || conflictOf(v)["sessionId"] == nil {
		t.Fatal(s, v)
	}
	other := must(Create(p.dir, "New post: Other"))
	commitFile(t, p.dir, "other.md", "other\n", "other")
	_, v := p.call("POST", "/api/changes/"+strings.ReplaceAll(other.Branch, "/", "%2F")+"/publish", map[string]any{"project": "site"})
	if strings.Contains(toJSON(v), "combine") {
		t.Fatal("another change's combine blocked this publish:", v)
	}
	if rev(t, p.remote, "refs/heads/"+other.Branch) != rev(t, p.dir, "refs/heads/"+other.Branch) {
		t.Fatal("the other change didn't reach GitHub")
	}
}

func TestAnOpenCombineBlocksPublishingTheSameChange(t *testing.T) {
	p := sharedProject(t)
	p.collide(t)
	publish := "/api/changes/content%2Flaunch/publish"
	if s, v := p.call("POST", publish, map[string]any{"project": "site"}); s != 200 || conflictOf(v)["sessionId"] == nil {
		t.Fatal(s, v)
	}
	if s, v := p.call("POST", publish, map[string]any{"project": "site"}); s != 409 || !strings.Contains(toJSON(v), "combine") {
		t.Fatal(s, v)
	}
}

// F2.6 (#495): a combine finished some other way no longer blocks Publish.
func TestACombineFinishedAnotherWayDoesNotBlockPublishing(t *testing.T) {
	p := sharedProject(t)
	p.collide(t)
	publish := "/api/changes/content%2Flaunch/publish"
	if s, v := p.call("POST", publish, map[string]any{"project": "site"}); s != 200 || conflictOf(v)["sessionId"] == nil {
		t.Fatal(s, v)
	}
	_, v := p.call("GET", "/api/changes/conflicts?project=site", nil)
	incoming := v["sessions"].([]any)[0].(map[string]any)["incoming"].(string)
	gitCLI(t, p.dir, "merge", "-q", "-s", "ours", "-m", "combined by hand", incoming)
	if s, v := p.call("POST", publish, map[string]any{"project": "site"}); strings.Contains(toJSON(v), "combine") {
		t.Fatal("Publish still blocked:", s, v)
	}
}
