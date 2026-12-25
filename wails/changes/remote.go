package changes

// The remote half of src/changes/mod.rs: pushing and combining a shared change, picking up a
// task PR's branch, cleaning up a merged change and deleting a change on GitHub.

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/Blaise1030/orso/wails/platform"
)

// RequireChange: a GitHub project (repo != "") cannot be edited on its default branch (the live
// site); local-only projects can.
func RequireChange(dir, repo string) error {
	if repo == "" {
		return nil
	}
	branch, err := currentBranch(dir)
	if err != nil {
		return err
	}
	if branch == DefaultBranch(dir) {
		return platform.ChangeRequired("Start a change first — the live site can't be edited directly")
	}
	return nil
}

// Integration is what a change needs before it can be pushed over its remote copy: Incoming
// is "" when it is ready, else the remote tip whose commits collide with the change's own.
type Integration struct{ Incoming string }

// IntegrateRemote brings a change up to date with its remote copy before pushing, so a shared
// change never needs a force-push. Remote commits are merged in (never replayed): a clean
// merge commits as author, a collision is reported with the remote tip.
func IntegrateRemote(dir, branch string, env []string, author Identity) (Integration, error) {
	if !IsTaskBranch(dir, branch) {
		return Integration{}, platform.BadReq("not a change branch")
	}
	if !branchExists(dir, branch) {
		return Integration{}, platform.Enoent("no such branch: " + branch)
	}
	if !hasRemote(dir, "origin") {
		return Integration{}, nil
	}
	l := platform.Lock(dir)
	l.Lock()
	defer l.Unlock()
	local, err := revParse(dir, "refs/heads/"+branch)
	if err != nil {
		return Integration{}, err
	}
	remoteRef := "refs/remotes/origin/" + branch
	if _, err := run(dir, env, "fetch", "origin", "+refs/heads/"+branch+":"+remoteRef); err != nil {
		// No such branch on the remote yet (the first push creates it); a stale tracking ref
		// means the fetch itself failed, so report that instead of pushing blindly.
		if _, missing := revParse(dir, remoteRef); missing != nil {
			return Integration{}, nil
		}
		return Integration{}, err
	}
	remote, err := revParse(dir, remoteRef)
	if err != nil {
		return Integration{}, err
	}
	if remote == local || isAncestor(dir, remote, local) {
		return Integration{}, nil
	}
	if isAncestor(dir, local, remote) {
		return Integration{}, advanceChange(dir, branch, local, remote)
	}
	tree, err := mergeTree(dir, local, remote)
	if err != nil {
		return Integration{}, err
	}
	if tree == "" {
		return Integration{Incoming: remote}, nil
	}
	commit, err := MergeCommit(dir, tree, local, remote, author, "Merge origin/"+branch)
	if err != nil {
		return Integration{}, err
	}
	return Integration{}, advanceChange(dir, branch, local, commit)
}

// advanceChange moves branch from old to target, updating the working tree when it is checked
// out. Uncommitted edits and untracked files in the way are refused.
func advanceChange(dir, branch, old, target string) error {
	if current, err := currentBranch(dir); err != nil {
		return err
	} else if current == branch {
		if err := ensureClean(dir, "updating this draft"); err != nil {
			return err
		}
		if err := ensureNoUntrackedInTheWay(dir, target, DefaultBranch(dir)); err != nil {
			return err
		}
	}
	return AdvanceBranch(dir, branch, old, target)
}

// unsentWorkflows are the files under .github/workflows that tip, a commit of branch, changes and
// GitHub doesn't have that way yet: they differ from the live branch, and origin/branch doesn't make
// the same change. A deleted file counts, and a rename is both its names.
func unsentWorkflows(dir, branch, tip string, env []string) ([]string, error) {
	live, err := gitHubTip(dir, DefaultBranch(dir), env)
	if err != nil {
		return nil, err
	}
	paths, err := draftWorkflows(dir, live, tip)
	if err != nil || len(paths) == 0 {
		return nil, err
	}
	if live != "" {
		differ, err := changedWorkflows(dir, live, tip)
		if err != nil {
			return nil, err
		}
		paths = slices.DeleteFunc(paths, func(p string) bool { return !slices.Contains(differ, p) })
	}
	shared, err := gitHubTip(dir, branch, env)
	if err != nil || shared == "" {
		return paths, err
	}
	sent, err := draftWorkflows(dir, live, shared)
	if err != nil {
		return nil, err
	}
	differ, err := changedWorkflows(dir, shared, tip)
	return slices.DeleteFunc(paths, func(p string) bool {
		return slices.Contains(sent, p) && !slices.Contains(differ, p)
	}), err
}

