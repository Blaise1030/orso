package projects

import (
	"net/url"
	"path/filepath"
	"strings"

	"github.com/Blaise1030/orso/wails/github"
	"github.com/Blaise1030/orso/wails/platform"
)

// originRepo is "owner/name" when dir's origin is a repo under gitURL (the GitHub git URL),
// as `<gitURL>/owner/name(.git)` or `git@<its host>:owner/name(.git)`; else "".
// Read on every call, so a remote added outside orso shows at once. Any git error, including
// git still downloading at start, gives "" (spec F1.2): that project acts as a local site until
// git answers, and Share and Publish need git anyway.
func originRepo(dir, gitURL string) string {
	if gitURL == "" {
		return ""
	}
	// The ceiling stops git borrowing the origin of a repo around a project that has no .git.
	ceiling := "GIT_CEILING_DIRECTORIES=" + filepath.Dir(dir)
	out, err := platform.Git(dir, "", []string{ceiling}, "config", "--local", "--get", "remote.origin.url")
	if err != nil {
		return ""
	}
	origin := strings.TrimSpace(out)
	base := strings.TrimRight(gitURL, "/")
	path, ok := strings.CutPrefix(origin, base+"/")
	if u, err := url.Parse(base); !ok && err == nil && u.Host != "" {
		path, ok = strings.CutPrefix(origin, "git@"+u.Host+":")
	}
	if !ok {
		return ""
	}
	// The repo goes into GitHub API paths: only GitHub's own owner/name characters pass.
	repo, err := github.ValidateRepo(strings.TrimSuffix(path, ".git"))
	if err != nil {
		return ""
	}
	return repo
}
