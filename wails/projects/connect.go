package projects

import (
	"path/filepath"
	"strings"

	"github.com/Blaise1030/orso/wails/platform"
)

// Connect links project id to the GitHub repo (owner/name) at url, then uploads the local main
// when GitHub has no branches yet. env authenticates git to GitHub. It answers the project and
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
	if err := git(p.Dir, env, cloneTimeout, "fetch", "origin"); err != nil {
		return Info{}, false, err
	}
	// shortcut: any branch on GitHub is refused, until linking a non-empty repo lands (slice 2).
	if refs, _ := platform.Git(p.Dir, "", nil, "for-each-ref", "--count=1", "refs/remotes/origin"); strings.TrimSpace(refs) != "" {
		if added {
			_ = git(p.Dir, nil, 0, "remote", "remove", "origin") // also drops the fetched refs
		}
		return Info{}, false, platform.Conflict(repo + " already has other files. Create a new repository instead.").WithReason("unrelated_history")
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
