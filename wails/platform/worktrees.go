package platform

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// RemoveWorktreesUnder removes each of repo's worktrees at or under one of dirs: git's entry for
// it, and its folder if still there. Unlike `git worktree prune`, it leaves every other entry,
// such as a user's worktree on an unplugged drive. A worktree git won't remove (its .git file
// gone, say) loses its folder and is tried again. git_not_ready passes through.
func RemoveWorktreesUnder(repo string, dirs ...string) error {
	out, err := Git(repo, "", nil, "worktree", "list", "--porcelain")
	if err != nil {
		return err
	}
	var errs []error
	// The first line names repo's own checkout, never removed.
	for _, line := range strings.Split(out, "\n")[1:] {
		path, ok := strings.CutPrefix(line, "worktree ")
		if !ok || !under(path, dirs) {
			continue
		}
		if _, err := Git(repo, "", nil, "worktree", "remove", "--force", path); err != nil {
			_ = os.RemoveAll(path)
			if _, err := Git(repo, "", nil, "worktree", "remove", "--force", path); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// under is whether path is one of dirs or inside one. Git lists real paths, so each dir is
// compared as given and with its parent's symlinks resolved; never its own, so a dir swapped
// for a link can't reach the link's target. A path git lists unnormalised (an edited .git can
// say anything) and a dir that is relative or the root match nothing.
func under(path string, dirs []string) bool {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return false
	}
	for _, dir := range dirs {
		dir = filepath.Clean(dir)
		if !filepath.IsAbs(dir) || filepath.Dir(dir) == dir {
			continue
		}
		for _, d := range []string{dir, filepath.Join(realPath(filepath.Dir(dir)), filepath.Base(dir))} {
			if path == d || strings.HasPrefix(path, d+string(filepath.Separator)) {
				return true
			}
		}
	}
	return false
}

// realPath is p with symlinks resolved; a missing end is kept as it is.
func realPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	if parent := filepath.Dir(p); parent != p {
		return filepath.Join(realPath(parent), filepath.Base(p))
	}
	return p
}
