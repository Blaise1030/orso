package projects

import (
	"context"
	"net/url"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Blaise1030/orso/wails/github"
	"github.com/Blaise1030/orso/wails/platform"
)

// originRepo is "owner/name" when dir's origin is a repo under gitURL (the GitHub git URL),
// as `<gitURL>/owner/name(.git)` or any other way git writes that repo (see repoPath); else "".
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
		path, ok = repoPath(origin, u)
	}
	if !ok {
		return ""
	}
	// The repo goes into GitHub API paths: only GitHub's own owner/name characters pass.
	repo, err := github.ValidateRepo(strings.TrimSuffix(strings.Trim(path, "/"), ".git"))
	if err != nil {
		return ""
	}
	return repo
}

// repoPath is the path of a remote on base's host: http(s) with a user in it, or SSH as
// `ssh://[user@]host/path` or `[user@]host:path`, where host can be an alias from the user's ssh config.
func repoPath(origin string, base *url.URL) (string, bool) {
	var host, path string
	if u, err := url.Parse(origin); err == nil && strings.Contains(origin, "://") {
		if u.Scheme == "http" || u.Scheme == "https" {
			path, ok := strings.CutPrefix(u.EscapedPath(), strings.TrimRight(base.Path, "/")+"/")
			return path, ok && u.RawQuery == "" && strings.EqualFold(u.Host, base.Host)
		}
		if u.Scheme != "ssh" {
			return "", false
		}
		host, path = u.Hostname(), u.EscapedPath()
	} else {
		var ok bool
		host, path, ok = strings.Cut(origin, ":")
		if !ok || strings.Contains(host, "/") { // a local path
			return "", false
		}
		host = host[strings.LastIndex(host, "@")+1:]
	}
	return path, isSSHHost(host, base.Hostname()) || isSSHHost(sshHostName(host), base.Hostname())
}

// isSSHHost: host serves want's repos over SSH. GitHub also answers on ssh.github.com, for networks
// that block port 22.
func isSSHHost(host, want string) bool {
	return strings.EqualFold(host, want) || strings.EqualFold(host, "ssh."+want)
}

var sshHostPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`) // never an option

// sshHostName is the host the user's ssh config connects to for host, or "". `ssh -G` only reads the
// config; asked every time, like origin itself, so a change to it shows without a restart.
func sshHostName(host string) string {
	if !sshHostPattern.MatchString(host) {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ssh", "-G", host)
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		if name, ok := strings.CutPrefix(line, "hostname "); ok {
			return strings.TrimSpace(name)
		}
	}
	return ""
}
