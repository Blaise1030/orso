package changes

import (
	"strings"
	"testing"
)

const renameLaunch = "/api/changes/content%2Flaunch"

// F4.4: a rename replaces the name the draft was started with, everywhere it is read, whatever its
// pull request is called on GitHub. The branch keeps its name (F4.5).
func TestRenameReplacesTheDraftsNameWhereverItIsRead(t *testing.T) {
	p := newGHProject(t) // on content/launch, named "Launch"
	p.gh.set("", fakePR{Number: 7, Title: "Launch party", Branch: "content/launch", SHA: rev(t, p.dir, "content/launch")})
	before := allRefs(t, p.dir)

	s, v := p.call("PATCH", renameLaunch, map[string]any{"project": "site", "title": "  Spring sale "})
	if s != 200 || v["branch"] != "content/launch" || v["title"] != "Spring sale" {
		t.Fatal(s, v)
	}
	if after := allRefs(t, p.dir); after != before {
		t.Fatalf("a rename moved a branch:\n%s\n%s", before, after)
	}
	if _, row := listRow(t, p); row["branch"] != "content/launch" || row["title"] != "Spring sale" {
		t.Fatal(row)
	}
	if _, v := p.call("GET", "/api/changes/active?project=site", nil); v["title"] != "Spring sale" {
		t.Fatal(v)
	}
	if s, v := p.call("POST", renameLaunch+"/share", map[string]any{"project": "site"}); s != 200 || v["title"] != "Spring sale" {
		t.Fatal(s, v)
	}
	must(Create(p.dir, "Other"))
	if got := must(Switch(p.dir, "content/launch")); got.Title != "Spring sale" {
		t.Fatal(got)
	}
}

// F4.3: ifNew names a New draft once. It never replaces a name the writer gave, whichever window
// that happened in, and answers with the name the draft has.
func TestRenameIfNewNamesOnlyADraftStillCalledNewDraft(t *testing.T) {
	p := newGHProject(t)
	p.gh.signedIn = false
	if s, v := p.call("POST", "/api/changes", map[string]any{"project": "site"}); s != 201 {
		t.Fatal(s, v)
	}
	draft := "/api/changes/content%2Fnew-draft"
	first := map[string]any{"project": "site", "title": "Introducing orso", "ifNew": true}
	if s, v := p.call("PATCH", draft, first); s != 200 || v["title"] != "Introducing orso" {
		t.Fatal(s, v)
	}
	if s, v := p.call("PATCH", draft, map[string]any{"project": "site", "title": "Site settings", "ifNew": true}); s != 200 || v["title"] != "Introducing orso" {
		t.Fatal(s, v)
	}
	if s, v := p.call("PATCH", draft, map[string]any{"project": "site", "title": "Launch post"}); s != 200 || v["title"] != "Launch post" {
		t.Fatal(s, v)
	}
	if s, v := p.call("PATCH", draft, first); s != 200 || v["title"] != "Launch post" {
		t.Fatal(s, v)
	}
	if got := must(Get(p.dir, "content/new-draft")); got.Title != "Launch post" {
		t.Fatal(got)
	}
}

// F4.3: the first save names a New draft as a save on the live site names the draft it starts:
// "New post:" isn't part of the name. A title too long for a pull request is cut, not refused.
func TestRenameIfNewNamesTheDraftAsStartingOneDoes(t *testing.T) {
	for title, want := range map[string]string{
		"New post: Spring colours": "Spring colours",
		strings.Repeat("é", 300):   strings.Repeat("é", 256),
	} {
		p := newGHProject(t)
		p.gh.signedIn = false
		p.call("POST", "/api/changes", map[string]any{"project": "site"})
		if s, v := p.call("PATCH", "/api/changes/content%2Fnew-draft", map[string]any{"project": "site", "title": title, "ifNew": true}); s != 200 || v["title"] != want {
			t.Fatal(title, s, v)
		}
	}
}

