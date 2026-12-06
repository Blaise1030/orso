//! Render content create/update/rename/delete commit subjects from `settings.commit`
//! templates (Pages CMS tokens) and optional per-node `commit` overrides.
//!
//! `identity` on those settings is accepted for compatibility and ignored: orso always
//! commits as the signed-in user (see the help docs).

use crate::error::ApiError;
use crate::git::{self, Checkpoint};
use crate::settings::{self, CommitSettings, CommitTemplates, ContentNode};
use crate::state::AppState;
use std::path::{Path, PathBuf};

/// Tokens available while rendering a content commit template.
#[derive(Debug, Clone, Default)]
pub struct CommitTokens {
    pub action: String,
    pub path: String,
    pub filename: String,
    pub old_path: Option<String>,
    pub new_path: Option<String>,
    pub old_filename: Option<String>,
    pub new_filename: Option<String>,
    pub name: String,
    pub owner: String,
    pub repo: String,
    pub branch: String,
    pub user_name: String,
    pub user_email: String,
}

impl CommitTokens {
    pub fn for_path(action: &str, name: &str, rel: &str) -> Self {
        Self {
            action: action.into(),
            path: rel.into(),
            filename: Path::new(rel)
                .file_name()
                .and_then(|s| s.to_str())
                .unwrap_or(rel)
                .into(),
            name: name.into(),
            ..Self::default()
        }
    }

    pub fn for_rename(name: &str, old_rel: &str, new_rel: &str) -> Self {
        let file = |p: &str| {
            Path::new(p)
                .file_name()
                .and_then(|s| s.to_str())
                .unwrap_or(p)
                .to_string()
        };
        Self {
            action: "rename".into(),
            path: new_rel.into(),
            filename: file(new_rel),
            old_path: Some(old_rel.into()),
            new_path: Some(new_rel.into()),
            old_filename: Some(file(old_rel)),
            new_filename: Some(file(new_rel)),
            name: name.into(),
            ..Self::default()
        }
    }

    fn lookup(&self, key: &str) -> String {
        match key {
            "action" => self.action.clone(),
            "path" => self.path.clone(),
            "filename" => self.filename.clone(),
            "oldPath" => self.old_path.clone().unwrap_or_default(),
            "newPath" => self.new_path.clone().unwrap_or_default(),
            "oldFilename" => self.old_filename.clone().unwrap_or_default(),
            "newFilename" => self.new_filename.clone().unwrap_or_default(),
            "name" => self.name.clone(),
            "owner" => self.owner.clone(),
            "repo" => self.repo.clone(),
            "branch" => self.branch.clone(),
            "userName" => self.user_name.clone(),
            "userEmail" => self.user_email.clone(),
            _ => String::new(),
        }
    }
}

/// Replace `{token}` placeholders; unknown tokens become empty.
pub fn render_template(template: &str, tokens: &CommitTokens) -> String {
    let mut out = String::with_capacity(template.len());
    let mut rest = template;
    while let Some(start) = rest.find('{') {
        out.push_str(&rest[..start]);
        let after = &rest[start + 1..];
        match after.find('}') {
            Some(end) => {
                let key = &after[..end];
                out.push_str(&tokens.lookup(key));
                rest = &after[end + 1..];
            }
            None => {
                out.push('{');
                rest = after;
            }
        }
    }
    out.push_str(rest);
    out
}

/// Node `commit` overrides the matching fields of the project `settings.commit`.
pub fn resolve_commit(global: &CommitSettings, node: Option<&CommitSettings>) -> CommitSettings {
    let Some(node) = node else {
        return global.clone();
    };
    CommitSettings {
        // Identity is accepted for Pages CMS compatibility and ignored at commit time.
        identity: node.identity.clone().or_else(|| global.identity.clone()),
        allow_custom_message: node.allow_custom_message.or(global.allow_custom_message),
        templates: Some(merge_templates(
            global.templates.as_ref(),
            node.templates.as_ref(),
        )),
    }
}

fn merge_templates(
    global: Option<&CommitTemplates>,
    node: Option<&CommitTemplates>,
) -> CommitTemplates {
    let empty = CommitTemplates::default();
    let g = global.unwrap_or(&empty);
    let n = node.unwrap_or(&empty);
    CommitTemplates {
        create: n.create.clone().or_else(|| g.create.clone()),
        update: n.update.clone().or_else(|| g.update.clone()),
        delete: n.delete.clone().or_else(|| g.delete.clone()),
        rename: n.rename.clone().or_else(|| g.rename.clone()),
    }
}

fn template_for<'a>(settings: &'a CommitSettings, action: &str) -> Option<&'a str> {
    let templates = settings.templates.as_ref()?;
    match action {
        "create" => templates.create.as_deref(),
        "update" => templates.update.as_deref(),
        "delete" => templates.delete.as_deref(),
        "rename" => templates.rename.as_deref(),
        _ => None,
    }
}

