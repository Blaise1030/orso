package projects

// POST /api/projects/open: a git repo elsewhere on this machine becomes a project where it is,
// and removing that project never touches its folder.

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func localRepo(t *testing.T, parent, name string) string {
	t.Helper()
	dir := filepath.Join(parent, name)
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestOpenLocalFolderKeepsItWhereItIsAndRemoveOnlyForgetsIt(t *testing.T) {
	tmp := t.TempDir()
	projects := filepath.Join(tmp, "projects")
	a := app(t, projects)
	repo := localRepo(t, tmp, "My Site")
	real, _ := filepath.EvalSymlinks(repo)

	status, body := a.call("POST", "/api/projects/open", map[string]any{"path": repo})
	if status != http.StatusCreated || body["name"] != "My Site" || body["local"] != true {
		t.Fatalf("open: %d %v", status, body)
	}
	id := body["id"].(string)
	if p, _ := a.reg.Get(id); p.Dir != real {
		t.Fatalf("dir = %q, want %q", p.Dir, real)
	}
	if exists(filepath.Join(projects, id)) {
		t.Fatal("opening a local folder must not copy it into the projects dir")
	}

	// Opening it again is the same project.
	status, again := a.call("POST", "/api/projects/open", map[string]any{"path": repo})
	if status != http.StatusOK || again["id"] != id || len(a.list(t)) != 1 {
		t.Fatalf("reopen: %d %v, %d projects", status, again, len(a.list(t)))
	}

	// It survives a restart.
	if p, ok := openReg(t, projects, false).Get(id); !ok || p.Dir != real || !p.Local {
		t.Fatalf("after restart: %+v %v", p, ok)
	}

	status, body = a.call("DELETE", "/api/projects/"+id+"?confirm=true", nil)
	if status != http.StatusOK {
		t.Fatalf("remove: %d %v", status, body)
	}
	if !isFile(filepath.Join(repo, "index.html")) || !isDir(filepath.Join(repo, ".git")) {
		t.Fatal("removing a local project deleted files from its folder")
	}
	if len(a.list(t)) != 0 {
		t.Fatal("the project is still listed")
	}
}

func TestOpenLocalRefusesUnsafeOrNonRepoFolders(t *testing.T) {
	tmp := t.TempDir()
	projects := filepath.Join(tmp, "projects")
	a := app(t, projects)
	inside := localRepo(t, projects, "inside")
	plain := filepath.Join(tmp, "plain")
	_ = os.MkdirAll(plain, 0o755)
	home, _ := os.UserHomeDir()

	for name, path := range map[string]string{
		"relative":         "site",
		"missing":          filepath.Join(tmp, "nope"),
		"not a git repo":   plain,
		"disk root":        "/",
		"home folder":      home,
		"the projects dir": projects,
		"inside it":        inside,
		"holding it":       tmp,
	} {
		status, body := a.call("POST", "/api/projects/open", map[string]any{"path": path})
		if status != http.StatusBadRequest || errCode(body) != "BADREQ" {
			t.Errorf("%s (%s): %d %v", name, path, status, body)
		}
	}
	if status, _ := a.call("POST", "/api/projects/open", map[string]any{}); status != http.StatusBadRequest {
		t.Errorf("missing path: %d", status)
	}
	if n := len(a.list(t)); n != 0 {
		t.Fatalf("%d projects added", n)
	}
}
