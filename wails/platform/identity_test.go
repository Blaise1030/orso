package platform_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

// noGitIdentity points git at an empty global config and no system config, as on a fresh CI
// runner: no user.name or user.email anywhere but the repo's own config. It answers that
// global config file.
func noGitIdentity(t *testing.T) string {
	home := t.TempDir()
	empty := filepath.Join(home, "gitconfig")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_GLOBAL", empty)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("EMAIL", "")
	for _, k := range []string{"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	return empty
}

// nothingWritten: orso wrote no identity into the repo's config or the global one.
func nothingWritten(t *testing.T, repo, global string) {
	t.Helper()
	if out, err := exec.Command("git", "-C", repo, "config", "--local", "--get-regexp", `^user\.`).Output(); err == nil {
		t.Fatalf("identity written into the repo config: %s", out)
	}
	if data, _ := os.ReadFile(global); len(data) > 0 {
		t.Fatalf("global git config written: %s", data)
	}
}

// openedFolder is a user's own repo (as opened from disk) with one commit and an edit to a.md,
// whose config sets user.name/email only when name is not "".
func openedFolder(t *testing.T, name, email string) string {
	t.Helper()
	repo := t.TempDir()
	systemGit(t, repo, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "a.md"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	systemGit(t, repo, "add", "-A")
	systemGit(t, repo, "commit", "-q", "-m", "first")
	if name != "" {
		systemGit(t, repo, "config", "user.name", name)
		systemGit(t, repo, "config", "user.email", email)
	}
	if err := os.WriteFile(filepath.Join(repo, "a.md"), []byte("b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return repo
}

func lastAuthorAndCommitter(t *testing.T, repo string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", repo, "log", "-1", "--format=%an <%ae> / %cn <%ce>").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func signedIn(t *testing.T) {
	platform.SetCommitIdentity("Ada Lovelace", "42+ada@users.noreply.github.com")
	t.Cleanup(func() { platform.SetCommitIdentity("orso", "orso@localhost") })
}

const ada = "Ada Lovelace <42+ada@users.noreply.github.com> / Ada Lovelace <42+ada@users.noreply.github.com>"

func TestCheckpointsInAFolderWithNoGitIdentityCommitAsTheSignedInUser(t *testing.T) {
	global := noGitIdentity(t)
	signedIn(t)
	for name, checkpoint := range checkpointers {
		t.Run(name, func(t *testing.T) {
			repo := openedFolder(t, "", "")
			if err := checkpoint(repo); err != nil {
				t.Fatal(err)
			}
			if got := lastAuthorAndCommitter(t, repo); got != ada {
				t.Fatalf("checkpoint by %q, want %q", got, ada)
			}
			// The user's folder is theirs: orso writes no identity into its config.
			nothingWritten(t, repo, global)
		})
	}
}

func TestCheckpointsWithNobodySignedInCommitAsOrso(t *testing.T) {
	global := noGitIdentity(t)
	for name, checkpoint := range checkpointers {
		t.Run(name, func(t *testing.T) {
			repo := openedFolder(t, "", "")
			if err := checkpoint(repo); err != nil {
				t.Fatal(err)
			}
			if got := lastAuthorAndCommitter(t, repo); got != "orso <orso@localhost> / orso <orso@localhost>" {
				t.Fatalf("checkpoint by %q", got)
			}
			nothingWritten(t, repo, global)
		})
	}
}

func TestCheckpointsKeepTheUsersOwnRepoIdentity(t *testing.T) {
	noGitIdentity(t)
	signedIn(t)
	for name, checkpoint := range checkpointers {
		t.Run(name, func(t *testing.T) {
			repo := openedFolder(t, "Grace Hopper", "grace@example.com")
			if err := checkpoint(repo); err != nil {
				t.Fatal(err)
			}
			if got := lastAuthorAndCommitter(t, repo); got != "Grace Hopper <grace@example.com> / Grace Hopper <grace@example.com>" {
				t.Fatalf("checkpoint by %q, want the repo's own identity", got)
			}
		})
	}
}

func TestCheckpointsKeepTheUsersGlobalIdentity(t *testing.T) {
	global := noGitIdentity(t)
	signedIn(t)
	if err := os.WriteFile(global, []byte("[user]\n\tname = Grace Hopper\n\temail = grace@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	repo := openedFolder(t, "", "")
	if _, err := platform.CheckpointSHA(repo, "edit"); err != nil {
		t.Fatal(err)
	}
	if got := lastAuthorAndCommitter(t, repo); got != "Grace Hopper <grace@example.com> / Grace Hopper <grace@example.com>" {
		t.Fatalf("checkpoint by %q, want the global identity", got)
	}
}

// A name without an email isn't an identity: the commit is the signed-in user's, not a mix.
func TestCheckpointsReplaceAHalfSetIdentityWhole(t *testing.T) {
	noGitIdentity(t)
	signedIn(t)
	repo := openedFolder(t, "", "")
	systemGit(t, repo, "config", "user.name", "Grace Hopper")
	if _, err := platform.CheckpointSHA(repo, "edit"); err != nil {
		t.Fatal(err)
	}
	if got := lastAuthorAndCommitter(t, repo); got != ada {
		t.Fatalf("checkpoint by %q, want %q", got, ada)
	}
}
