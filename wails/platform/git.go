package platform

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
)

// Port of the parts of src/git.rs that the ported modules use.

// Git runs git with orso's fixed config. index, when set, becomes GIT_INDEX_FILE; env adds
// variables for this one call.
// A commit gets orso's identity for what git config lacks (identityArgs).
// A commit is signed when the repo's git config says commit.gpgsign=true; git commit reads
// that itself, commit-tree only signs with -S.
func Git(dir, index string, env []string, args ...string) (string, error) {
	fixed := []string{"-c", "core.hooksPath=/dev/null", "-c", "core.quotepath=off"}
	commits := len(args) > 0 && (args[0] == "commit" || args[0] == "commit-tree")
	signing := commits && signsCommits(dir)
	if commits {
		fixed = append(fixed, identityArgs(dir, env)...)
	}
	ctx := context.Background()
	switch {
	case !signing:
		fixed = append(fixed, "-c", "commit.gpgsign=false")
	case args[0] == "commit-tree":
		args = append([]string{"commit-tree", "-S"}, args[1:]...)
	}
	if signing {
		// Callers hold Lock(dir): a passphrase prompt nobody answers must not block the repo.
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, signTimeout)
		defer cancel()
	}
	cmd, err := GitCommandContext(ctx, append(fixed, args...)...)
	if err != nil {
		return "", err
	}
	cmd.WaitDelay = time.Second // the signer may outlive git and hold stderr open
	cmd.Dir = dir
	if index != "" {
		env = append(env, "GIT_INDEX_FILE="+index, "GIT_LITERAL_PATHSPECS=1")
	}
	cmd.Env = append(cmd.Env, env...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		switch {
		case signing && ctx.Err() != nil:
			return "", GitErr("Couldn't sign the commit: the signing program didn't answer within " + signTimeout.String())
		case signing && signingFailed(msg):
			return "", GitErr("Couldn't sign the commit: " + msg)
		}
		return "", &GitFailure{Args: args, Err: err, Stderr: msg}
	}
	return string(out), nil
}

// signingFailed is whether git's stderr blames the signer (gpg, x509 or ssh-keygen), not
// something else such as a bad tree or a missing identity.
func signingFailed(stderr string) bool {
	lower := strings.ToLower(stderr)
	return strings.Contains(lower, "sign") || strings.Contains(lower, "gpg") || strings.Contains(lower, "ssh")
}

// signsCommits is whether dir's git config (repo, global or system) asks for signed commits.
func signsCommits(dir string) bool {
	cmd, err := GitCommand("config", "--bool", "--get", "commit.gpgsign")
	if err != nil {
		return false
	}
	cmd.Dir = dir
	out, err := cmd.Output()
	return err == nil && strings.TrimSpace(string(out)) == "true"
}

// GitFailure is a git command that failed; callers map it to an Error.
type GitFailure struct {
	Args   []string
	Err    error
	Stderr string
}

func (f *GitFailure) Error() string {
	return fmt.Sprintf("git %s failed (%v): %s", f.Args[0], f.Err, f.Stderr)
}

// workflowRefusal is git's line for a push GitHub refused over a workflow file, with GitHub's sentence as
// the whole reason. git translates the words in square brackets; file names can't start the line.
var workflowRefusal = regexp.MustCompile("(?m)^ ?! \\[[^]]+\\] \\S+ -> \\S+ \\((refusing to allow an? (.+) to create or update workflow `.+` without `workflows?` (?:permission|scope))\\)$")

// WorkflowRefused is the error for a push whose stderr says GitHub refused it over a workflow file, else
// nil. A GitHub App sign-in answers reason workflow_not_allowed: the writer can approve the permission.
// Any other sign-in (gh, an OAuth App) has nothing to approve, so it gets GitHub's own words.
func WorkflowRefused(stderr string) *Error {
	m := workflowRefusal.FindStringSubmatch(stderr)
	switch {
	case m == nil:
		return nil
	case m[2] == "GitHub App":
		return GitErr("orso needs your permission to upload this site's deploy workflow.").WithReason("workflow_not_allowed")
	}
	return GitErr("GitHub says: " + m[1])
}

// Run is Git with the failure reported as GIT_ERR.
func Run(dir string, args ...string) (string, error) {
	out, err := Git(dir, "", nil, args...)
	if err != nil {
		return "", AsGitErr(err)
	}
	return out, nil
}

func runIndex(dir, index string, args ...string) (string, error) {
	out, err := Git(dir, index, nil, args...)
	if err != nil {
		return "", AsGitErr(err)
	}
	return out, nil
}

