package changes

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// Orso creates the GitHub repository, F4.3 and F4.4 (#625): a draft whose workflow changes aren't
// on GitHub yet is only pushed once the writer allows it.

const deployYML = ".github/workflows/deploy.yml"

// liveWorkflow: a teammate commits content to deploy.yml on GitHub's main, and p's copy fetches it.
func (p *ghProject) liveWorkflow(t *testing.T, content string) {
	t.Helper()
	live := filepath.Join(p.tmp, "live")
	if !exists(live) {
		gitCLI(t, p.tmp, "clone", "-q", p.remote, "live")
		gitCLI(t, live, "config", "user.name", "Grace")
		gitCLI(t, live, "config", "user.email", "grace@example.com")
		os.MkdirAll(filepath.Join(live, ".github/workflows"), 0o755)
	}
	commitFile(t, live, deployYML, content, "live workflow")
	gitCLI(t, live, "push", "-q", "origin", "main")
	gitCLI(t, p.dir, "fetch", "-q", "origin")
}

func (p *ghProject) draftWorkflow(t *testing.T, content string) {
	t.Helper()
	os.MkdirAll(filepath.Join(p.dir, ".github/workflows"), 0o755)
	commitFile(t, p.dir, deployYML, content, "draft workflow")
}

// tip is GitHub's copy of the draft; pushed is whether it has everything the local draft has.
func (p *ghProject) tip(t *testing.T) string { return rev(t, p.remote, "refs/heads/content/launch") }
func (p *ghProject) pushed(t *testing.T) bool {
	return p.tip(t) == rev(t, p.dir, "refs/heads/content/launch")
}

func (p *ghProject) send(action string, allow bool) (int, map[string]any) {
	body := map[string]any{"project": "site"}
	if allow {
		body["allowWorkflows"] = true
	}
	return p.call("POST", "/api/changes/content%2Flaunch/"+action, body)
}

// workflowPaths are the files a workflow_changes answer names.
func workflowPaths(v map[string]any) []string {
	e, _ := v["error"].(map[string]any)
	details, _ := e["details"].([]any)
	paths := []string{}
	for _, d := range details {
		paths = append(paths, d.(map[string]any)["message"].(string))
	}
	return paths
}

// F4.3: adding, editing, deleting and renaming a workflow file all ask, naming every file.
func TestShareAndPublishAskBeforePushingAWorkflowChange(t *testing.T) {
	edits := []struct {
		name string
		edit func(t *testing.T, p *ghProject)
		want []string
	}{
		{"add", func(t *testing.T, p *ghProject) { commitFile(t, p.dir, ".github/workflows/new.yml", "new\n", "add") },
			[]string{".github/workflows/new.yml"}},
		{"edit", func(t *testing.T, p *ghProject) { p.draftWorkflow(t, "mine\n") }, []string{deployYML}},
		{"delete", func(t *testing.T, p *ghProject) {
			gitCLI(t, p.dir, "rm", "-q", deployYML)
			gitCLI(t, p.dir, "commit", "-q", "-m", "delete")
		}, []string{deployYML}},
		{"rename", func(t *testing.T, p *ghProject) {
			gitCLI(t, p.dir, "mv", deployYML, ".github/workflows/é.yml")
			gitCLI(t, p.dir, "commit", "-q", "-m", "rename")
		}, []string{deployYML, ".github/workflows/é.yml"}},
		{"move out", func(t *testing.T, p *ghProject) {
			gitCLI(t, p.dir, "mv", deployYML, "deploy.yml")
			gitCLI(t, p.dir, "commit", "-q", "-m", "move out")
		}, []string{deployYML}},
	}
	for _, action := range []string{"share", "publish"} {
		for _, e := range edits {
			t.Run(action+" "+e.name, func(t *testing.T) {
				p := newGHProject(t)
				p.liveWorkflow(t, "live\n")
				gitCLI(t, p.dir, "merge", "-q", "--no-edit", "origin/main")
				os.MkdirAll(filepath.Join(p.dir, ".github/workflows"), 0o755)
				e.edit(t, p)
				before := p.tip(t)

				s, v := p.send(action, false)
				if s != 409 || errReason(v) != "workflow_changes" || !reflect.DeepEqual(workflowPaths(v), e.want) {
					t.Fatal(s, v)
				}
				if p.tip(t) != before || p.gh.hits.Load() != 0 {
					t.Fatal("something reached GitHub before the writer allowed it")
				}

				if _, v := p.send(action, true); errReason(v) == "workflow_changes" || !p.pushed(t) {
					t.Fatal("allowed, but not pushed:", v)
				}
			})
		}
	}
}

