package projects

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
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
	{ID: "nextjs-starter", Name: "Next.js", Description: "A minimal Next.js site with Markdown posts.", Framework: "next"},
	{ID: "nuxt-starter", Name: "Nuxt", Description: "A minimal Nuxt site with Markdown posts.", Framework: "nuxt"},
	{ID: "eleventy-starter", Name: "11ty", Description: "A minimal 11ty site with Markdown posts.", Framework: "eleventy"},
	{ID: "sveltekit-starter", Name: "SvelteKit", Description: "A minimal SvelteKit site with Markdown posts.", Framework: "svelte"},
	{ID: "react-router-starter", Name: "Remix (React Router)", Description: "A minimal React Router (Remix) site with Markdown posts.", Framework: "react-router"},
	{ID: "tanstack-start-starter", Name: "TanStack Start", Description: "A minimal TanStack Start site with Markdown posts.", Framework: "tanstack"},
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
	if !slices.ContainsFunc(Templates, func(t Template) bool { return t.ID == id }) {
		return platform.BadReq(fmt.Sprintf("unknown template %q", id))
	}
	tmp, err := os.MkdirTemp("", "orso-template-")
	if err != nil {
		return platform.FromIO(err)
	}
	defer os.RemoveAll(tmp)
	// The repo is public: never ask for credentials (no prompt, askpass, helper or ssh
	// passphrase), so a missing repo or tag fails at once instead of waiting on a dialog.
	env := []string{"GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "SSH_ASKPASS=", "GCM_INTERACTIVE=never",
		"GIT_SSH_COMMAND=ssh -o BatchMode=yes", "GIT_CONFIG_COUNT=2",
		"GIT_CONFIG_KEY_0=credential.helper", "GIT_CONFIG_VALUE_0=", "GIT_CONFIG_KEY_1=core.askPass", "GIT_CONFIG_VALUE_1="}
	err = git(tmp, env, cloneTimeout, "clone", "--depth", "1", "--filter=blob:none", "--sparse",
		"--branch", templateRef(platform.Version), "--", r.opts.TemplateRepo, ".")
	if err == nil {
		err = git(tmp, env, cloneTimeout, "sparse-checkout", "set", "templates/"+id)
	}
	// The template is opened through the clone's root, so neither a link in it nor a linked
	// templates/ can lead out of the template (#511): such a link fails the download instead of
	// copying, say, the user's SSH key. Links that stay in the template (each one's
	// CLAUDE.md -> AGENTS.md) are copied as the files they point to.
	var root *os.Root
	if err == nil {
		var repo *os.Root
		if repo, err = os.OpenRoot(tmp); err == nil {
			root, err = repo.OpenRoot(filepath.Join("templates", id))
			repo.Close()
		}
		if err != nil {
			err = fmt.Errorf("templates/%s is not in %s at %s: %w", id, r.opts.TemplateRepo, templateRef(platform.Version), err)
		}
	}
	if err != nil {
		// Git's own output goes to the log, not to the user: it reads as noise in the dialog.
		log.Printf("orso: downloading template %s: %v", id, err)
		return platform.GithubErr(fmt.Sprintf("Couldn't download the %s template. Check your internet connection and try again.", id))
	}
	defer root.Close()
	// A template's own .git is never copied: the project gets a fresh repo.
	return platform.FromIO(extract(root.FS(), dir, []string{".git"}))
}