/// Subject for a content commit: custom message (only when `allowCustomMessage` is on),
/// else rendered template, else `None` so the caller keeps its built-in summary
/// (and `checkpoint:` prefix). Empty template renders fall through to that builtin.
pub fn content_commit_message(
    settings: &CommitSettings,
    tokens: &CommitTokens,
    custom: Option<&str>,
) -> Option<String> {
    if settings.allows_custom_message() {
        if let Some(custom) = custom.map(str::trim).filter(|s| !s.is_empty()) {
            return Some(custom.to_string());
        }
    }
    template_for(settings, &tokens.action)
        .map(|t| render_template(t, tokens))
        .map(|s| s.trim().to_string())
        .filter(|s| !s.is_empty())
}

/// Resolve project + node commit settings for a content collection name.
pub fn commit_settings_for(root: &Path, collection: &str) -> CommitSettings {
    let Ok(project) = settings::load(root) else {
        return CommitSettings::default();
    };
    let node = find_node(&project.content, collection).and_then(|n| n.commit.as_ref());
    resolve_commit(&project.commit, node)
}

fn find_node<'a>(nodes: &'a [ContentNode], name: &str) -> Option<&'a ContentNode> {
    for node in nodes {
        if node.name == name {
            return Some(node);
        }
        if let Some(found) = find_node(node.children(), name) {
            return Some(found);
        }
    }
    None
}

/// Fill repository and author tokens from the open project and signed-in user.
pub async fn with_identity(
    state: &AppState,
    project: &str,
    branch: &str,
    mut tokens: CommitTokens,
) -> CommitTokens {
    tokens.branch = branch.into();
    if let Some(p) = state.projects.get(project).await {
        if let Some((owner, repo)) = p.repo.as_deref().and_then(|r| r.split_once('/')) {
            tokens.owner = owner.into();
            tokens.repo = repo.into();
        }
    }
    let identity = state.github.identity().await;
    tokens.user_name = identity.name;
    tokens.user_email = identity.email;
    tokens
}

/// Inputs for a content create/update/rename/delete commit.
pub struct ContentCommit<'a> {
    pub project: &'a str,
    pub collection: &'a str,
    pub branch: &'a str,
    pub fallback: &'a str,
    pub tokens: CommitTokens,
    pub custom: Option<&'a str>,
    pub paths: &'a [PathBuf],
}

