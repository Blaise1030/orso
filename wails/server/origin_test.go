package server

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// F1.1, F1.2, F1.3 through the daemon: the repo follows origin, parsed against the configured
// GitHub git URL, and a non-GitHub origin shares and publishes as a local site does.
func TestProjectRepoFollowsOriginThroughTheDaemon(t *testing.T) {
	p := changesGithubProject(t, "main", "")
	repo := func() any {
		t.Helper()
		status, body := changesCall(t, p.d, "GET", "/api/projects", nil)
		if status != http.StatusOK {
			t.Fatal(status, body)
		}
		for _, v := range body["projects"].([]any) {
			if v := v.(map[string]any); v["id"] == p.id {
				return v["repo"]
			}
		}
		t.Fatal("project missing", body)
		return nil
	}
	if got := repo(); got != "acme/site" {
		t.Fatalf("clone under the GitHub git URL: repo = %v, want acme/site", got)
	}

	// A plain path, not under the GitHub git URL: still fetchable, so no network is needed.
	changesGit(t, p.dir, "remote", "set-url", "origin", p.remote)
	if got := repo(); got != nil {
		t.Fatalf("local-path origin: repo = %v, want null", got)
	}
	if s, v := p.call(t, "POST", "/api/changes", map[string]any{"project": p.id, "title": "New post"}); s != 201 {
		t.Fatal(s, v)
	}
	changesCommitFile(t, p.dir, "post.md", "post\n")
	branch := p.current(t)
	for _, action := range []string{"share", "publish"} {
		status, body := p.call(t, "POST", "/api/changes/"+url.PathEscape(branch)+"/"+action, map[string]any{"project": p.id})
		msg, _ := body["error"].(map[string]any)["message"].(string)
		if status != http.StatusBadRequest || !strings.Contains(msg, "no GitHub remote") {
			t.Fatalf("%s with a local-path origin: %d %v, want the local-site answer", action, status, body)
		}
	}
}