// AsGitErr reports a failed git command as GIT_ERR; git_not_ready passes through.
func AsGitErr(err error) error {
	if IsGitNotReady(err) {
		return err
	}
	return GitErr(err.Error())
}

// CurrentBranch is the checked-out branch, empty when detached (or not a repo).
func CurrentBranch(dir string) string {
	cmd, err := GitCommand("branch", "--show-current")
	if err != nil {
		return ""
	}
	cmd.Dir = dir
	out, _ := cmd.Output()
	return strings.TrimSpace(string(out))
}

var locks sync.Map // repo dir -> *sync.Mutex

// Lock serialises git writes to one repo (src/git.rs lock_for).
func Lock(dir string) *sync.Mutex {
	l, _ := locks.LoadOrStore(dir, &sync.Mutex{})
	return l.(*sync.Mutex)
}

const checkpointPrefix = "checkpoint: "

func cleanSummary(summary string) string {
	for _, line := range strings.Split(summary, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			if r := []rune(line); len(r) > 100 {
				line = string(r[:100])
			}
			return line
		}
	}
	return "agent turn"
}

// Checkpoint commits everything in the working tree as "checkpoint: <summary>". It reports
// false (and commits nothing) when the tree is clean or a merge is being resolved.
func Checkpoint(dir, summary string) (bool, error) {
	sha, err := CheckpointSHA(dir, summary)
	return sha != "", err
}

// CheckpointSHA is Checkpoint answering the new commit's sha ("" when nothing was committed),
// read under the same repo lock so a racing commit is never reported instead.
func CheckpointSHA(dir, summary string) (string, error) {
	l := Lock(dir)
	l.Lock()
	defer l.Unlock()
	status, err := Run(dir, "status", "--porcelain")
	if err != nil || strings.TrimSpace(status) == "" {
		return "", err
	}
	// A merge still being resolved: committing now would seal in conflict markers.
	if _, err := Run(dir, "rev-parse", "-q", "--verify", "MERGE_HEAD"); err == nil {
		return "", nil
	}
	if _, err := Run(dir, "add", "-A"); err != nil {
		return "", err
	}
	// Exit 0: the index matches HEAD, nothing to commit after all.
	if _, err := Run(dir, "diff", "--cached", "--quiet"); err == nil {
		return "", nil
	}
	if _, err := Run(dir, "commit", "--no-verify", "-m", checkpointPrefix+cleanSummary(summary)); err != nil {
		return "", err
	}
	sha, err := Run(dir, "rev-parse", "HEAD")
	return strings.TrimSpace(sha), err
}

var vcsDirs = []string{".git", ".hg", ".svn", ".bzr", "_darcs", ".fossil", ".jj"}

// CheckpointPaths commits only the given project-relative files as "checkpoint: <summary>",
// through a private index so the user's staged changes are left alone. Requires a HEAD.
func CheckpointPaths(dir, summary string, paths []string) error {
	return CommitPaths(dir, checkpointPrefix+cleanSummary(summary), paths)
}

