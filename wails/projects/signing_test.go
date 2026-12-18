package projects

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform/gittest"
)

// signingGlobally points the global git config at one that sets commit.gpgsign to sign, with
// a fake signer that works (ok) or fails.
func signingGlobally(t *testing.T, sign, ok bool) (args func() string) {
	program, args := gittest.FakeSigner(t, ok)
	global := filepath.Join(t.TempDir(), "gitconfig")
	config := "[commit]\n\tgpgsign = " + map[bool]string{true: "true", false: "false"}[sign] +
		"\n[gpg]\n\tprogram = " + program + "\n[user]\n\tsigningkey = ABC123\n"
	if err := os.WriteFile(global, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	return args
}

func TestTheStartersFirstCommitIsSignedWhenGlobalGitConfigAsksForSignedCommits(t *testing.T) {
	signingGlobally(t, true, true)
	tmp := t.TempDir()
	app(t, tmp).create(t, "Signed Site")
	if dir := filepath.Join(tmp, "signed-site"); !gittest.IsSigned(t, dir, "HEAD") {
		t.Fatal("the starter's first commit is not signed")
	}
}

func TestTheStartersFirstCommitIsUnsignedAndNeverCallsTheSignerWhenSigningIsOff(t *testing.T) {
	args := signingGlobally(t, false, true)
	tmp := t.TempDir()
	app(t, tmp).create(t, "Plain Site")
	if gittest.IsSigned(t, filepath.Join(tmp, "plain-site"), "HEAD") || args() != "" {
		t.Fatalf("first commit signed (signer args %q) with commit.gpgsign=false", args())
	}
}

func TestAStarterWhoseFirstCommitCannotBeSignedSaysSoAndLeavesNoProject(t *testing.T) {
	signingGlobally(t, true, false)
	tmp := t.TempDir()
	a := app(t, tmp)
	status, body := a.call("POST", "/api/projects", map[string]any{"name": "Locked Site"})
	msg, _ := body["error"].(map[string]any)["message"].(string)
	if status < 400 || !strings.HasPrefix(msg, "Couldn't sign the commit: ") || !strings.Contains(msg, "No secret key") {
		t.Fatalf("create: %d %v, want an error \"Couldn't sign the commit: …No secret key…\"", status, body)
	}
	if _, err := os.Stat(filepath.Join(tmp, "locked-site")); !os.IsNotExist(err) {
		t.Fatalf("project folder left behind: %v", err)
	}
	if list := a.list(t); len(list) != 0 {
		t.Fatalf("projects = %v, want none", list)
	}
}