// gitHubTip is the commit GitHub has for branch, fetched when missing here, or "" when GitHub has no
// such branch. The clone's refs/remotes/origin can't answer this: the assistant's git can move them.
func gitHubTip(dir, branch string, env []string) (string, error) {
	ref := "refs/heads/" + branch
	out, err := run(dir, env, "ls-remote", "origin", ref)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(out, "\n") {
		sha, name, _ := strings.Cut(strings.TrimSpace(line), "\t")
		if name != ref {
			continue
		}
		if !ok(dir, "cat-file", "-e", sha+"^{commit}") {
			_, err = run(dir, env, "fetch", "origin", ref)
		}
		return sha, err
	}
	return "", nil
}

// asPushed makes git read commits as a push sends them: replace refs change only what git shows.
var asPushed = []string{"GIT_NO_REPLACE_OBJECTS=1"}

// draftWorkflows are the workflow files commit changed itself: since it last met live, the live
// branch's tip, so not what only came from there. With nothing in common, every one it has.
func draftWorkflows(dir, live, commit string) ([]string, error) {
	base, err := run(dir, asPushed, "merge-base", live, commit)
	if err != nil {
		if base, err = run(dir, asPushed, "hash-object", "-t", "tree", "/dev/null"); err != nil { // the empty tree
			return nil, err
		}
	}
	return changedWorkflows(dir, strings.TrimSpace(base), commit)
}

// changedWorkflows are the files under .github/workflows that differ between commits a and b.
func changedWorkflows(dir, a, b string) ([]string, error) {
	out, err := run(dir, asPushed, "diff-tree", "-r", "-z", "--name-only", "--no-renames", a, b, "--", ".github/workflows")
	return strings.FieldsFunc(out, func(r rune) bool { return r == 0 }), err
}

// Push sends commit to origin as branch (authenticated through env, the GitHub git env).
func Push(dir, branch, commit string, env []string) error {
	if !IsTaskBranch(dir, branch) {
		return platform.BadReq("not a change branch")
	}
	if !branchExists(dir, branch) {
		return platform.Enoent("no such branch: " + branch)
	}
	if _, err := run(dir, env, "push", "origin", commit+":refs/heads/"+branch); err != nil {
		return err
	}
	// -u needs a branch, not a commit, and --set-upstream-to fails in a single-branch clone, where this
	// is the only trace of the push (mayBeOnGitHub).
	_, _ = git(dir, "config", "branch."+branch+".remote", "origin")
	_, _ = git(dir, "config", "branch."+branch+".merge", "refs/heads/"+branch)
	return nil
}

// Description is what the writer said the change is for, "" when nothing.
func Description(dir, branch string) string {
	out, _ := git(dir, "config", "--get", "branch."+branch+".orsoDescription")
	return strings.TrimSpace(out)
}

// markTask marks branch as a task. The caller holds platform.Lock(dir).
func markTask(dir, branch string) error {
	if strings.HasPrefix(branch, "content/") {
		return nil
	}
	_, err := git(dir, "config", "branch."+branch+".orsoTask", "true")
	return err
}

// HasLocalBranch: branch exists locally.
func HasLocalBranch(dir, branch string) bool { return branchExists(dir, branch) }

