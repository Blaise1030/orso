package changes

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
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

// liveGit runs git in the teammate's copy of main and pushes the result.
func (p *ghProject) liveGit(t *testing.T, args ...string) {
	t.Helper()
	live := filepath.Join(p.tmp, "live")
	gitCLI(t, live, args...)
	gitCLI(t, live, "commit", "-q", "-m", "live change")
	gitCLI(t, live, "push", "-q", "origin", "main")
	gitCLI(t, p.dir, "fetch", "-q", "origin")
}

// getLatest merges GitHub's main into the draft.
func (p *ghProject) getLatest(t *testing.T) {
	t.Helper()
	gitCLI(t, p.dir, "merge", "-q", "--no-edit", "origin/main")
}

// neverShared makes the draft one GitHub has never seen.
func (p *ghProject) neverShared(t *testing.T) {
	t.Helper()
	gitCLI(t, p.dir, "push", "-q", "origin", ":content/launch")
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
				p.getLatest(t)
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
			p.getLatest(t)
		},
		"newer on the live branch than in the draft": func(t *testing.T, p *ghProject) {
			p.liveWorkflow(t, "live\n")
			p.getLatest(t)
			p.liveWorkflow(t, "newer\n")
		},
		"brought in from the live branch by a draft never shared": func(t *testing.T, p *ghProject) {
			p.neverShared(t)
			p.liveWorkflow(t, "live\n")
			p.getLatest(t)
		},
		"newer on the live branch than in a draft never shared": func(t *testing.T, p *ghProject) {
			p.neverShared(t)
			p.liveWorkflow(t, "live\n")
			p.getLatest(t)
			p.liveWorkflow(t, "newer\n")
		},
		"deleted on the live branch": func(t *testing.T, p *ghProject) {
			p.liveWorkflow(t, "live\n")
			p.getLatest(t)
			p.send("share", true)
			p.liveGit(t, "rm", "-q", deployYML)
			p.getLatest(t)
		},
		"renamed on the live branch": func(t *testing.T, p *ghProject) {
			p.liveWorkflow(t, "live\n")
			p.getLatest(t)
			p.send("share", true)
			p.liveGit(t, "mv", deployYML, ".github/workflows/renamed.yml")
			p.getLatest(t)
		},
		"changed on the live branch in the same way": func(t *testing.T, p *ghProject) {
			p.draftWorkflow(t, "same\n")
			p.liveWorkflow(t, "same\n")
		},
		"in the clone's copy of a live branch GitHub no longer has": func(t *testing.T, p *ghProject) {
			gitCLI(t, p.remote, "branch", "-m", "main", "trunk")
		},
		"beside the workflows folder, not in it": func(t *testing.T, p *ghProject) {
			os.MkdirAll(filepath.Join(p.dir, ".github/workflows-old"), 0o755)
			commitFile(t, p.dir, ".github/workflows-old/x.yml", "x\n", "old")
			commitFile(t, p.dir, ".github/dependabot.yml", "x\n", "dependabot")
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
			gitCLI(t, mate, "config", "user.name", "Grace")
			gitCLI(t, mate, "config", "user.email", "grace@example.com")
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
	p.getLatest(t)
	p.draftWorkflow(t, "a\nb\nc\nd\nmine\n")
	p.liveWorkflow(t, "live\nb\nc\nd\ne\n")
	p.getLatest(t)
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
	if s, v := p.send("share", false); s != 409 || errReason(v) != "workflow_changes" || !reflect.DeepEqual(workflowPaths(v), []string{deployYML}) {
		t.Fatal(s, v)
	}
	if p.send("share", true); !p.pushed(t) {
		t.Fatal("allowed, but not pushed")
	}
}

