package changes

import (
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform/gittest"
)

// resolve records a merge of the conflict fixture with signing set to sign and gpg.program
// set to a fake signer that works (ok) or fails.
func resolve(t *testing.T, sign, ok bool) (dir, commit string, args func() string, err error) {
	dir, tip, incoming := conflictFixture(t, "base\n", "yours\n", "latest\n")
	program, args := gittest.FakeSigner(t, ok)
	gitq(t, dir, "config", "commit.gpgsign", map[bool]string{true: "true", false: "false"}[sign])
	gitq(t, dir, "config", "gpg.program", program)
	gitq(t, dir, "config", "user.signingkey", "ABC123")
	commit, err = MergeCommit(dir, gitq(t, dir, "rev-parse", tip+"^{tree}"), tip, incoming, Identity{"Ada", "ada@example.com"}, "Resolve")
	return dir, commit, args, err
}

func TestAResolvedMergeIsSignedWhenGitConfigAsksForSignedCommits(t *testing.T) {
	dir, commit, _, err := resolve(t, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if !gittest.IsSigned(t, dir, commit) {
		t.Fatalf("merge %s is not signed", commit)
	}
}

func TestAResolvedMergeIsUnsignedAndNeverCallsTheSignerWhenSigningIsOff(t *testing.T) {
	dir, commit, args, err := resolve(t, false, true)
	if err != nil {
		t.Fatal(err)
	}
	if gittest.IsSigned(t, dir, commit) || args() != "" {
		t.Fatalf("merge %s was signed (signer args %q) with commit.gpgsign=false", commit, args())
	}
}

func TestAMergeThatCannotBeSignedSaysSo(t *testing.T) {
	_, _, _, err := resolve(t, true, false)
	if err == nil || !strings.HasPrefix(err.Error(), "Couldn't sign the commit: ") || !strings.Contains(err.Error(), "No secret key") {
		t.Fatalf("err = %v, want \"Couldn't sign the commit: …No secret key…\"", err)
	}
}
