package projects

// Framework templates (docs/specs/2026-12-19-framework-templates.md): a new project's template
// is downloaded from the orso repo at the app's release tag, never embedded in the app.

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/content"
	"github.com/Blaise1030/orso/wails/platform"
	"github.com/Blaise1030/orso/wails/settings"
	"gopkg.in/yaml.v3"
)

// files lists every file under dir (forward slashes), skipping .git and the bundled skills,
// which ExtractSkills refreshes over the template's own copies.
func files(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := filepath.ToSlash(must(filepath.Rel(dir, p)))
		if rel == ".git" {
			return filepath.SkipDir
		}
		for _, tree := range siteSkillTrees {
			for _, name := range BundledSkillNames {
				if rel == tree+"/"+name {
					return filepath.SkipDir
				}
			}
		}
		if !d.IsDir() {
			out = append(out, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

// F2.6
func TestTemplatesComeFromTheReleaseTagOrMainForADevBuild(t *testing.T) {
	for version, want := range map[string]string{"dev": "main", "0.1.37": "v0.1.37", "1.0.0": "v1.0.0"} {
		if got := templateRef(version); got != want {
			t.Errorf("templateRef(%q) = %q, want %q", version, got, want)
		}
	}
	if got := TemplateRepo("https://github.com/"); got != "https://github.com/Blaise1030/orso.git" {
		t.Errorf("TemplateRepo = %q", got)
	}
}

// F2.6: a release build downloads the tag named for its version, and fails when it is missing.
func TestAReleaseBuildDownloadsItsVersionsTag(t *testing.T) {
	// Sets the process-wide version: this package runs no tests in parallel (t.Parallel).
	previous := platform.Version
	platform.Version = "9.9.9"
	t.Cleanup(func() { platform.Version = previous })
	tmp := t.TempDir()
	reg := openReg(t, filepath.Join(tmp, "projects"), false)
	if _, err := reg.Create("site"); err == nil {
		t.Fatal("created from main although v9.9.9 does not exist")
	}
	// The tag points at a commit main doesn't have: only a download of the tag has its file.
	work := filepath.Join(tmp, "work")
	gitCLI(t, tmp, "clone", "-q", reg.opts.TemplateRepo, work)
	os.WriteFile(filepath.Join(work, "templates", DefaultTemplate, "released.txt"), []byte("v9.9.9\n"), 0o644)
	gitCLI(t, work, "add", "-A")
	gitCLI(t, work, "-c", "user.name=orso", "-c", "user.email=orso@localhost", "commit", "-q", "-m", "release")
	gitCLI(t, work, "push", "-q", "origin", "HEAD:refs/tags/v9.9.9")
	info, err := reg.Create("site")
	if err != nil {
		t.Fatal(err)
	}
	if !isFile(filepath.Join(tmp, "projects", info.ID, "released.txt")) {
		t.Fatal("the project was not made from tag v9.9.9")
	}
}

// F2.1, F2.8: the project holds the template folder's files and nothing else from the repo,
// whether the template is named or left to the default.
func TestCreateCopiesOnlyTheTemplateFolder(t *testing.T) {
	// The template is what git has (tracked and new files), not a local node_modules or dist.
	listed := gitCLI(t, filepath.Join(repoRoot, "templates", DefaultTemplate), "ls-files", "-co", "--exclude-standard")
	var want []string
	for _, f := range strings.Split(listed, "\n") {
		if !slices.ContainsFunc(BundledSkillNames, func(n string) bool {
			return strings.HasPrefix(f, ".agents/skills/"+n+"/") || strings.HasPrefix(f, ".claude/skills/"+n+"/")
		}) {
			want = append(want, f)
		}
	}
	slices.Sort(want)
	for _, id := range []string{"", DefaultTemplate} {
		tmp := t.TempDir()
		reg := openReg(t, tmp, false)
		info, err := reg.CreateFrom("site", Source{Template: id}, OrsoIdentity())
		if err != nil {
			t.Fatalf("template %q: %v", id, err)
		}
		dir := filepath.Join(tmp, info.ID)
		if got := files(t, dir); !slices.Equal(got, want) {
			t.Fatalf("template %q: project files differ from templates/%s\n got %v\nwant %v", id, DefaultTemplate, got, want)
		}
		if exists(filepath.Join(dir, "templates")) || exists(filepath.Join(dir, "README.md")) &&
			string(must(os.ReadFile(filepath.Join(dir, "README.md")))) == "outside templates/\n" {
			t.Fatal("files from outside the template folder came along")
		}
		// The template's CLAUDE.md -> AGENTS.md link stays inside the template: it's copied as the file.
		claude, _ := os.ReadFile(filepath.Join(dir, "CLAUDE.md"))
		if agents := must(os.ReadFile(filepath.Join(dir, "AGENTS.md"))); len(agents) == 0 || string(claude) != string(agents) {
			t.Fatalf("template %q: CLAUDE.md is not a copy of AGENTS.md", id)
		}
	}
}

// F2.2, F2.8: POST /api/projects with no template makes a fresh repo on main, one commit
// naming astro-starter, authored as the signed-in user (or orso), and no remote.
func TestCreateCommitsOnceAsTheUserWithNoRemote(t *testing.T) {
	for _, who := range []Identity{{Name: "Ada", Email: "ada@example.com"}, OrsoIdentity()} {
		tmp := t.TempDir()
		reg := openReg(t, tmp, false)
		mux := http.NewServeMux()
		Register(mux, reg, &fakeGitHub{identity: who}, fakeRuntime{reg})
		status, body := testApp{reg, mux}.call("POST", "/api/projects", map[string]any{"name": "Site"})
		if status != http.StatusCreated {
			t.Fatalf("create: %d %v", status, body)
		}
		dir := filepath.Join(tmp, body["id"].(string))
		want := who.Name + " <" + who.Email + ">|" + who.Name + " <" + who.Email + ">|Initial commit from astro-starter template"
		if got := gitCLI(t, dir, "log", "--format=%an <%ae>|%cn <%ce>|%s"); got != want {
			t.Fatalf("log = %q, want %q", got, want)
		}
		if got := gitCLI(t, dir, "rev-parse", "--abbrev-ref", "HEAD"); got != "main" {
			t.Fatal(got)
		}
		if got := gitCLI(t, dir, "remote"); got != "" {
			t.Fatalf("remotes = %q", got)
		}
		if got := gitCLI(t, dir, "status", "--porcelain"); got != "" {
			t.Fatalf("uncommitted: %q", got)
		}
	}
}

// F2.3
func TestCreateAddsTheBundledSkillsToBothTrees(t *testing.T) {
	tmp := t.TempDir()
	reg := openReg(t, tmp, false)
	info, err := reg.Create("site")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(tmp, info.ID)
	for _, tree := range siteSkillTrees {
		for _, name := range BundledSkillNames {
			if !isFile(filepath.Join(dir, tree, name, "SKILL.md")) {
				t.Errorf("missing %s/%s/SKILL.md", tree, name)
			}
		}
	}
}

// F4.1, F4.2: a failed download is a 502 GITHUB_ERR naming the template, and leaves no project.
func TestAFailedDownloadIs502AndLeavesNothing(t *testing.T) {
	tmp := t.TempDir()
	projectsDir := filepath.Join(tmp, "projects")
	reg := Open(projectsDir, Options{Assets: testAssets(t), Settings: fakeSettings{},
		TemplateRepo: "file://" + filepath.Join(tmp, "nowhere", "orso.git")})
	a := appFor(reg)
	status, body := a.call("POST", "/api/projects", map[string]any{"name": "Site"})
	e, _ := body["error"].(map[string]any)
	msg, _ := e["message"].(string)
	if status != http.StatusBadGateway || errCode(body) != "GITHUB_ERR" ||
		!strings.Contains(msg, "astro-starter") || !strings.Contains(msg, "connection") ||
		strings.Contains(msg, "fatal") || strings.Contains(msg, "orso.git") {
		t.Fatalf("create: %d %v", status, body)
	}
	if list := a.list(t); len(list) != 0 {
		t.Fatalf("registered %v", list)
	}
	entries, _ := os.ReadDir(projectsDir)
	for _, e := range entries {
		if e.Name() != StateDir {
			t.Errorf("left %s in the projects dir", e.Name())
		}
	}
}

type contentSection struct{}

func (contentSection) ParseSection(raw json.RawMessage, errs settings.FieldErrors) settings.ContentSection {
	s := content.ParseSection(raw, errs)
	return settings.ContentSection{Content: s.Content}
}

// F5.1–F5.3, for every template: no orso dependency, a valid orso.yml that sets install and
// dev and has a posts collection, and the agent and design docs.
func TestEveryTemplateIsReadyForOrso(t *testing.T) {
	for _, tpl := range Templates {
		dir := filepath.Join(repoRoot, "templates", tpl.ID)
		var pkg struct{ Dependencies, DevDependencies map[string]any }
		if err := json.Unmarshal(must(os.ReadFile(filepath.Join(dir, "package.json"))), &pkg); err != nil {
			t.Fatal(tpl.ID, err)
		}
		for _, deps := range []map[string]any{pkg.Dependencies, pkg.DevDependencies} {
			for name := range deps {
				if strings.Contains(name, "orso") {
					t.Errorf("%s depends on %s", tpl.ID, name)
				}
			}
		}
		var raw map[string]any
		if err := yaml.Unmarshal(must(os.ReadFile(filepath.Join(dir, "orso.yml"))), &raw); err != nil {
			t.Fatal(tpl.ID, err)
		}
		for _, key := range []string{"install", "dev"} {
			if v, _ := raw[key].(string); v == "" {
				t.Errorf("%s: orso.yml does not set %s", tpl.ID, key)
			}
		}
		s, errs := settings.Load(dir, contentSection{})
		if len(errs) != 0 {
			t.Errorf("%s: orso.yml is invalid: %v", tpl.ID, errs)
			continue
		}
		var collections []struct{ Name, Type string }
		_ = json.Unmarshal(s.Content, &collections)
		if !slices.ContainsFunc(collections, func(c struct{ Name, Type string }) bool { return c.Name == "posts" && c.Type == "collection" }) {
			t.Errorf("%s: no posts collection in %s", tpl.ID, s.Content)
		}
		for _, f := range []string{"DESIGN.md", "AGENTS.md", "README.md"} {
			if !isFile(filepath.Join(dir, f)) {
				t.Errorf("%s: missing %s", tpl.ID, f)
			}
		}
	}
}

// minimalTemplates are the new templates (F5.7, F5.8): the dependencies each may have (the
// framework, its official adapter or content module, at most one Markdown/front-matter parser)
// and the files its README names first: home page, layout, the one CSS file (readme[2]), posts folder.
// astro-starter predates the rule.
var minimalTemplates = map[string]struct{ deps, readme []string }{
	"nextjs-starter": {
		deps:   []string{"next", "react", "react-dom", "marked"},
		readme: []string{"src/app/page.js", "src/app/layout.js", "src/app/globals.css", "src/content/posts/"},
	},
	"nuxt-starter": {
		deps:   []string{"nuxt", "@nuxt/content"},
		readme: []string{"src/pages/index.vue", "src/app.vue", "src/assets/main.css", "src/content/posts/"},
	},
	"eleventy-starter": {
		deps:   []string{"@11ty/eleventy"},
		readme: []string{"src/index.njk", "src/_includes/layout.njk", "src/style.css", "src/content/posts/"},
	},
	"sveltekit-starter": {
		deps:   []string{"@sveltejs/kit", "@sveltejs/adapter-static", "@sveltejs/vite-plugin-svelte", "svelte", "vite", "marked"},
		readme: []string{"src/routes/+page.svelte", "src/routes/+layout.svelte", "src/app.css", "src/content/posts/"},
	},
	"react-router-starter": {
		deps:   []string{"react-router", "@react-router/dev", "react", "react-dom", "vite", "marked"},
		readme: []string{"app/routes/home.jsx", "app/root.jsx", "app/app.css", "src/content/posts/"},
	},
	// TanStack Start is a Vite plugin: vite and @vitejs/plugin-react are part of the framework here.
	"tanstack-start-starter": {
		deps:   []string{"@tanstack/react-start", "@tanstack/react-router", "react", "react-dom", "vite", "@vitejs/plugin-react", "marked"},
		readme: []string{"src/routes/index.jsx", "src/routes/__root.jsx", "src/styles.css", "src/content/posts/"},
	},
}

// F5.7, F5.8, for every new template: only allowed dependencies, and a README that gets a reader
// running with `npm install` and `npm run dev` and names the files to edit first.
func TestEveryNewTemplateIsMinimalAndEasyToStart(t *testing.T) {
	for id := range minimalTemplates {
		if !slices.ContainsFunc(Templates, func(tpl Template) bool { return tpl.ID == id }) {
			t.Errorf("%s is in minimalTemplates but not in Templates", id)
		}
	}
	for _, tpl := range Templates {
		if tpl.ID == "astro-starter" {
			continue
		}
		rule, ok := minimalTemplates[tpl.ID]
		if !ok {
			t.Errorf("%s: add its allowed dependencies and README paths to minimalTemplates", tpl.ID)
			continue
		}
		dir := filepath.Join(repoRoot, "templates", tpl.ID)
		var pkg struct{ Dependencies, DevDependencies map[string]any }
		if err := json.Unmarshal(must(os.ReadFile(filepath.Join(dir, "package.json"))), &pkg); err != nil {
			t.Fatal(tpl.ID, err)
		}
		for _, deps := range []map[string]any{pkg.Dependencies, pkg.DevDependencies} {
			for name := range deps {
				if !slices.Contains(rule.deps, name) {
					t.Errorf("%s: %s is not an allowed dependency %v", tpl.ID, name, rule.deps)
				}
			}
		}
		readme := string(must(os.ReadFile(filepath.Join(dir, "README.md"))))
		// The first code block is the way from clone to a running site: at most three commands.
		if parts := strings.SplitN(readme, "```", 3); len(parts) < 3 {
			t.Errorf("%s: README.md has no code block with the commands to run it", tpl.ID)
		} else if _, block, _ := strings.Cut(parts[1], "\n"); len(strings.Split(strings.TrimSpace(block), "\n")) > 3 ||
			!strings.Contains(block, "npm install") || !strings.Contains(block, "npm run dev") {
			t.Errorf("%s: README.md's first code block is %q, want at most three commands with npm install and npm run dev", tpl.ID, block)
		}
		for _, want := range rule.readme {
			if !strings.Contains(readme, want) {
				t.Errorf("%s: README.md does not mention %s", tpl.ID, want)
			}
		}
		// The first code block is the clone-to-running steps: at most three commands.
		if _, steps, ok := strings.Cut(readme, "```bash\n"); !ok {
			t.Errorf("%s: README.md has no bash block of steps to run it", tpl.ID)
		} else if steps, _, _ = strings.Cut(steps, "```"); strings.Count(steps, "\n") > 3 {
			t.Errorf("%s: README.md takes more than three commands to run it:\n%s", tpl.ID, steps)
		}
		for _, f := range rule.readme {
			if !exists(filepath.Join(dir, f)) {
				t.Errorf("%s: README.md names %s, which the template does not have", tpl.ID, f)
			}
		}
		var styles []string
		for _, f := range files(t, dir) {
			if strings.HasPrefix(f, "node_modules/") || strings.HasPrefix(f, ".next/") ||
				strings.HasPrefix(f, "out/") || strings.HasPrefix(f, ".nuxt/") ||
				strings.HasPrefix(f, ".output/") || strings.HasPrefix(f, ".data/") ||
				strings.HasPrefix(f, "_site/") || strings.HasPrefix(f, "dist/") ||
				strings.HasPrefix(f, ".tanstack/") {
				continue
			}
			ext := filepath.Ext(f)
			// A <style> block in a component is a stylesheet too.
			inline := (ext == ".svelte" || ext == ".vue" || ext == ".jsx") && strings.Contains(string(must(os.ReadFile(filepath.Join(dir, f)))), "<style")
			if inline || ext == ".css" || ext == ".scss" || ext == ".sass" || ext == ".less" {
				styles = append(styles, f)
			}
		}
		if len(styles) != 1 || styles[0] != rule.readme[2] {
			t.Errorf("%s: styles are %v, want only %s", tpl.ID, styles, rule.readme[2])
		}
	}
}

// Only a listed template id is downloaded: an id is a folder name, never a path.
func TestAnUnknownTemplateIsRefusedAndLeavesNothing(t *testing.T) {
	tmp := t.TempDir()
	reg := openReg(t, tmp, false)
	for _, id := range []string{"../..", "nope"} {
		_, err := reg.CreateFrom("site", Source{Template: id}, OrsoIdentity())
		var e *platform.Error
		if !errors.As(err, &e) || e.Code != "BADREQ" || !strings.Contains(e.Message, id) {
			t.Fatalf("template %q: %v", id, err)
		}
	}
	if exists(filepath.Join(tmp, "site")) || len(reg.List()) != 0 {
		t.Fatal("an unknown template left a project")
	}
}

// F4.1: a release whose tree lacks the template folder is a failed download too.
func TestAReleaseWithoutTheTemplateFolderIs502(t *testing.T) {
	tmp := t.TempDir()
	reg := openReg(t, filepath.Join(tmp, "projects"), false)
	work := filepath.Join(tmp, "work")
	gitCLI(t, tmp, "clone", "-q", reg.opts.TemplateRepo, work)
	gitCLI(t, work, "rm", "-rq", "templates/"+DefaultTemplate)
	gitCLI(t, work, "-c", "user.name=orso", "-c", "user.email=orso@localhost", "commit", "-q", "-m", "drop")
	gitCLI(t, work, "push", "-q", "origin", "HEAD:main")
	_, err := reg.Create("site")
	var e *platform.Error
	if !errors.As(err, &e) || e.Code != "GITHUB_ERR" || !strings.Contains(e.Message, DefaultTemplate) {
		t.Fatal(err)
	}
	if exists(filepath.Join(tmp, "projects", "site")) || len(reg.List()) != 0 {
		t.Fatal("left a project")
	}
}

// #511: a symlink that leads out of the template folder (to a user's SSH key, say, or a file
// elsewhere in the repo) is refused, so the file it points at never lands in a project.
func TestATemplateSymlinkOutOfTheTemplateIsRefused(t *testing.T) {
	tmp := t.TempDir()
	secret := filepath.Join(tmp, "id_ed25519")
	outside := filepath.Join(tmp, "outside")
	if err := os.WriteFile(secret, []byte("PRIVATE KEY\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A folder outside the repo shaped like templates/, for a repo whose templates/ links to it.
	if err := os.MkdirAll(filepath.Join(outside, DefaultTemplate), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, DefaultTemplate, "notes.txt"), []byte("PRIVATE KEY\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := func(target, name string) func(t *testing.T, work string) {
		return func(t *testing.T, work string) {
			if err := os.Symlink(target, filepath.Join(work, filepath.FromSlash(name))); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, c := range []struct {
		name, leak, code, msg string
		setup                 func(t *testing.T, work string)
	}{
		{"absolute link out", "PRIVATE KEY", "IO", "notes.txt", link(secret, "templates/"+DefaultTemplate+"/notes.txt")},
		// The relative link reaches the repo's root README.md, which the sparse clone checks out.
		{"relative link out", "outside templates/", "IO", "notes.txt", link("../../README.md", "templates/"+DefaultTemplate+"/notes.txt")},
		{"templates/ is a link", "PRIVATE KEY", "GITHUB_ERR", DefaultTemplate, func(t *testing.T, work string) {
			gitCLI(t, work, "rm", "-rq", "templates")
			link(outside, "templates")(t, work)
		}},
	} {
		projects := filepath.Join(t.TempDir(), "projects")
		reg := openReg(t, projects, false)
		work := filepath.Join(t.TempDir(), "work")
		gitCLI(t, tmp, "clone", "-q", reg.opts.TemplateRepo, work)
		c.setup(t, work)
		gitCLI(t, work, "add", "-A")
		gitCLI(t, work, "-c", "user.name=orso", "-c", "user.email=orso@localhost", "commit", "-q", "-m", "link")
		gitCLI(t, work, "push", "-q", "origin", "HEAD:main")
		_, err := reg.Create("site")
		filepath.WalkDir(projects, func(p string, d fs.DirEntry, _ error) error {
			if b, _ := os.ReadFile(p); d != nil && !d.IsDir() && strings.Contains(string(b), c.leak) {
				t.Errorf("%s: %s holds the linked file", c.name, p)
			}
			return nil
		})
		var e *platform.Error
		if !errors.As(err, &e) || e.Code != c.code || !strings.Contains(e.Message, c.msg) {
			t.Fatalf("%s: want a %s error naming %s, got %v", c.name, c.code, c.msg, err)
		}
		if exists(filepath.Join(projects, "site")) || len(reg.List()) != 0 {
			t.Fatalf("%s: left a project", c.name)
		}
	}
}

// F5.4: CI's Template job builds every template: its matrix lists exactly the Templates ids.
func TestCIBuildsEveryTemplate(t *testing.T) {
	var ci struct {
		Jobs struct {
			Template struct {
				Strategy struct{ Matrix struct{ Template []string } }
			}
		}
	}
	if err := yaml.Unmarshal(must(os.ReadFile(filepath.Join(repoRoot, ".github/workflows/ci.yml"))), &ci); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, tpl := range Templates {
		ids = append(ids, tpl.ID)
	}
	if got := ci.Jobs.Template.Strategy.Matrix.Template; !slices.Equal(got, ids) {
		t.Fatalf("ci.yml Template matrix = %v, want %v", got, ids)
	}
}