// F4.4: a clone with no copy of the live branch still leaves a workflow change for the writer.
func TestACloneWithNoCopyOfTheLiveBranchDoesNotPushAWorkflowChange(t *testing.T) {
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

// F4.4: a workflow the assistant adds while it combines isn't pushed when its chat ends either.
func TestAChatThatCombinesDoesNotPushAWorkflowChange(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	remote := filepath.Join(h.tmp, "remote.git")
	gitq(t, h.tmp, "init", "-q", "--bare", remote)
	gitq(t, h.dir, "remote", "add", "origin", remote)
	gitq(t, h.dir, "push", "-q", "-u", "origin", "content/page")
	before := rev(t, remote, "content/page")
	h.svc.Projects = platform.ProjectMap{"site": {Dir: h.dir, Repo: "acme/site"}, "other": {Dir: h.tmp}}
	h.svc.GitHub = &fakeGitHub{signedIn: true}
	h.provider("fake-resolve-workflow", "mkdir -p .github/workflows && echo mine > "+deployYML+"\n"+resolveTheirs)
	chat := must(h.svc.StartSync("site", h.session, "fake-resolve-workflow"))
	h.waitForPhase(chat, PhaseCombined)
	h.waitForGone(chat)
	if out := gitq(t, h.dir, "ls-tree", "-r", "--name-only", "content/page", ".github"); out != deployYML {
		t.Fatal("the combine should hold the workflow:", out)
	}
	if rev(t, remote, "content/page") != before {
		t.Fatal("the combine was pushed")
	}
}

// F4.3: the assistant's git may fetch anything, so origin/main in the clone can be made to hold
// the draft's own commits. GitHub's main is what counts.
func TestShareAsksWhenTheLocalCopyOfTheLiveBranchIsWrong(t *testing.T) {
	p := newGHProject(t)
	p.draftWorkflow(t, "mine\n")
	gitCLI(t, p.dir, "fetch", "-q", ".", "HEAD:refs/remotes/origin/main")
	before := p.tip(t)
	if s, v := p.send("share", false); s != 409 || !reflect.DeepEqual(workflowPaths(v), []string{deployYML}) || p.tip(t) != before {
		t.Fatal(s, v)
	}
}

// F4.3: a replace ref changes what git shows for a commit, but not what it pushes.
func TestShareAsksWhenAReplaceRefHidesTheWorkflow(t *testing.T) {
	p := newGHProject(t)
	p.neverShared(t)
	p.draftWorkflow(t, "mine\n")
	gitCLI(t, p.dir, "fetch", "-q", ".", "refs/heads/main:refs/replace/"+rev(t, p.dir, "HEAD"))
	if s, v := p.send("share", false); s != 409 || !reflect.DeepEqual(workflowPaths(v), []string{deployYML}) {
		t.Fatal(s, v)
	}
	if out := gitCLI(t, p.remote, "branch", "--list", "content/launch"); out != "" {
		t.Fatal("the draft was pushed:", out)
	}
}

// wrapGit puts a git on PATH that runs script, where "$real" is the real git.
func wrapGit(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	script = "#!/bin/sh\nreal='" + must(exec.LookPath("git")) + "'\nonce='" + bin + "/once'\n" + script
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// F4.3: the assistant moves the clone's copies of GitHub's branches while the check runs.
func TestShareAsksWhenTheLocalCopiesMoveDuringTheCheck(t *testing.T) {
	p := newGHProject(t)
	p.draftWorkflow(t, "mine\n")
	before := p.tip(t)
	wrapGit(t, `"$real" "$@"; code=$?
case " $* " in *" origin "*)
  cd "`+p.dir+`" && "$real" fetch -q . +HEAD:refs/remotes/origin/main +HEAD:refs/remotes/origin/content/launch ;;
esac
exit $code
`)
	if s, v := p.send("share", false); s != 409 || !reflect.DeepEqual(workflowPaths(v), []string{deployYML}) || p.tip(t) != before {
		t.Fatal(s, v)
	}
}

// F4.3: the assistant commits a workflow after the check, just as the push starts.
func TestShareDoesNotPushAWorkflowCommittedAfterTheCheck(t *testing.T) {
	p := newGHProject(t)
	commitFile(t, p.dir, "more.md", "more\n", "more")
	checked := rev(t, p.dir, "HEAD")
	wrapGit(t, `case " $* " in *" push "*)
  if [ ! -e "$once" ]; then
    touch "$once"
    (cd "`+p.dir+`" && mkdir -p .github/workflows && echo mine > `+deployYML+` && "$real" add -A && "$real" -c commit.gpgsign=false commit -qm late)
  fi ;;
esac
exec "$real" "$@"
`)
	p.send("share", false)
	if rev(t, p.dir, "HEAD") == checked {
		t.Fatal("the late commit should have been made during the push")
	}
	if p.tip(t) != checked {
		t.Fatal("GitHub doesn't have exactly the commit that was checked")
	}
}
