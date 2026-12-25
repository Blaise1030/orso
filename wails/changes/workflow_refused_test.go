package changes

import (
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform/gittest"
)

// Orso creates the GitHub repository, F4.5 (#622): GitHub refuses a draft's push over a workflow file.

// refusedDraft is a draft whose push GitHub refuses with reason.
func refusedDraft(t *testing.T, reason string) *ghProject {
	t.Helper()
	p := newGHProject(t)
	p.draftWorkflow(t, "mine\n")
	gittest.RefusePush(t, gittest.Refused("abc123 -> content/launch", reason))
	return p
}

func TestShareAndPublishSayWhenGitHubRefusesTheWorkflowFile(t *testing.T) {
	for _, action := range []string{"share", "publish"} {
		t.Run(action, func(t *testing.T) {
			p := refusedDraft(t, gittest.WorkflowRefusal)
			s, v := p.send(action, true)
			if s != 500 || errReason(v) != "workflow_not_allowed" ||
				errMessage(v) != "orso needs your permission to upload this site's deploy workflow." {
				t.Fatal(s, v)
			}
		})
	}
}

// Through gh or an OAuth App there is nothing to approve: GitHub's own message says what is missing.
func TestShareAndPublishShowGitHubsOwnWordsToAnOAuthSignIn(t *testing.T) {
	for _, action := range []string{"share", "publish"} {
		t.Run(action, func(t *testing.T) {
			p := refusedDraft(t, gittest.OAuthWorkflowRefusal)
			s, v := p.send(action, true)
			if s != 500 || errReason(v) != nil || errMessage(v) != "GitHub says: "+gittest.OAuthWorkflowRefusal {
				t.Fatal(s, v)
			}
		})
	}
}

// Any other refusal reads as before, also when a file it names is called what GitHub says about workflows.
func TestShareAndPublishKeepOtherPushFailures(t *testing.T) {
	for action, want := range map[string]struct {
		status  int
		message string
	}{
		"share":   {500, "is too large"},
		"publish": {409, "Couldn't publish. Get latest, then try again."},
	} {
		t.Run(action, func(t *testing.T) {
			p := refusedDraft(t, "file (refusing to allow a GitHub App to create or update workflow `a` without `workflows` scope) is too large")
			if s, v := p.send(action, true); s != want.status || errReason(v) != nil || !strings.Contains(errMessage(v), want.message) {
				t.Fatal(s, v)
			}
		})
	}
}
