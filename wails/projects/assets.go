package projects

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Assets are the files the Rust daemon embeds (src/static.rs). go:embed cannot reach outside
// wails/, so the daemon passes them in, e.g. os.DirFS of the repo dirs or an embed.FS.
type Assets struct {
	Template    fs.FS  // templates/astro-starter
	Integration fs.FS  // packages/astro/src
	Skills      fs.FS  // skills/vendor/vibesdk
	Schema      []byte // schemas/orso.schema.json
}

// BundledSkillNames are the skill folders refreshed from Assets.Skills.
var BundledSkillNames = []string{"frontend-design", "frontend-design-landing-page", "frontend-design-saas"}

// siteSkillTrees are the agent skill trees under the site root.
var siteSkillTrees = []string{".agents/skills", ".claude/skills"}

// The RustEmbed excludes: build artifacts in a dev checkout never leak into scaffolds.
var (
	templateExcludes    = []string{"node_modules", "dist", ".astro", "integrations/orso"}
	integrationExcludes = []string{"node_modules", "test", "panel"}
)

// ExtractTemplate writes the template into dest, then the integration and bundled skills.
func ExtractTemplate(a Assets, dest string) error {
	if a.Template == nil {
		return fmt.Errorf("the starter template is not available")
	}
	if err := extract(a.Template, dest, templateExcludes); err != nil {
		return err
	}
	if err := ExtractIntegration(a, dest); err != nil {
		return err
	}
	return ExtractSkills(a, dest)
}

// ExtractIntegration replaces siteRoot/integrations/orso with the integration sources, so
// stale files do not linger.
func ExtractIntegration(a Assets, siteRoot string) error {
	if a.Integration == nil {
		return fmt.Errorf("the orso integration is not available")
	}
	dest := filepath.Join(siteRoot, "integrations", "orso")
	if err := os.RemoveAll(dest); err != nil {
		return err
	}
	return extract(a.Integration, dest, integrationExcludes)
}

// ExtractSkills refreshes only the BundledSkillNames folders in both skill trees; other
// project skills are left alone.
func ExtractSkills(a Assets, siteRoot string) error {
	if a.Skills == nil {
		return fmt.Errorf("the bundled skills are not available")
	}
	for _, tree := range siteSkillTrees {
		for _, name := range BundledSkillNames {
			dest := filepath.Join(siteRoot, filepath.FromSlash(tree), name)
			if err := os.RemoveAll(dest); err != nil {
				return err
			}
			if err := os.MkdirAll(dest, 0o755); err != nil {
				return err
			}
			sub, err := fs.Sub(a.Skills, name)
			if err != nil {
				return err
			}
			if err := extract(sub, dest, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

// extract copies every file of src into dest, skipping excluded top-level dirs and .DS_Store.
func extract(src fs.FS, dest string, excludes []string) error {
	return fs.WalkDir(src, ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		for _, ex := range excludes {
			if rel == ex {
				return fs.SkipDir
			}
		}
		if d.IsDir() || path.Base(rel) == ".DS_Store" {
			return nil
		}
		if !fs.ValidPath(rel) || strings.Contains(rel, "\\") {
			return fmt.Errorf("unsafe template path: %s", rel)
		}
		data, err := fs.ReadFile(src, rel)
		if err != nil {
			return err
		}
		target := filepath.Join(dest, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}