// validBranchName is src/domain/ids.rs ChangeBranch::parse.
func validBranchName(b string) bool {
	if b == "" || strings.HasPrefix(b, "-") || strings.HasPrefix(b, ".") || strings.HasSuffix(b, ".") ||
		strings.HasSuffix(b, ".lock") || strings.Contains(b, "..") || strings.Contains(b, " ") {
		return false
	}
	for _, r := range b {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// PickUp checks out a task PR's branch: fetch origin/<branch> with env, create branch tracking
// it, mark it as a task when it is not content/*, and check it out. An existing local branch
// is marked and switched to. Needs a clean tree; never the default branch. The caller checks that branch is
// an open task PR's head.
func PickUp(dir, branch string, env []string) (*Change, error) {
	if !validBranchName(branch) || IsDefaultBranch(branch, DefaultBranch(dir)) {
		return nil, platform.BadReq("not a branch to pick up: " + branch)
	}
	if err := ensureClean(dir, "switching drafts"); err != nil {
		return nil, err
	}
	l := platform.Lock(dir)
	if branchExists(dir, branch) {
		l.Lock()
		err := markTask(dir, branch)
		l.Unlock()
		if err != nil {
			return nil, err
		}
		return Switch(dir, branch)
	}
	l.Lock()
	defer l.Unlock()
	if _, err := run(dir, env, "fetch", "origin", "+refs/heads/"+branch+":refs/remotes/origin/"+branch); err != nil {
		var e *platform.Error
		if errors.As(err, &e) {
			return nil, platform.Rephrase(e, "Couldn't fetch "+branch+": "+e.Message)
		}
		return nil, err
	}
	if _, err := run(dir, allowCheckout, "checkout", "-b", branch, "--track", "origin/"+branch); err != nil {
		return nil, err
	}
	if err := markTask(dir, branch); err != nil {
		return nil, err
	}
	return &Change{Branch: branch, Title: branchTitle(dir, branch)}, nil
}

// PRMerge is what GitHub says about a change's pull request, for Cleanup.
type PRMerge struct {
	Merged  bool   // the PR is merged
	HeadSHA string // the commit it merged
	Unknown error  // GitHub couldn't be asked; returned if git alone can't decide
}

// CheckCleanup is Cleanup's cheap local checks: a content/* branch that exists, a clean tree.
func CheckCleanup(dir, branch string) error {
	if !strings.HasPrefix(branch, "content/") {
		return platform.BadReq("branch must be a content/* change")
	}
	if !branchExists(dir, branch) {
		return platform.Enoent("no such change: " + branch)
	}
	return ensureClean(dir, "cleaning up")
}

// PRMatches: a PR whose head is headSHA is about branch's work (its tip or an ancestor). An empty
// draft has no work, so a PR that main holds belongs to an earlier draft of that name.
func PRMatches(dir, branch, headSHA string) bool {
	return headSHA != "" && isAncestor(dir, headSHA, "refs/heads/"+branch) && !isEmptyDraft(dir, branch)
}

// Cleanup deletes a merged change's local branch after bringing the default branch (main unless
// origin/HEAD names another) up to date and checking it out. Merged: the merged PR's head is the
// tip (squash merges), or the latest default branch contains the branch's own commits, or it was
// merged before its tip and its files are exactly the latest default branch's. Anything else is
// refused. Without origin, a PR proving the merge still lets it go ahead, leaving the default
// branch as it was (mainUpdated false).
func Cleanup(dir, branch string, pr PRMerge, env []string) (mainUpdated bool, err error) {
	if err := CheckCleanup(dir, branch); err != nil {
		return false, err
	}
	tip, err := revParse(dir, "refs/heads/"+branch)
	if err != nil {
		return false, err
	}
	mergedByPR := pr.Merged && pr.HeadSHA == tip
	live := DefaultBranch(dir)
	remote := hasRemote(dir, "origin")
	fetched := false
	if remote {
		if _, err := run(dir, env, "fetch", "origin", live); err == nil {
			fetched = true
		} else if !mergedByPR {
			var e *platform.Error
			if errors.As(err, &e) {
				return false, platform.Rephrase(e, "Couldn't get the latest "+live+" to check this change: "+e.Message)
			}
			return false, err
		}
	}
	latest := live
	if fetched {
		latest = "origin/" + live
	}
	if !mergedByPR {
		merged, err := mergedInto(dir, tip, latest)
		if err != nil {
			return false, err
		}
		if !merged {
			// GitHub may be unavailable; the branch as pushed is the PR's head in practice, so
			// a merged remote-tracking branch still proves the merge.
			before := false
			if pushed, err := revParse(dir, "refs/remotes/origin/"+branch); err == nil && pushed != "" {
				before, _ = mergedInto(dir, pushed, latest)
			}
			before = before || pr.Merged && PRMatches(dir, branch, pr.HeadSHA)
			if !before {
				if pr.Unknown != nil {
					return false, pr.Unknown
				}
				return false, platform.Conflict("This change isn't published yet — publish it first")
			}
			// Commits after a squash merge are usually only Get latest bringing main back in.
			if !sameFiles(dir, tip, latest) {
				return false, platform.Conflict("This change has edits made after it was published — share them before cleaning up")
			}
		}
	}
	if fetched && !isAncestor(dir, "refs/heads/"+live, latest) {
		return false, platform.Conflict("Local " + live + " has commits that aren't on GitHub, so it can't be updated")
	}
	l := platform.Lock(dir)
	l.Lock()
	unlock := sync.OnceFunc(l.Unlock)
	defer unlock()
	// The checks above ran without the lock, and work may have been saved while waiting for it.
	if err := ensureClean(dir, "cleaning up"); err != nil {
		return false, err
	}
	if !TipIs(dir, branch, tip) {
		return false, platform.Conflict("This change was just edited — check it, then try again")
	}
	original, err := currentBranch(dir)
	if err != nil {
		return false, err
	}
	if _, err := git(dir, "checkout", live); err != nil {
		return false, err
	}
	if fetched {
		if _, err := git(dir, "merge", "--ff-only", latest); err != nil {
			if original != "" && original != live {
				_, _ = git(dir, "checkout", original)
			}
			return false, err
		}
	}
	// -D: a squash-merged tip is never an ancestor of main.
	if _, err := git(dir, "branch", "-D", branch); err != nil {
		return false, err
	}
	// Best effort: delete the merged branch on GitHub too, but only while it is where we last
	// saw it (a lease), so someone's newer push is never thrown away.
	pushed, seen := revParse(dir, "refs/remotes/origin/"+branch)
	unlock() // the push waits on GitHub
	if remote && seen == nil {
		_, _ = run(dir, env, "push", "--force-with-lease=refs/heads/"+branch+":"+pushed, "origin", ":refs/heads/"+branch)
	}
	return fetched || !remote, nil
}

// IsCheckedOut: branch is the checked-out branch.
func IsCheckedOut(dir, branch string) (bool, error) {
	current, err := currentBranch(dir)
	return current == branch, err
}

// WasPushed: origin has branch as of the last fetch or push.
func WasPushed(dir, branch string) bool {
	_, err := revParse(dir, "refs/remotes/origin/"+branch)
	return err == nil
}

// DeleteRemote deletes branch on origin; one already gone there counts as deleted.
func DeleteRemote(dir, branch string, env []string) error {
	if !strings.HasPrefix(branch, "content/") {
		return platform.BadReq("not a change branch")
	}
	if !hasRemote(dir, "origin") {
		return nil
	}
	ref := "refs/heads/" + branch
	listed, err := run(dir, env, "ls-remote", "origin", ref)
	if err != nil {
		return err
	}
	if strings.TrimSpace(listed) != "" {
		if _, err := run(dir, env, "push", "origin", ":"+ref); err != nil {
			return err
		}
	}
	_, _ = git(dir, "update-ref", "-d", "refs/remotes/origin/"+branch)
	return nil
}

// sameFiles: commits a and b hold identical trees.
func sameFiles(dir, a, b string) bool {
	ta, e1 := revParse(dir, a+"^{tree}")
	tb, e2 := revParse(dir, b+"^{tree}")
	return e1 == nil && e2 == nil && ta == tb
}

// mergedInto: tip is in mainRef and not on its first-parent line — the branch had commits of
// its own that were merged, rather than never moving off main.
func mergedInto(dir, tip, mainRef string) (bool, error) {
	if !isAncestor(dir, tip, mainRef) {
		return false, nil
	}
	line, err := git(dir, "rev-list", "--first-parent", mainRef)
	if err != nil {
		return false, err
	}
	for _, c := range strings.Split(line, "\n") {
		if strings.TrimSpace(c) == tip {
			return false, nil
		}
	}
	return true, nil
}