// CommitPaths is CheckpointPaths with message as the whole commit message.
func CommitPaths(dir, message string, paths []string) error {
	l := Lock(dir)
	l.Lock()
	defer l.Unlock()
	if len(paths) == 0 {
		return nil
	}
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return FromIO(err)
	}
	for _, p := range paths {
		parts := strings.Split(p, "/")
		for _, part := range parts {
			bad := part == "" || part == "." || part == ".." || strings.ContainsRune(part, 0)
			for _, vcs := range vcsDirs {
				bad = bad || strings.EqualFold(part, vcs)
			}
			if bad {
				return Sandbox("checkpoint paths must be project-relative files")
			}
		}
		target := root
		for _, part := range parts {
			target = filepath.Join(target, part)
			meta, err := os.Lstat(target)
			switch {
			case errors.Is(err, fs.ErrNotExist):
			case err != nil:
				return FromIO(err)
			case meta.Mode()&fs.ModeSymlink != 0:
				return Sandbox("checkpoint paths cannot contain symlinks")
			}
		}
		if meta, err := os.Stat(target); err == nil && meta.IsDir() {
			return BadReq("checkpoint paths must identify files")
		}
	}

	// Hold git's real index lock while preparing and publishing; git processes using our
	// private index take their own locks.
	out, err := Run(dir, "rev-parse", "--path-format=absolute", "--git-path", "index")
	if err != nil {
		return err
	}
	index := strings.TrimSpace(out)
	lock := filepath.Join(filepath.Dir(index), "index.lock")
	f, err := os.OpenFile(lock, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return GitErr("cannot lock project index: " + err.Error())
	}
	f.Close()
	ownsLock := true
	random := make([]byte, 16)
	_, _ = rand.Read(random)
	temporary := filepath.Join(filepath.Dir(index), "orso-index-"+hex.EncodeToString(random))
	defer func() {
		if ownsLock {
			_ = os.Remove(lock)
		}
		_ = os.RemoveAll(temporary)
	}()
	if err := os.Mkdir(temporary, 0o755); err != nil {
		return FromIO(err)
	}

	head, err := trimmed(Run(dir, "rev-parse", "HEAD"))
	if err != nil {
		return err
	}
	commitIndex := filepath.Join(temporary, "commit-index")
	if _, err := runIndex(dir, commitIndex, "read-tree", head); err != nil {
		return err
	}
	// Literal pathspecs still match descendants: refuse directory prefixes in HEAD or the
	// user's index, even when the directory is gone on disk.
	for _, p := range paths {
		for _, source := range []string{commitIndex, index} {
			entries, err := runIndex(dir, source, "ls-files", "-z", "--", p)
			if err != nil {
				return err
			}
			for _, e := range strings.Split(entries, "\x00") {
				if e != "" && e != p {
					return BadReq("checkpoint paths must identify exact files")
				}
			}
		}
	}
	for _, p := range paths {
		// A path absent from HEAD and disk is already in the desired state.
		tracked, err := runIndex(dir, commitIndex, "ls-files", "--", p)
		if err != nil {
			return err
		}
		if _, err := os.Stat(filepath.Join(root, p)); err == nil || tracked != "" {
			if _, err := runIndex(dir, commitIndex, "add", "-A", "--", p); err != nil {
				return err
			}
		}
	}
	tree, err := trimmed(runIndex(dir, commitIndex, "write-tree"))
	if err != nil {
		return err
	}
	if headTree, err := trimmed(Run(dir, "rev-parse", "HEAD^{tree}")); err != nil || tree == headTree {
		return err
	}
	// The new real index: the user's index with only the selected paths replaced.
	prepared := filepath.Join(temporary, "prepared-index")
	if _, err := os.Stat(index); err == nil {
		if err := copyFile(index, prepared); err != nil {
			return err
		}
	} else if _, err := runIndex(dir, prepared, "read-tree", head); err != nil {
		return err
	}
	if _, err := runIndex(dir, prepared, append([]string{"reset", "--quiet", tree, "--"}, paths...)...); err != nil {
		return err
	}
	sha, err := trimmed(runIndex(dir, commitIndex, "commit-tree", tree, "-p", head, "-m", message))
	if err != nil {
		return err
	}
	// Compare-and-swap HEAD refuses a branch update made by someone else meanwhile.
	if err := copyFile(prepared, lock); err != nil {
		return err
	}
	if _, err := Run(dir, "update-ref", "-m", message, "HEAD", sha, head); err != nil {
		return err
	}
	if err := os.Rename(lock, index); err != nil {
		return FromIO(err)
	}
	ownsLock = false
	return nil
}

// FallbackDefaultBranch is the branch new projects start on (`init -b main`), and the default
// branch of a repo with no origin/HEAD (src/git.rs FALLBACK_DEFAULT_BRANCH).
const FallbackDefaultBranch = "main"

// DefaultBranch is the project's default branch (the live site): the branch
// refs/remotes/origin/HEAD points at, which `git clone` sets from the remote's HEAD (e.g.
// master). Without it (no origin, or an origin added after the project was made) it is
// FallbackDefaultBranch. One local symbolic-ref through the process-wide git, so it is read
// fresh each time rather than cached: `git remote set-head` can move it. It never runs
// `git remote set-head origin --auto` (a network round trip), like src/git.rs default_branch.
func DefaultBranch(dir string) string {
	out, err := Git(dir, "", nil, "symbolic-ref", "--quiet", "refs/remotes/origin/HEAD")
	if err != nil {
		return DefaultBranchFrom("", false)
	}
	return DefaultBranchFrom(out, true)
}

// DefaultBranchFrom is DefaultBranch from what `git symbolic-ref refs/remotes/origin/HEAD`
// printed (ok=false: it failed). A name that is not a plain branch name orso can pass to git
// and put in a GitHub URL as it is falls back (src/git.rs default_branch_from).
func DefaultBranchFrom(originHead string, ok bool) string {
	if !ok {
		return FallbackDefaultBranch
	}
	name, found := strings.CutPrefix(strings.TrimSpace(originHead), "refs/remotes/origin/")
	if !found || !plainBranchName(name) {
		return FallbackDefaultBranch
	}
	return name
}