// F4.3: a turn that saved names the open draft while it's still called "New draft", and nothing else.
func TestNameNewDraftNamesTheOpenDraftOnce(t *testing.T) {
	p := newGHProject(t)
	p.gh.signedIn = false
	p.svc.NameNewDraft("site", "Shorter hero") // on content/launch, which has a name
	if got := must(Active(p.dir)); got.Title != "Launch" {
		t.Fatal(got)
	}
	p.call("POST", "/api/changes", map[string]any{"project": "site"})
	p.svc.NameNewDraft("site", "Shorter hero")
	p.svc.NameNewDraft("site", "Now the footer")
	if got := must(Active(p.dir)); got.Title != "Shorter hero" {
		t.Fatal(got)
	}
	gitCLI(t, p.dir, "checkout", "-q", "main")
	p.svc.NameNewDraft("site", "On the live site")
	p.svc.NameNewDraft("nope", "No such project")
	if got := gitCLI(t, p.dir, "config", "--get-regexp", "orsotitle"); strings.Contains(got, "live site") {
		t.Fatal(got)
	}
}

// F4.3: a deleted draft takes its name with it, so a New draft that gets its branch name is new again.
func TestANewDraftDoesNotInheritADeletedDraftsName(t *testing.T) {
	p := newGHProject(t)
	p.gh.signedIn = false
	draft := "/api/changes/content%2Fnew-draft"
	start := func() {
		t.Helper()
		if s, v := p.call("POST", "/api/changes", map[string]any{"project": "site"}); s != 201 || v["branch"] != "content/new-draft" {
			t.Fatal(s, v)
		}
	}
	start()
	if s, v := p.call("PATCH", draft, map[string]any{"project": "site", "title": "Launch post"}); s != 200 {
		t.Fatal(s, v)
	}
	if s, v := p.call("DELETE", draft+"?project=site", nil); s != 200 {
		t.Fatal(s, v)
	}
	start()
	if got := must(Get(p.dir, "content/new-draft")); got.Title != "New draft" {
		t.Fatal(got)
	}
	if s, v := p.call("PATCH", draft, map[string]any{"project": "site", "title": "Design", "ifNew": true}); s != 200 || v["title"] != "Design" {
		t.Fatal(s, v)
	}
}

// What the writer types is the name: not an option for git, not cut at a line break, not stripped
// of a "New post:" as the title a draft starts with is.
func TestRenameKeepsWhatWasTyped(t *testing.T) {
	p := newGHProject(t)
	for typed, want := range map[string]string{
		"-5% sale":               "-5% sale",
		"New: spring colours":    "New: spring colours",
		"Two\nlines":             "Two lines",
		strings.Repeat("é", 256): strings.Repeat("é", 256),
	} {
		if s, v := p.call("PATCH", renameLaunch, map[string]any{"project": "site", "title": typed}); s != 200 || v["title"] != want {
			t.Fatal(typed, s, v)
		}
		if _, row := listRow(t, p); row["title"] != want {
			t.Fatal(typed, row)
		}
	}
}

func TestRenameRefusesWhatItCannotName(t *testing.T) {
	p := newGHProject(t)
	for _, c := range []struct {
		name, path string
		body       map[string]any
		status     int
	}{
		{"no title", renameLaunch, map[string]any{"project": "site"}, 400},
		{"a character no name has", renameLaunch, map[string]any{"project": "site", "title": "a\x00b"}, 400},
		{"blank title", renameLaunch, map[string]any{"project": "site", "title": " \n "}, 400},
		{"too long", renameLaunch, map[string]any{"project": "site", "title": strings.Repeat("é", 257)}, 400},
		{"no project", renameLaunch, map[string]any{"title": "A"}, 400},
		{"unknown project", renameLaunch, map[string]any{"project": "nope", "title": "A"}, 404},
		{"the live branch", "/api/changes/main", map[string]any{"project": "site", "title": "A"}, 400},
		{"no such draft", "/api/changes/content%2Fgone", map[string]any{"project": "site", "title": "A"}, 404},
		{"a commit, not a branch", "/api/changes/content%2Flaunch~0", map[string]any{"project": "site", "title": "A"}, 404},
	} {
		if s, v := p.call("PATCH", c.path, c.body); s != c.status || v["error"] == nil {
			t.Errorf("%s: %d %v", c.name, s, v)
		}
	}
	if _, row := listRow(t, p); row["title"] != "Launch" {
		t.Fatal(row)
	}
}
