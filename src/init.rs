//! `orso init` — vendor `integrations/orso`, bundled agent skills, and write a starter `orso.yml`.

use crate::settings::{
    self, ProjectSettings, DEFAULT_DEV, DEFAULT_INSTALL, SCHEMA_JSON, SCHEMA_PATH, SCHEMA_REF,
    YAML_SCHEMA_COMMENT,
};
use crate::static_files;
use serde_json::json;
use std::path::{Path, PathBuf};

/// Snippet printed after a successful init (site does not auto-edit `astro.config`).
pub fn orso_config_snippet() -> &'static str {
    r#"import { orso } from "./integrations/orso/index.js";

// in defineConfig({ … }):
integrations: [/* existing integrations */, orso()],"#
}

/// Starter settings for `file`: YAML led by the schema comment for `orso.yml`, or JSON with
/// `$schema` for a project that keeps `orso.json`. Ends in a newline.
pub fn starter_settings(file: &str) -> String {
    let mut value = starter_value();
    if file.ends_with(".json") {
        let mut with_schema = serde_json::Map::new();
        with_schema.insert("$schema".into(), json!(SCHEMA_REF));
        with_schema.extend(value.as_object_mut().expect("object").clone());
        value = serde_json::Value::Object(with_schema);
        return settings::render_source(file, &value).expect("starter settings");
    }
    format!(
        "{YAML_SCHEMA_COMMENT}\n{}",
        settings::render_source(file, &value).expect("starter settings")
    )
}

fn starter_value() -> serde_json::Value {
    json!({
        "install": DEFAULT_INSTALL,
        "dev": DEFAULT_DEV,
        "content": [{
            "name": "posts",
            "label": "Posts",
            "type": "collection",
            "path": "src/content/posts",
            "pattern": "*.md",
            "kind": "markdown",
            "preview": "/posts/{slug}/",
            "fields": [
                { "name": "title", "type": "string", "required": true },
                { "name": "date", "type": "date", "required": true },
                { "name": "body", "type": "rich-text" }
            ],
            "view": {
                "fields": ["title", "date"],
                "primary": "title",
                "sort": ["date", "title"],
                "default": { "sort": "date", "order": "desc" }
            }
        }]
    })
}

/// Copy the Orso Astro integration and bundled skills into the site root, and ensure a starter
/// `orso.json`.
///
/// - `dir` must exist and be a directory (default `.` from the CLI) — the project / repo root
///   that holds `orso.json`.
/// - Site files go under `orso.json`'s `root` (default `.`): `integrations/orso/` and the
///   VibeSDK frontend-design skills under `.agents/skills/` / `.claude/skills/`.
/// - `integrations/orso/` and the bundled skill folders are always refreshed from the embedded
///   sources.
/// - `orso.json` is written when missing, or when `force` is true.
pub fn run(dir: &Path, force: bool) -> Result<String, String> {
    let dir = resolve_dir(dir)?;

    // An existing `orso.json` keeps its format; a new project gets `orso.yml`.
    let settings_file = settings::settings_file(&dir);
    let settings_path = dir.join(settings_file);
    let wrote_settings = if force || !settings_path.exists() {
        std::fs::write(&settings_path, starter_settings(settings_file))
            .map_err(|e| format!("could not write {settings_file}: {e}"))?;
        true
    } else {
        false
    };

    // The schema sits next to `orso.json` (under `schemas/`), so the starter's relative
    // `$schema` resolves in the project. Always refreshed, like the integration below.
    let schema_path = dir.join(SCHEMA_PATH);
    if let Some(parent) = schema_path.parent() {
        std::fs::create_dir_all(parent)
            .map_err(|e| format!("could not write {SCHEMA_PATH}: {e}"))?;
    }
    std::fs::write(&schema_path, SCHEMA_JSON)
        .map_err(|e| format!("could not write {SCHEMA_PATH}: {e}"))?;

    let (site_root, root_label) = site_root_for_init(&dir)?;

    static_files::extract_orso_integration(&site_root)
        .map_err(|e| format!("could not write integrations/orso: {e}"))?;
    static_files::extract_bundled_skills(&site_root)
        .map_err(|e| format!("could not write agent skills: {e}"))?;

    let site_label = if root_label == "." {
        String::new()
    } else {
        format!("{root_label}/")
    };

    let mut msg = format!("Initialized Orso in {}\n", dir.display());
    msg.push_str(&format!("  {site_label}integrations/orso/  (refreshed)\n"));
    for name in static_files::BUNDLED_SKILL_NAMES {
        msg.push_str(&format!(
            "  {site_label}.agents/skills/{name}/  (refreshed)\n"
        ));
    }
    msg.push_str(&format!("  {SCHEMA_PATH}  (refreshed)\n"));
    if wrote_settings {
        msg.push_str(&format!("  {settings_file}            (written)\n"));
    } else {
        msg.push_str(&format!(
            "  {settings_file}            (kept existing; pass --force to replace)\n"
        ));
    }
    msg.push_str("\nAdd orso() to astro.config (last among integrations):\n\n");
    msg.push_str(orso_config_snippet());
    msg.push('\n');
    Ok(msg)
}

