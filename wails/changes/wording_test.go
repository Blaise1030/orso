package changes

import (
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

// F8 (#574): what the daemon answers reaches the screen, so it speaks of drafts too.
func TestRefusalsSpeakOfDrafts(t *testing.T) {
	said := map[string]string{}
	refusal := func(what string, err error) {
		t.Helper()
		if err == nil {
			t.Fatalf("%s: not refused", what)
		}
		said[what] = err.Error()
	}

	work := cloneWithOrigin(t, t.TempDir())
	refusal("saving on the live site", RequireChange(work, "acme/site"))
	_, err := RequireOpened(platform.Project{Dir: work, Repo: "acme/site"}, "main")
	refusal("saving an entry on the live site", err)
	must(Create(work, "Launch week"))
	write(t, work+"/README.md", "unsaved\n")
	_, err = Create(work, "Another")
	refusal("a new draft over unsaved edits", err)

	p := taskProject(t)
	pickUp := func(what, path string) {
		t.Helper()
		status, v := p.call("POST", path, remoteBody)
		msg, _ := v["error"].(map[string]any)["message"].(string)
		if status != 400 || msg == "" {
			t.Fatalf("%s: %d %v", what, status, v)
		}
		said[what] = msg
	}
	p.gh.set("", taskPR(2, "Other", "content/other", "o"))
	pickUp("picking up a branch with no pull request", fixSwitch)
	pickUp("picking up the live site", "/api/changes/main/switch")
	p.gh.set("fail")
	pickUp("picking up while GitHub fails", fixSwitch)
	p.gh.set("")
	p.gh.signedIn = false
	pickUp("picking up signed out", fixSwitch)

	for what, msg := range said {
		low := strings.ToLower(msg)
		if !strings.Contains(low, "draft") || strings.Contains(low, "task") || strings.Contains(low, "start a change") {
			t.Errorf("%s: %q", what, msg)
		}
	}
}
