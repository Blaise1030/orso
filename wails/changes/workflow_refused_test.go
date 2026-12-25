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
			if p.pushed(t) {
				t.Fatal("the draft reached GitHub")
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

// Any other refusal reads as before.
func TestShareAndPublishKeepOtherPushFailures(t *testing.T) {
	for action, want := range map[string]string{
		"share":   "pre-receive hook declined",
		"publish": "Couldn't publish. Get latest, then try again.",
	} {
		t.Run(action, func(t *testing.T) {
			p := refusedDraft(t, "pre-receive hook declined")
			if _, v := p.send(action, true); errReason(v) != nil || !strings.Contains(errMessage(v), want) {
				t.Fatal(v)
			}
		})
	}
}