// plainBranchName: domain ChangeBranch::parse's rules, not HEAD, and only letters, digits and
// . _ - / +.
func plainBranchName(b string) bool {
	if b == "" || b == "HEAD" || strings.HasPrefix(b, "-") || strings.HasPrefix(b, ".") ||
		strings.HasSuffix(b, ".") || strings.HasSuffix(b, ".lock") || strings.Contains(b, "..") {
		return false
	}
	for _, r := range b {
		if !(unicode.IsLetter(r) || unicode.IsNumber(r) || strings.ContainsRune("._-/+", r)) {
			return false
		}
	}
	return true
}

// IsDefaultBranch: branch is the default branch def in any letter case (on a case-insensitive
// filesystem Main lands on local main).
func IsDefaultBranch(branch, def string) bool { return strings.EqualFold(branch, def) }

// BranchDiff is what the checked-out branch changes against the default branch.
type BranchDiff struct {
	Base   *string `json:"base"`   // origin/<default> when the project has it, else <default>; nil with neither
	Branch *string `json:"branch"` // nil on a detached head
	Diff   string  `json:"diff"`   // from where the branch left base to the working tree
}

// GetBranchDiff: the current branch's commits plus uncommitted edits and new (untracked, not
// ignored) files, diffed from the merge base, through a throwaway index.
func GetBranchDiff(dir string) (*BranchDiff, error) {
	if err := GitIsReady(); err != nil {
		return nil, err
	}
	d := &BranchDiff{}
	if b, err := Run(dir, "symbolic-ref", "--quiet", "--short", "HEAD"); err == nil {
		if b = strings.TrimSpace(b); b != "" {
			d.Branch = &b
		}
	}
	live := DefaultBranch(dir)
	for _, candidate := range []string{"origin/" + live, live} {
		if _, err := Run(dir, "rev-parse", "--verify", "--quiet", candidate+"^{commit}"); err == nil {
			d.Base = &candidate
			break
		}
	}
	if d.Base == nil {
		return d, nil
	}
	if _, err := Run(dir, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"); err != nil {
		return d, nil
	}
	base, err := trimmed(Run(dir, "merge-base", *d.Base, "HEAD"))
	if err != nil {
		return nil, err
	}
	index := filepath.Join(os.TempDir(), fmt.Sprintf("orso-branch-diff-%d-%d.index", os.Getpid(), time.Now().UnixNano()))
	defer os.Remove(index)
	defer os.Remove(index + ".lock")
	if _, err := runIndex(dir, index, "read-tree", "HEAD"); err != nil {
		return nil, err
	}
	if _, err := runIndex(dir, index, "add", "-A", "--", "."); err != nil {
		return nil, err
	}
	if d.Diff, err = runIndex(dir, index, "diff", "--cached", "--no-color", "--no-ext-diff", "--no-textconv", "-M", base); err != nil {
		return nil, err
	}
	return d, nil
}

func trimmed(s string, err error) (string, error) { return strings.TrimSpace(s), err }

func copyFile(from, to string) error {
	b, err := os.ReadFile(from)
	if err == nil {
		err = os.WriteFile(to, b, 0o644)
	}
	return FromIO(err)
}

// signTimeout is how long a commit waits for the signer (a passphrase prompt) before giving up.
var signTimeout = 2 * time.Minute

// commitIdentity is who orso commits as where git config has no identity (SetCommitIdentity).
var commitIdentity atomic.Pointer[[2]string]

// SetCommitIdentity sets who orso's commits are by where git config has no user.name or
// user.email: the identity orso gives its projects (the signed-in GitHub user, else orso).
// Until it is set, orso <orso@localhost>. A stored value, so a commit never waits on GitHub.
func SetCommitIdentity(name, email string) { commitIdentity.Store(&[2]string{name, email}) }

// identityArgs is `-c user.name=… -c user.email=…` when git config in dir lacks either, so a
// commit never fails with "Author identity unknown" (or takes git's account@host guess),
// nothing is written to the repo, and a whole identity of the user's own wins. A half-set one
// is replaced whole, as github.Auth treats it, rather than mixing two people.
func identityArgs(dir string, env []string) []string {
	cmd, err := GitCommand("config", "--get-regexp", `^user\.(name|email)$`)
	if err != nil {
		return nil
	}
	cmd.Dir = dir
	cmd.Env = append(cmd.Env, env...)
	out, _ := cmd.Output() // exit 1: neither is set
	// "user.name " is a value (even an empty one, the user's own config); "user.name" alone is not.
	set := "\n" + string(out)
	if strings.Contains(set, "\nuser.name ") && strings.Contains(set, "\nuser.email ") {
		return nil
	}
	id := [2]string{"orso", "orso@localhost"}
	if p := commitIdentity.Load(); p != nil {
		id = *p
	}
	return []string{"-c", "user.name=" + id[0], "-c", "user.email=" + id[1]}
}
