package projects

import (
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
	} else if !strings.EqualFold(originRepo(p.Dir, r.opts.GitURL), repo) {
		return Info{}, false, platform.Conflict("This site is already connected somewhere else.").WithReason("has_origin")
	}
	if err := git(p.Dir, env, cloneTimeout, "fetch", "--no-tags", "origin"); err != nil {
		return Info{}, false, err
	}
	// A repo with branches is linked only when its default branch shares history with main;
	// then that branch is the live one and nothing is pushed.
	if refs, _ := platform.Git(p.Dir, "", nil, "for-each-ref", "--count=1", "refs/remotes/origin"); strings.TrimSpace(refs) != "" {
		undo := func() {
			if added {
				_ = git(p.Dir, nil, 0, "remote", "remove", "origin") // also drops the fetched refs
			}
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
	if err := git(p.Dir, env, cloneTimeout, "push", "-u", "origin", "main"); err != nil {
		return Info{}, false, err
	}
	if err := git(p.Dir, nil, 0, "remote", "set-head", "origin", "main"); err != nil {
		return Info{}, false, err
	}
	info, _ := r.Info(id)
	return info, true, nil
}
