package content

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform/gittest"
)

// A content commit with its own message (a commit template) is one signed commit: one run of
// the signer, so one passphrase prompt, and a failed signing leaves no commit behind.
func TestAContentCommitWithItsOwnMessageIsSignedOnce(t *testing.T) {
	dir := cpRepo(t)
	program, args := gittest.FakeSigner(t, true)
	run(t, dir, "config", "commit.gpgsign", "true")
	run(t, dir, "config", "gpg.program", program)
	run(t, dir, "config", "user.signingkey", "ABC123")
	write(t, filepath.Join(dir, "content.mdx"), "edited\n")
	cp, err := commitSelected(dir, "Update post", []string{"content.mdx"}, false)
	if err != nil || cp == nil {
		t.Fatal(cp, err)
	}
	if runs := strings.Count(args(), "\n") + 1; runs != 1 || !gittest.IsSigned(t, dir, "HEAD") {
		t.Fatalf("signer ran %d times (%q), want one signed commit", runs, args())
	}
	if subject := run(t, dir, "log", "-1", "--format=%s"); subject != "Update post" {
		t.Fatalf("subject = %q", subject)
	}
}
