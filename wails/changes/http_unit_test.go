package changes

// Ports of the src/changes/http.rs unit tests.

import (
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

func message(err error) string {
	var e *platform.Error
	if asErr(err, &e) {
		return e.Message
	}
	return err.Error()
}

func TestPublishStepErrorsHideGitAndGithubDetails(t *testing.T) {
	if m := message(publishStepError(platform.GitErr("git push failed: rejected"), true)); m != "Couldn't publish. Get latest, then try again." {
		t.Fatal(m)
	}
	m := message(publishStepError(githubErr("GitHub could not mark the pull request ready for review"), false))
	if m != "Couldn't publish. Try again in a moment." || strings.Contains(m, "pull request") {
		t.Fatal(m)
	}
}

func TestPublishStepErrorsKeepTheSentBackCopy(t *testing.T) {
	err := publishStepError(platform.Conflict("A reviewer sent this change back."), false)
	var e *platform.Error
	if !asErr(err, &e) || e.Message != "A reviewer sent this change back." || e.Status != 409 {
		t.Fatal(err)
	}
}

func TestPublishStepErrorsKeepPlainPublishCopy(t *testing.T) {
	if m := message(publishStepError(platform.Sandbox("Ask an owner to add you to this site, then try again."), false)); m != "Ask an owner to add you to this site, then try again." {
		t.Fatal(m)
	}
	if m := message(publishStepError(platform.Conflict("Couldn't publish. Get latest, then try again."), true)); m != "Couldn't publish. Get latest, then try again." {
		t.Fatal(m)
	}
}

// unprotectedGitHub: signed in, main unprotected; counts protection lookups.
type unprotectedGitHub struct {
	fakeGitHub
	lookups atomic.Int64
}

func (g *unprotectedGitHub) MainProtection(string, string) BranchProtection {
	g.lookups.Add(1)
	return Unprotected
}

func TestProtectionHintLinksSettingsAndTheBundledDocs(t *testing.T) {
	gh := &unprotectedGitHub{}
	s := New(Deps{GitHub: gh})
	hint := s.protectionHint("site", "acme/site", "main")
	if toJSON(hint) != `{"docsUrl":"/api/docs/branch-protection","settingsUrl":"https://github.com/acme/site/settings/branches"}` || gh.lookups.Load() != 1 {
		t.Fatal(hint)
	}
}

func TestProtectionHintReadsTheDismissalAtLookupTime(t *testing.T) {
	gh := &unprotectedGitHub{}
	dismissed := false
	s := New(Deps{GitHub: gh, HintDismissed: func(string) bool { return dismissed }})
	dismissed = true // dismissed after the share started: no hint, no lookup
	if hint := s.protectionHint("site", "acme/site", "main"); hint != nil || gh.lookups.Load() != 0 {
		t.Fatal(hint)
	}
}
