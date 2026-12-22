package changes

import (
	"os/exec"
	"testing"
)

// descriptions is every branch.<b>.description set in dir's git config, "" when none.
func descriptions(dir string) string {
	out, _ := exec.Command("git", "-C", dir, "config", "--get-regexp", `^branch\..*\.description$`).Output()
	return string(out)
}

// F4: a draft's title is the name stored when it started; a task from before names were stored
// takes its PR's title, else its branch name made readable.

// oldTask makes content/launch a task from before names were stored on the branch.
func oldTask(t *testing.T, p *ghProject) {
	t.Helper()
	gitCLI(t, p.dir, "config", "--unset", "branch.content/launch.orsoTitle")
}

func listRow(t *testing.T, p *ghProject) (int, map[string]any) {
	t.Helper()
	s, v := p.call("GET", "/api/changes?project=site", nil)
	rows, _ := v["changes"].([]any)
	if len(rows) == 0 {
		t.Fatal(s, v)
	}
	return s, rows[0].(map[string]any)
}

// F5.1: with no stored name, open, draft or merged, the PR's title wins, so a rename on GitHub
// shows next read.
func TestListTitlesAChangeByItsPR(t *testing.T) {
	for _, pr := range []fakePR{
		{Number: 7, Title: "Launch party"},
		{Number: 7, Title: "Launch party", Draft: true},
		{Number: 7, Title: "Launch party", Merged: true, State: "closed"},
	} {
		p := newGHProject(t)
		oldTask(t, p)
		pr.Branch, pr.SHA = "content/launch", rev(t, p.dir, "content/launch")
		p.gh.set("", pr)
		if _, row := listRow(t, p); row["title"] != "Launch party" {
			t.Fatal(pr, row)
		}
		pr.Title = "Launch day"
		p.gh.set("", pr)
		if _, row := listRow(t, p); row["title"] != "Launch day" {
			t.Fatal(pr, row)
		}
	}
}

// F5.1: a PR for other commits belonged to an earlier change of that name: not its title.
func TestListIgnoresTheTitleOfAPRForOtherCommits(t *testing.T) {
	p := newGHProject(t)
	p.gh.set("", fakePR{Number: 7, Title: "Old launch", Branch: "content/launch", Merged: true, State: "closed", SHA: "1111111111111111111111111111111111111111"})
	if _, row := listRow(t, p); row["title"] != "Launch" {
		t.Fatal(row)
	}
}

// F4.1: no PR, so the name the draft was started with, punctuation kept, wherever it is read.
func TestADraftIsNamedByTheTitleItWasStartedWith(t *testing.T) {
	p := newGHProject(t)
	p.gh.signedIn = false
	s, v := p.call("POST", "/api/changes", map[string]any{"project": "site", "title": "Introducing orso!"})
	if s != 201 || v["branch"] != "content/introducing-orso" || v["title"] != "Introducing orso!" {
		t.Fatal(s, v)
	}
	if got := must(Get(p.dir, "content/introducing-orso")); got.Title != "Introducing orso!" {
		t.Fatal(got)
	}
	if _, v := p.call("GET", "/api/changes/active?project=site", nil); v["title"] != "Introducing orso!" {
		t.Fatal(v)
	}
	commitFile(t, p.dir, "intro.md", "intro\n", "checkpoint: intro.md")
	if _, row := listRow(t, p); row["branch"] != "content/introducing-orso" || row["title"] != "Introducing orso!" {
		t.Fatal(row)
	}
	gitCLI(t, p.dir, "checkout", "-q", "main")
	if got := must(Switch(p.dir, "content/introducing-orso")); got.Title != "Introducing orso!" {
		t.Fatal(got)
	}
}

// F5.2: a branch orso didn't start (no stored name, no PR) is its name made readable.
func TestATitleWithoutAStoredNameOrPRIsTheBranchNameMadeReadable(t *testing.T) {
	work := cloneWithOrigin(t, t.TempDir())
	gitCLI(t, work, "checkout", "-q", "-b", "content/fix-hero")
	if got := must(Get(work, "content/fix-hero")); got.Title != "Fix hero" {
		t.Fatal(got)
	}
	gitCLI(t, work, "checkout", "-q", "-b", "feature/new-nav")
	gitCLI(t, work, "config", "branch.feature/new-nav.orsoTask", "true")
	if got := must(Active(work)); got.Title != "Feature/new nav" {
		t.Fatal(got)
	}
}