/// Commit selected paths with a template/custom message when configured; otherwise the
/// built-in `checkpoint: <fallback>` summary.
pub async fn commit_content(
    state: &AppState,
    root: &Path,
    req: ContentCommit<'_>,
) -> Result<Option<Checkpoint>, ApiError> {
    let settings = commit_settings_for(root, req.collection);
    let tokens = with_identity(state, req.project, req.branch, req.tokens).await;
    match content_commit_message(&settings, &tokens, req.custom) {
        Some(message) => git::commit_paths(root, &message, req.paths).await,
        None => git::checkpoint_paths(root, req.fallback, req.paths).await,
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::settings::{CommitSettings, CommitTemplates};

    #[test]
    fn renders_pages_cms_tokens() {
        let tokens = CommitTokens {
            action: "create".into(),
            path: "content/notes/hello.md".into(),
            filename: "hello.md".into(),
            name: "notes".into(),
            owner: "acme".into(),
            repo: "site".into(),
            branch: "content/edit".into(),
            user_name: "Ada".into(),
            user_email: "ada@example.com".into(),
            ..Default::default()
        };
        assert_eq!(
            render_template("content: {action} {filename}", &tokens),
            "content: create hello.md"
        );
        assert_eq!(
            render_template(
                "{owner}/{repo}@{branch} by {userName} <{userEmail}>: {path} ({name})",
                &tokens
            ),
            "acme/site@content/edit by Ada <ada@example.com>: content/notes/hello.md (notes)"
        );
        let rename = CommitTokens::for_rename("notes", "content/notes/a.md", "content/notes/b.md");
        assert_eq!(
            render_template(
                "rename {oldPath} to {newPath} ({oldFilename}->{newFilename})",
                &rename
            ),
            "rename content/notes/a.md to content/notes/b.md (a.md->b.md)"
        );
        assert_eq!(render_template("x{unknown}y", &tokens), "xy");
    }

    #[test]
    fn node_commit_templates_override_settings() {
        let global = CommitSettings {
            templates: Some(CommitTemplates {
                create: Some("global: {filename}".into()),
                update: Some("global-update: {filename}".into()),
                ..Default::default()
            }),
            allow_custom_message: Some(false),
            identity: Some("app".into()),
        };
        let node = CommitSettings {
            templates: Some(CommitTemplates {
                create: Some("node: {filename}".into()),
                ..Default::default()
            }),
            allow_custom_message: Some(true),
            identity: Some("user".into()),
        };
        let resolved = resolve_commit(&global, Some(&node));
        let tokens = CommitTokens::for_path("create", "notes", "content/notes/hello.md");
        assert_eq!(
            content_commit_message(&resolved, &tokens, None).as_deref(),
            Some("node: hello.md")
        );
        let update = CommitTokens::for_path("update", "notes", "content/notes/hello.md");
        assert_eq!(
            content_commit_message(&resolved, &update, None).as_deref(),
            Some("global-update: hello.md")
        );
        assert_eq!(resolved.allow_custom_message, Some(true));
        // Identity is kept on the settings value for compatibility; commits ignore it.
        assert_eq!(resolved.identity.as_deref(), Some("user"));
    }

    #[test]
    fn custom_message_beats_template_when_allowed() {
        let settings = CommitSettings {
            allow_custom_message: Some(true),
            templates: Some(CommitTemplates {
                update: Some("content: {action} {filename}".into()),
                ..Default::default()
            }),
            ..Default::default()
        };
        let tokens = CommitTokens::for_path("update", "notes", "a.md");
        assert_eq!(
            content_commit_message(&settings, &tokens, Some("  custom note  ")).as_deref(),
            Some("custom note")
        );
        assert_eq!(
            content_commit_message(&settings, &tokens, Some("   ")).as_deref(),
            Some("content: update a.md")
        );
    }

    #[test]
    fn custom_message_ignored_when_disallowed() {
        let settings = CommitSettings {
            allow_custom_message: Some(false),
            templates: Some(CommitTemplates {
                update: Some("content: {action} {filename}".into()),
                ..Default::default()
            }),
            ..Default::default()
        };
        let tokens = CommitTokens::for_path("update", "notes", "a.md");
        assert_eq!(
            content_commit_message(&settings, &tokens, Some("custom note")).as_deref(),
            Some("content: update a.md")
        );
    }

    #[test]
    fn empty_template_render_falls_through_to_builtin() {
        let settings = CommitSettings {
            templates: Some(CommitTemplates {
                create: Some("   {unknown}  ".into()),
                ..Default::default()
            }),
            ..Default::default()
        };
        let tokens = CommitTokens::for_path("create", "notes", "a.md");
        assert_eq!(content_commit_message(&settings, &tokens, None), None);
    }

    #[test]
    fn missing_template_keeps_builtin_summary() {
        let settings = CommitSettings::default();
        let tokens = CommitTokens::for_path("create", "notes", "a.md");
        assert_eq!(content_commit_message(&settings, &tokens, None), None);
    }

    #[test]
    fn delete_and_rename_templates_render_and_node_overrides_them() {
        let global = CommitSettings {
            templates: Some(CommitTemplates {
                delete: Some("global-del: {filename}".into()),
                rename: Some("global-ren: {oldFilename}->{newFilename}".into()),
                ..Default::default()
            }),
            ..Default::default()
        };
        let node = CommitSettings {
            templates: Some(CommitTemplates {
                delete: Some("node-del: {path}".into()),
                rename: Some("node-ren: {action} {filename}".into()),
                ..Default::default()
            }),
            ..Default::default()
        };
        let resolved = resolve_commit(&global, Some(&node));
        let delete = CommitTokens::for_path("delete", "notes", "content/notes/gone.md");
        assert_eq!(
            content_commit_message(&resolved, &delete, None).as_deref(),
            Some("node-del: content/notes/gone.md")
        );
        let rename = CommitTokens::for_rename("notes", "content/notes/a.md", "content/notes/b.md");
        assert_eq!(
            content_commit_message(&resolved, &rename, None).as_deref(),
            Some("node-ren: rename b.md")
        );
    }

    #[test]
    fn identity_does_not_change_rendered_commit_message() {
        // identity is stored for Pages CMS compatibility and never used when rendering.
        let templates = CommitTemplates {
            update: Some("content: {action} {filename}".into()),
            ..Default::default()
        };
        let as_app = CommitSettings {
            identity: Some("app".into()),
            templates: Some(templates.clone()),
            ..Default::default()
        };
        let as_user = CommitSettings {
            identity: Some("user".into()),
            templates: Some(templates),
            ..Default::default()
        };
        let tokens = CommitTokens::for_path("update", "notes", "a.md");
        assert_eq!(
            content_commit_message(&as_app, &tokens, None),
            content_commit_message(&as_user, &tokens, None)
        );
        assert_eq!(
            content_commit_message(&as_app, &tokens, None).as_deref(),
            Some("content: update a.md")
        );
    }
}
