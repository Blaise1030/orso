package projects

import (
	"net/url"
	"path/filepath"
	"strings"

	"github.com/Blaise1030/orso/wails/platform"
)

// originRepo is "owner/name" when dir's origin is a repo under gitURL (the GitHub git URL),
// as `<gitURL>/owner/name(.git)` or `git@<its host>:owner/name(.git)`; else "", git errors included.
// Read on every call, so a remote added outside orso shows at once.
func originRepo(dir, gitURL string) string {
	// The ceiling stops git borrowing the origin of a repo around a project that has no .git.
	ceiling := "GIT_CEILING_DIRECTORIES=" + filepath.Dir(dir)
	out, err := platform.Git(dir, "", []string{ceiling}, "config", "--get", "remote.origin.url")
	if err != nil || gitURL == "" {
		return ""
	}
	origin := strings.TrimSpace(out)
	base := strings.TrimRight(gitURL, "/")
	path, ok := strings.CutPrefix(origin, base+"/")
	if u, err := url.Parse(base); !ok && err == nil && u.Host != "" {
		path, ok = strings.CutPrefix(origin, "git@"+u.Host+":")
	}
	owner, name, _ := strings.Cut(strings.TrimSuffix(path, ".git"), "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return ""
	}
	return owner + "/" + name
}