// F4.3: workflow content GitHub already has never asks.
func TestShareDoesNotAskAboutWorkflowContentAlreadyOnGitHub(t *testing.T) {
	for name, setup := range map[string]func(t *testing.T, p *ghProject){
		"brought in from the live branch": func(t *testing.T, p *ghProject) {
			p.liveWorkflow(t, "live\n")
			gitCLI(t, p.dir, "merge", "-q", "--no-edit", "origin/main")
		},
		"newer on the live branch than in the draft": func(t *testing.T, p *ghProject) {
			p.liveWorkflow(t, "live\n")
			gitCLI(t, p.dir, "merge", "-q", "--no-edit", "origin/main")
			p.liveWorkflow(t, "newer\n")
		},
		"allowed in an earlier share": func(t *testing.T, p *ghProject) {
			p.draftWorkflow(t, "mine\n")
			if p.send("share", true); !p.pushed(t) {
				t.Fatal("the allowed share wasn't pushed")
			}
		},
		"pushed to the draft by a teammate": func(t *testing.T, p *ghProject) {
			mate := filepath.Join(p.tmp, "mate")
			gitCLI(t, p.tmp, "clone", "-q", p.remote, "mate")
			os.MkdirAll(filepath.Join(mate, ".github/workflows"), 0o755)
			p.teammateEdits(t, deployYML, "theirs\n")
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := newGHProject(t)
			setup(t, p)
			commitFile(t, p.dir, "more.md", "more\n", "more")
			if _, v := p.send("share", false); errReason(v) == "workflow_changes" || !p.pushed(t) {
				t.Fatal("not pushed:", v)
			}
		})
	}
}

// F4.3: the live branch and the draft both changed the file, so the combined file is new to GitHub.
func TestShareAsksWhenTheDraftChangedAWorkflowTheLiveBranchChangedToo(t *testing.T) {
	p := newGHProject(t)
	p.liveWorkflow(t, "a\nb\nc\nd\ne\n")
	gitCLI(t, p.dir, "merge", "-q", "--no-edit", "origin/main")
	p.draftWorkflow(t, "a\nb\nc\nd\nmine\n")
	p.liveWorkflow(t, "live\nb\nc\nd\ne\n")
	gitCLI(t, p.dir, "merge", "-q", "--no-edit", "origin/main")
	if s, v := p.send("share", false); s != 409 || !reflect.DeepEqual(workflowPaths(v), []string{deployYML}) {
		t.Fatal(s, v)
	}
}

// F4.4: finishing a combine never pushes a workflow change by itself, and Share then asks.
func TestFinishingACombineDoesNotPushAWorkflowChange(t *testing.T) {
	p := sharedProject(t)
	p.draftWorkflow(t, "mine\n")
	v := p.combineAfterCollision(t, "share")
	if v["pushed"] != false {
		t.Fatal("finish reported a push:", v)
	}
	if out := gitCLI(t, p.remote, "ls-tree", "-r", "--name-only", "content/launch", ".github"); out != "" {
		t.Fatal("the workflow reached GitHub:", out)
	}
	if s, v := p.send("share", false); s != 409 || errReason(v) != "workflow_changes" {
		t.Fatal(s, v)
	}
	if p.send("share", true); !p.pushed(t) {
		t.Fatal("allowed, but not pushed")
	}
}

// F4.4: with no copy of the live branch to compare with, every workflow file waits for the writer.
func TestADraftWithNoLiveBranchToCompareWithDoesNotPushItsWorkflows(t *testing.T) {
	p := newGHProject(t)
	gitCLI(t, p.dir, "update-ref", "-d", "refs/remotes/origin/HEAD")
	gitCLI(t, p.dir, "update-ref", "-d", "refs/remotes/origin/main")
	commitFile(t, p.dir, "more.md", "more\n", "more")
	if !p.svc.pushIfShared("site", "content/launch") || !p.pushed(t) {
		t.Fatal("a draft without workflow files must still be pushed")
	}
	p.draftWorkflow(t, "mine\n")
	if p.svc.pushIfShared("site", "content/launch") || p.pushed(t) {
		t.Fatal("the workflow was pushed")
	}
}