fn resolve_dir(dir: &Path) -> Result<PathBuf, String> {
    let dir = if dir.as_os_str().is_empty() {
        PathBuf::from(".")
    } else {
        dir.to_path_buf()
    };
    let meta = std::fs::metadata(&dir).map_err(|e| format!("{}: {e}", dir.display()))?;
    if !meta.is_dir() {
        return Err(format!("{}: not a directory", dir.display()));
    }
    std::fs::canonicalize(&dir).map_err(|e| format!("{}: {e}", dir.display()))
}

/// Site directory for vendored files: prefer a fully valid `orso.json`, otherwise honor a
/// relative `root` that already exists (init often runs before `astro.config.*` is in place).
fn site_root_for_init(project: &Path) -> Result<(PathBuf, String), String> {
    if let Ok(settings) = settings::load(project) {
        let site = settings.site_dir(project);
        if site.is_dir() {
            return Ok((site, settings.root));
        }
        return Err(format!(
            "{}: orso.json root {:?} is not a directory",
            project.display(),
            settings.root
        ));
    }
    let defaults = ProjectSettings::defaults();
    let file = settings::settings_file(project);
    let Ok(raw) = std::fs::read_to_string(project.join(file)) else {
        return Ok((project.to_path_buf(), defaults.root));
    };
    let Ok(value) = settings::parse_source(file, &raw) else {
        return Ok((project.to_path_buf(), defaults.root));
    };
    let Some(root) = value.get("root").and_then(|v| v.as_str()) else {
        return Ok((project.to_path_buf(), defaults.root));
    };
    if root == "." || root.is_empty() {
        return Ok((project.to_path_buf(), defaults.root));
    }
    if Path::new(root).is_absolute() || root.starts_with('/') || root.contains("..") {
        return Ok((project.to_path_buf(), defaults.root));
    }
    let site = project.join(root);
    if site.is_dir() {
        Ok((site, root.to_string()))
    } else {
        Err(format!(
            "{}: orso.json root {root:?} is not a directory",
            project.display()
        ))
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::fs;

    #[test]
    fn init_writes_integration_skills_and_orso_json() {
        let tmp = tempfile::tempdir().unwrap();
        let msg = run(tmp.path(), false).unwrap();
        assert!(tmp.path().join("integrations/orso/index.js").is_file());
        assert!(!tmp.path().join("integrations/orso/panel").exists());
        for name in static_files::BUNDLED_SKILL_NAMES {
            assert!(
                tmp.path()
                    .join(".agents/skills")
                    .join(name)
                    .join("SKILL.md")
                    .is_file(),
                "{name}"
            );
            assert!(
                tmp.path()
                    .join(".claude/skills")
                    .join(name)
                    .join("SKILL.md")
                    .is_file(),
                "{name}"
            );
        }
        let settings = fs::read_to_string(tmp.path().join("orso.yml")).unwrap();
        assert!(settings.starts_with(YAML_SCHEMA_COMMENT), "{settings}");
        assert!(!tmp.path().join("orso.json").exists());
        let shipped = fs::read_to_string(tmp.path().join(SCHEMA_PATH)).unwrap();
        assert_eq!(shipped, SCHEMA_JSON);
        assert!(msg.contains(SCHEMA_PATH), "{msg}");
        assert!(settings.contains(DEFAULT_INSTALL));
        assert!(settings.contains("{port}"));
        assert!(settings.contains("{host}"));
        assert!(msg.contains("orso()"));
        assert!(msg.contains(".agents/skills/frontend-design/"));
    }

    #[test]
    fn starter_settings_include_content_posts_in_both_formats() {
        let yaml =
            settings::parse_source("orso.yml", &starter_settings("orso.yml")).expect("valid yaml");
        assert!(
            yaml.get("$schema").is_none(),
            "YAML points at the schema with a comment"
        );
        let json = settings::parse_source("orso.json", &starter_settings("orso.json"))
            .expect("valid json");
        assert_eq!(json["$schema"], SCHEMA_REF);
        for value in [&yaml, &json] {
            let posts = &value["content"][0];
            assert_eq!(posts["name"], "posts");
            assert_eq!(posts["view"]["fields"], json!(["title", "date"]));
            assert_eq!(posts["preview"], "/posts/{slug}/");
        }
        assert_eq!(json.as_object().unwrap().keys().next().unwrap(), "$schema");
    }

    #[test]
    fn init_writes_skills_under_orso_json_root() {
        let tmp = tempfile::tempdir().unwrap();
        let site = tmp.path().join("site");
        fs::create_dir_all(&site).unwrap();
        // Valid settings path: root needs an Astro config for `settings::load`.
        fs::write(site.join("astro.config.mjs"), "export default {};\n").unwrap();
        fs::write(
            tmp.path().join("orso.json"),
            "{\n  \"root\": \"site\",\n  \"installDir\": \"site\"\n}\n",
        )
        .unwrap();
        // Leave a sibling skill that must not be deleted.
        let keep = site.join(".agents/skills/seo");
        fs::create_dir_all(&keep).unwrap();
        fs::write(keep.join("SKILL.md"), "# keep\n").unwrap();

        let msg = run(tmp.path(), false).unwrap();
        assert!(msg.contains("kept existing"));
        assert!(msg.contains("site/.agents/skills/frontend-design/"));
        assert!(site.join("integrations/orso/index.js").is_file());
        assert!(!tmp.path().join("integrations/orso").exists());
        for name in static_files::BUNDLED_SKILL_NAMES {
            assert!(
                site.join(".agents/skills")
                    .join(name)
                    .join("SKILL.md")
                    .is_file(),
                "{name}"
            );
        }
        assert_eq!(
            fs::read_to_string(site.join(".agents/skills/seo/SKILL.md")).unwrap(),
            "# keep\n"
        );
    }

    #[test]
    fn init_honors_root_before_astro_config_exists() {
        let tmp = tempfile::tempdir().unwrap();
        let site = tmp.path().join("web");
        fs::create_dir_all(&site).unwrap();
        fs::write(tmp.path().join("orso.json"), "{\"root\":\"web\"}\n").unwrap();
        run(tmp.path(), false).unwrap();
        assert!(site.join("integrations/orso/index.js").is_file());
        assert!(site
            .join(".agents/skills/frontend-design-saas/SKILL.md")
            .is_file());
    }

    #[test]
    fn init_preserves_orso_yml_without_force() {
        let tmp = tempfile::tempdir().unwrap();
        run(tmp.path(), false).unwrap();
        let custom = "# mine\ninstall: pnpm install\n";
        fs::write(tmp.path().join("orso.yml"), custom).unwrap();
        // Drop a stale file that refresh should remove.
        fs::write(
            tmp.path().join("integrations/orso/stale-marker.js"),
            "// stale",
        )
        .unwrap();
        let msg = run(tmp.path(), false).unwrap();
        assert_eq!(
            fs::read_to_string(tmp.path().join("orso.yml")).unwrap(),
            custom
        );
        assert!(msg.contains("kept existing"));
        assert!(!tmp
            .path()
            .join("integrations/orso/stale-marker.js")
            .exists());
        assert!(tmp.path().join("integrations/orso/index.js").is_file());
    }

    #[test]
    fn init_force_replaces_orso_json() {
        let tmp = tempfile::tempdir().unwrap();
        fs::write(tmp.path().join("orso.json"), "{\"install\":\"x\"}\n").unwrap();
        run(tmp.path(), true).unwrap();
        let settings = fs::read_to_string(tmp.path().join("orso.json")).unwrap();
        assert!(settings.contains(DEFAULT_INSTALL));
        assert!(!settings.contains("\"x\""));
        assert!(
            !tmp.path().join("orso.yml").exists(),
            "a project on orso.json keeps it"
        );
    }

    #[test]
    fn init_rejects_missing_dir() {
        let tmp = tempfile::tempdir().unwrap();
        let missing = tmp.path().join("nope");
        let err = run(&missing, false).unwrap_err();
        assert!(err.contains("nope"), "{err}");
    }
}
