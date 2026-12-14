package projects

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Port of src/projects/init.rs (`orso init`) and the src/settings constants it writes.
const (
	DefaultInstall    = "npm install --no-audit --no-fund --no-progress"
	DefaultDev        = "npm run dev -- --port {port} --host {host} --ignore-lock"
	SchemaPath        = "schemas/orso.schema.json"
	SchemaRef         = "./schemas/orso.schema.json"
	YAMLSchemaComment = "# yaml-language-server: $schema=./schemas/orso.schema.json"
)

// The starter body in the text serde_yaml / serde_json pretty would render.
// shortcut: hand-written rather than rendered from one value by the settings port; a test
// keeps the two formats equal. Render through settings once it is ported.
const starterYAML = `install: ` + DefaultInstall + `
dev: ` + DefaultDev + `
content:
- name: posts
  label: Posts
  type: collection
  path: src/content/posts
  pattern: '*.md'
  kind: markdown
  preview: /posts/{slug}/
  fields:
  - name: title
    type: string
    required: true
  - name: date
    type: date
    required: true
  - name: body
    type: rich-text
  view:
    fields:
    - title
    - date
    primary: title
    sort:
    - date
    - title
    default:
      sort: date
      order: desc
`

const starterJSON = `{
  "$schema": "` + SchemaRef + `",
  "install": "` + DefaultInstall + `",
  "dev": "` + DefaultDev + `",
  "content": [
    {
      "name": "posts",
      "label": "Posts",
      "type": "collection",
      "path": "src/content/posts",
      "pattern": "*.md",
      "kind": "markdown",
      "preview": "/posts/{slug}/",
      "fields": [
        {
          "name": "title",
          "type": "string",
          "required": true
        },
        {
          "name": "date",
          "type": "date",
          "required": true
        },
        {
          "name": "body",
          "type": "rich-text"
        }
      ],
      "view": {
        "fields": [
          "title",
          "date"
        ],
        "primary": "title",
        "sort": [
          "date",
          "title"
        ],
        "default": {
          "sort": "date",
          "order": "desc"
        }
      }
    }
  ]
}
`

// OrsoConfigSnippet is printed after a successful init (init does not edit astro.config).
const OrsoConfigSnippet = `import { orso } from "./integrations/orso/index.js";

// in defineConfig({ … }):
integrations: [/* existing integrations */, orso()],`

// StarterSettings is the starter for file: YAML led by the schema comment, or JSON with
// $schema first for a project that keeps orso.json.
func StarterSettings(file string) string {
	if strings.HasSuffix(file, ".json") {
		return starterJSON
	}
	return YAMLSchemaComment + "\n" + starterYAML
}

// settingsFile is src/settings settings_file: orso.yml, else orso.json, else orso.yml.
func settingsFile(dir string) string {
	for _, name := range []string{"orso.yml", "orso.json"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			return name
		}
	}
	return "orso.yml"
}

// Init vendors the integration and bundled skills into the site root and writes a starter
// settings file when missing (or when force). The error is a message for the user.
func Init(dir string, force bool, a Assets, settings Settings) (string, error) {
	dir, err := resolveDir(dir)
	if err != nil {
		return "", err
	}
	file := settingsFile(dir)
	wrote := false
	if _, statErr := os.Stat(filepath.Join(dir, file)); force || statErr != nil {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(StarterSettings(file)), 0o644); err != nil {
			return "", fmt.Errorf("could not write %s: %v", file, err)
		}
		wrote = true
	}

	// The schema sits next to the settings file, so the starter's relative $schema resolves.
	schema := filepath.Join(dir, filepath.FromSlash(SchemaPath))
	if err := os.MkdirAll(filepath.Dir(schema), 0o755); err != nil {
		return "", fmt.Errorf("could not write %s: %v", SchemaPath, err)
	}
	if err := os.WriteFile(schema, a.Schema, 0o644); err != nil {
		return "", fmt.Errorf("could not write %s: %v", SchemaPath, err)
	}

	site, label, err := siteRootForInit(dir, settings)
	if err != nil {
		return "", err
	}
	if err := ExtractIntegration(a, site); err != nil {
		return "", fmt.Errorf("could not write integrations/orso: %v", err)
	}
	if err := ExtractSkills(a, site); err != nil {
		return "", fmt.Errorf("could not write agent skills: %v", err)
	}

	prefix := ""
	if label != "." {
		prefix = label + "/"
	}
	var msg strings.Builder
	fmt.Fprintf(&msg, "Initialized Orso in %s\n", dir)
	fmt.Fprintf(&msg, "  %sintegrations/orso/  (refreshed)\n", prefix)
	for _, name := range BundledSkillNames {
		fmt.Fprintf(&msg, "  %s.agents/skills/%s/  (refreshed)\n", prefix, name)
	}
	fmt.Fprintf(&msg, "  %s  (refreshed)\n", SchemaPath)
	if wrote {
		fmt.Fprintf(&msg, "  %s            (written)\n", file)
	} else {
		fmt.Fprintf(&msg, "  %s            (kept existing; pass --force to replace)\n", file)
	}
	msg.WriteString("\nAdd orso() to astro.config (last among integrations):\n\n")
	msg.WriteString(OrsoConfigSnippet + "\n")
	return msg.String(), nil
}

func resolveDir(dir string) (string, error) {
	if dir == "" {
		dir = "."
	}
	meta, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("%s: %v", dir, err)
	}
	if !meta.IsDir() {
		return "", fmt.Errorf("%s: not a directory", dir)
	}
	abs, err := filepath.Abs(dir)
	if err == nil {
		abs, err = filepath.EvalSymlinks(abs)
	}
	if err != nil {
		return "", fmt.Errorf("%s: %v", dir, err)
	}
	return abs, nil
}

// siteRootForInit: a fully valid settings file's root, else a relative `root` that already
// exists (init often runs before astro.config is in place), else the project.
func siteRootForInit(project string, settings Settings) (string, string, error) {
	notDir := func(root string) error {
		return fmt.Errorf("%s: orso.json root %q is not a directory", project, root)
	}
	if settings != nil {
		if s, err := settings.Load(project); err == nil {
			site := joinRel(project, s.Root)
			if st, err := os.Stat(site); err == nil && st.IsDir() {
				return site, s.Root, nil
			}
			return "", "", notDir(s.Root)
		}
	}
	raw, err := os.ReadFile(filepath.Join(project, settingsFile(project)))
	if err != nil {
		return project, ".", nil
	}
	// YAML parses the JSON file too.
	var value map[string]any
	if yaml.Unmarshal(raw, &value) != nil {
		return project, ".", nil
	}
	root, _ := value["root"].(string)
	if root == "" || root == "." || filepath.IsAbs(root) || strings.HasPrefix(root, "/") || strings.Contains(root, "..") {
		return project, ".", nil
	}
	site := filepath.Join(project, root)
	if st, err := os.Stat(site); err != nil || !st.IsDir() {
		return "", "", notDir(root)
	}
	return site, root, nil
}