// F5.3: create writes no branch description, and an existing one is ignored.
func TestCreateWritesNoBranchDescriptionAndAnExistingOneIsIgnored(t *testing.T) {
	work := cloneWithOrigin(t, t.TempDir())
	must(Create(work, "Fix hero!"))
	if got := descriptions(work); got != "" {
		t.Fatal(got)
	}
	gitCLI(t, work, "config", "branch.content/fix-hero.description", "Stale title")
	if got := must(Get(work, "content/fix-hero")); got.Title != "Fix hero!" {
		t.Fatal(got)
	}
}

// F5.3: picking up a task answers with its PR's title but writes no branch description.
func TestPickUpWritesNoBranchDescription(t *testing.T) {
	p := taskProject(t)
	p.gh.set("", taskPR(1, "Fix the typo", "content/fix-typo", "f"))
	if s, v := p.call("POST", fixSwitch, remoteBody); s != 200 || v["title"] != "Fix the typo" {
		t.Fatal(s, v)
	}
	if got := descriptions(p.dir); got != "" {
		t.Fatal(got)
	}
}

// F5.4: GitHub failing falls back to the readable branch name and the list still loads.
func TestListTitleFallsBackToTheBranchWhenGithubFails(t *testing.T) {
	p := newGHProject(t)
	gitCLI(t, p.dir, "config", "branch.content/launch.description", "Stale title")
	p.gh.set("fail")
	if s, row := listRow(t, p); s != 200 || row["title"] != "Launch" {
		t.Fatal(s, row)
	}
}

// F5.1: the header's active change and a switch back to a shared change carry its PR's title;
// GitHub failing falls back to the branch.
func TestActiveAndSwitchTitleASharedChangeByItsPR(t *testing.T) {
	p := newGHProject(t)
	oldTask(t, p)
	p.gh.set("", fakePR{Number: 7, Title: "Launch party", Branch: "content/launch", SHA: rev(t, p.dir, "content/launch")})
	active := "/api/changes/active?project=site"
	if s, v := p.call("GET", active, nil); s != 200 || v["title"] != "Launch party" {
		t.Fatal(s, v)
	}
	must(Create(p.dir, "Other"))
	if s, v := p.call("POST", "/api/changes/content%2Flaunch/switch", map[string]any{"project": "site"}); s != 200 || v["title"] != "Launch party" {
		t.Fatal(s, v)
	}
	p.gh.set("fail")
	if s, v := p.call("GET", active, nil); s != 200 || v["title"] != "Launch" {
		t.Fatal(s, v)
	}
}

// F5.1: sharing a change whose PR already exists answers with the PR's title, not the branch's.
func TestShareOfAChangeWithAPRAnswersWithThePRsTitle(t *testing.T) {
	p := newGHProject(t)
	oldTask(t, p)
	p.gh.set("", fakePR{Number: 7, Title: "Launch party", Branch: "content/launch", SHA: rev(t, p.dir, "content/launch")})
	if s, v := p.call("POST", "/api/changes/content%2Flaunch/share", map[string]any{"project": "site"}); s != 200 || v["title"] != "Launch party" {
		t.Fatal(s, v)
	}
}

// F4.4: a stored name wins over the PR's title, even one renamed on GitHub, wherever it is read.
func TestAStoredNameWinsOverThePRsTitle(t *testing.T) {
	p := newGHProject(t) // content/launch was started as "New post: Launch": its name is "Launch"
	p.gh.set("", fakePR{Number: 7, Title: "Launch party", Branch: "content/launch", SHA: rev(t, p.dir, "content/launch")})
	if _, row := listRow(t, p); row["title"] != "Launch" {
		t.Fatal(row)
	}
	active := "/api/changes/active?project=site"
	if s, v := p.call("GET", active, nil); s != 200 || v["title"] != "Launch" {
		t.Fatal(s, v)
	}
	if s, v := p.call("POST", "/api/changes/content%2Flaunch/share", map[string]any{"project": "site"}); s != 200 || v["title"] != "Launch" {
		t.Fatal(s, v)
	}
	must(Create(p.dir, "Other"))
	if s, v := p.call("POST", "/api/changes/content%2Flaunch/switch", map[string]any{"project": "site"}); s != 200 || v["title"] != "Launch" {
		t.Fatal(s, v)
	}
}
