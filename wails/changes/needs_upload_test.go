package changes

import (
	"testing"
)

// Connect to GitHub, F4.2 (docs/specs/2026-12-19-github-connect.md): a linked site whose live
// branch never reached GitHub (Connect's upload failed) can't share or publish a change yet.

// neverUploaded is a linked project as a failed Connect leaves it: origin is set, but GitHub has
// no live branch, so there is no refs/remotes/origin/main. The change has a commit not yet pushed.
func neverUploaded(t *testing.T) *ghProject {
	p := newGHProject(t)
	gitCLI(t, p.dir, "update-ref", "-d", "refs/remotes/origin/HEAD")
	gitCLI(t, p.dir, "update-ref", "-d", "refs/remotes/origin/main")
	commitFile(t, p.dir, "more.md", "more\n", "checkpoint: more.md")
	return p
}

func errReason(v map[string]any) any {
	e, _ := v["error"].(map[string]any)
	return e["reason"]
}

func TestShareAndPublishAnswerNeedsUploadWhenTheSiteWasNeverUploaded(t *testing.T) {
	for _, action := range []string{"share", "publish"} {
		t.Run(action, func(t *testing.T) {
			p := neverUploaded(t)
			before := rev(t, p.remote, "refs/heads/content/launch")

			s, v := p.call("POST", "/api/changes/content%2Flaunch/"+action, map[string]any{"project": "site"})
			if s != 409 || errReason(v) != "needs_upload" {
				t.Fatal(s, v)
			}
			if after := rev(t, p.remote, "refs/heads/content/launch"); after != before {
				t.Fatal("the change was pushed", before, after)
			}
			if n := p.gh.hits.Load(); n != 0 {
				t.Fatal("GitHub was asked", n)
			}
		})
	}
}

// Once the live branch is on GitHub, share and publish go ahead as before: the change is pushed.
// (The fake GitHub opens no pull requests, so each then stops at that later step.)
func TestShareAndPublishGoAheadOnceTheLiveBranchIsOnGitHub(t *testing.T) {
	for _, action := range []string{"share", "publish"} {
		t.Run(action, func(t *testing.T) {
			p := neverUploaded(t)
			gitCLI(t, p.dir, "fetch", "-q", "origin")

			s, v := p.call("POST", "/api/changes/content%2Flaunch/"+action, map[string]any{"project": "site"})
			if s == 409 || errReason(v) == "needs_upload" {
				t.Fatal(s, v)
			}
			if rev(t, p.remote, "refs/heads/content/launch") != rev(t, p.dir, "refs/heads/content/launch") {
				t.Fatal("not pushed", s, v)
			}
		})
	}
}
