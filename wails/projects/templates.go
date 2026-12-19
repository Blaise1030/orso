package projects

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Blaise1030/orso/wails/platform"
)

// Template is a starter a new project can be made from; its files live in this repo under
// templates/<ID>, and the daemon downloads them when a project is created.
type Template struct {
	ID          string `json:"id"`          // also the folder under templates/
	Name        string `json:"name"`        // "Astro"
	Description string `json:"description"` // one line for the card
	Framework   string `json:"framework"`   // icon key the web app maps to an icon
}

// Templates are the starters, in the order the gallery shows them.
var Templates = []Template{
	{ID: "astro-starter", Name: "Astro", Description: "A blog-ready Astro site with Markdown posts.", Framework: "astro"},
}

// DefaultTemplate is the template a project gets when none is named.
const DefaultTemplate = "astro-starter"

// TemplateRepo is the git URL of the repo holding templates/, under the GitHub git URL base.
func TemplateRepo(gitURL string) string {
	return strings.TrimRight(gitURL, "/") + "/Blaise1030/orso.git"
}

// templateRef is the ref templates are downloaded from: the app's release tag, or main for a
// dev build.
func templateRef(version string) string {
	if version == "dev" {
		return "main"
	}
	return "v" + version
}

// downloadTemplate writes template id's files into dir: a shallow, sparse clone of the
// template repo at templateRef, of templates/<id> only, copied without the clone's .git.
func (r *Registry) downloadTemplate(id, dir string) error {
	tmp, err := os.MkdirTemp("", "orso-template-")
	if err != nil {
		return platform.FromIO(err)
	}
	defer os.RemoveAll(tmp)
	// Never prompt for credentials: a missing repo or tag must fail, not hang.
	env := []string{"GIT_TERMINAL_PROMPT=0"}
	err = git(tmp, env, cloneTimeout, "clone", "--depth", "1", "--filter=blob:none", "--sparse",
		"--branch", templateRef(platform.Version), "--", r.opts.TemplateRepo, ".")
	if err == nil {
		err = git(tmp, env, cloneTimeout, "sparse-checkout", "set", "templates/"+id)
	}
	if err != nil {
		return platform.GithubErr(fmt.Sprintf("Couldn't download the %s template. Check your internet connection and try again. (%v)", id, err))
	}
	return platform.FromIO(extract(os.DirFS(filepath.Join(tmp, "templates", id)), dir, nil))
}
