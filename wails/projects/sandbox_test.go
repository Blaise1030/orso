package projects

// F7.1 (#365): delete must refuse a project folder that is a symlink, so it never removes
// anything through a link that points outside the projects folder.

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestDeleteRefusesAProjectFolderThatIsASymlink(t *testing.T) {
	tmp := t.TempDir()
	projects := filepath.Join(tmp, "projects")
	a := app(t, projects)
	id := a.create(t, "Linked")["id"].(string)
	dir := filepath.Join(projects, id)
	outside := filepath.Join(tmp, "outside")
	if err := os.Rename(dir, outside); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, dir); err != nil {
		t.Fatal(err)
	}

	status, v := a.call("DELETE", "/api/projects/"+id+"?confirm=true", nil)
	if status != http.StatusForbidden || errCode(v) != "SANDBOX" {
		t.Fatalf("delete through a symlink: %d %v; want 403 SANDBOX", status, v)
	}
	if fi, err := os.Lstat(dir); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the link was touched: %v", err)
	}
	if !exists(filepath.Join(outside, "package.json")) || len(a.list(t)) != 1 {
		t.Fatal("the linked folder or the registry entry was removed")
	}
}
