package projects

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/Blaise1030/orso/wails/platform"
)

// Connect links project id to the GitHub repo (owner/name) at url, then uploads the local main
// when GitHub has no branches yet; a repo with branches is linked only when its default branch
// shares history with main. env authenticates git to GitHub. It answers the project and
// whether main was uploaded. An origin pointing elsewhere is refused and left as it is; a push
// that fails keeps the origin, so connecting again retries the upload.
func (r *Registry) Connect(id, repo, url string, env []string) (Info, bool, error) {
	p, ok := r.Get(id)
	if !ok {
		return Info{}, false, noSuch(id)
	}
	// Without a repo of its own, git would act on a repo around the project and push that.
	ceiling := "GIT_CEILING_DIRECTORIES=" + filepath.Dir(p.Dir)
	if _, err := platform.Git(p.Dir, "", []string{ceiling}, "rev-parse", "--git-dir"); err != nil {
		return Info{}, false, platform.BadReq("this project isn't a git repository")
	}
	added := false
	if out, _ := platform.Git(p.Dir, "", nil, "config", "--local", "--get", "remote.origin.url"); strings.TrimSpace(out) == "" {
		if err := git(p.Dir, nil, 0, "remote", "add", "origin", url); err != nil {
			return Info{}, false, err
		}
		added = true
	} else if at, err := originRepo(p.Dir, r.opts.GitURL); err != nil {
		return Info{}, false, err
	} else if !strings.EqualFold(at, repo) {
		return Info{}, false, platform.Conflict("This site is already connected somewhere else.").WithReason("has_origin")
	}
	if err := git(p.Dir, env, cloneTimeout, "fetch", "--prune", "--no-tags", "origin"); err != nil {
		if added {
			_ = git(p.Dir, nil, 0, "remote", "remove", "origin")
		}
		return Info{}, false, err
	}
	// A repo with branches is linked only when its default branch shares history with main;
	// then that branch is the live one and nothing is pushed.
	if refs, _ := platform.Git(p.Dir, "", nil, "for-each-ref", "--count=1", "refs/remotes/origin"); strings.TrimSpace(refs) != "" {
		// undo takes back the origin this call added, or else the refs it fetched, so a refused
		// repo never looks like the site was uploaded there.
		undo := func() {
			if added {
				_ = git(p.Dir, nil, 0, "remote", "remove", "origin") // also drops the fetched refs
				return
			}
			out, _ := platform.Git(p.Dir, "", nil, "for-each-ref", "--format=%(refname)", "refs/remotes/origin")
			for _, ref := range strings.Fields(out) {
				_ = git(p.Dir, nil, 0, "update-ref", "--no-deref", "-d", ref)
			}
		}
		if _, err := platform.Git(p.Dir, "", nil, "rev-parse", "--verify", "--quiet", "refs/heads/main"); err != nil {
			undo()
			return Info{}, false, platform.BadReq("This site has no main branch to compare with " + repo + ".")
		}
		if err := git(p.Dir, env, cloneTimeout, "remote", "set-head", "origin", "--auto"); err != nil {
			undo()
			return Info{}, false, err
		}
		if _, err := platform.Git(p.Dir, "", nil, "merge-base", "refs/heads/main", "refs/remotes/origin/HEAD"); err != nil {
			undo()
			return Info{}, false, platform.Conflict(repo + " already has other files. Create a new repository on GitHub instead.").WithReason("unrelated_history")
		}
		info, _ := r.Info(id)
		return info, false, nil
	}
	// A failed upload keeps origin (the link) and says push_failed, or workflow_not_allowed when the
	// writer must approve orso's permission first, so the dialog offers Retry.
	if _, err := platform.Git(p.Dir, "", nil, "rev-parse", "--verify", "--quiet", "refs/heads/main"); err != nil {
		return Info{}, false, platform.GitErr("This site has no main branch to upload.").WithReason("push_failed")
	}
	if err := git(p.Dir, env, cloneTimeout, "push", "-u", "origin", "main"); err != nil {
		var e *platform.Error
		if errors.As(err, &e) && e.Reason == "workflow_not_allowed" {
			return Info{}, false, err
		}
		return Info{}, false, platform.GitErr(err.Error()).WithReason("push_failed")
	}
	if err := git(p.Dir, nil, 0, "remote", "set-head", "origin", "main"); err != nil {
		return Info{}, false, err
	}
	info, _ := r.Info(id)
	return info, true, nil
}
