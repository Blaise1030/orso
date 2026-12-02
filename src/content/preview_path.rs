//! Site-relative preview URLs from `orso.json` collection `preview` templates.

use serde_json::{Map, Value};
use std::time::SystemTime;

fn field_string(fields: &Map<String, Value>, key: &str) -> String {
    match fields.get(key) {
        Some(Value::String(s)) => s.clone(),
        Some(Value::Number(n)) => n.to_string(),
        Some(Value::Bool(b)) => b.to_string(),
        _ => String::new(),
    }
}

fn lookup_key(key: &str, fields: &Map<String, Value>) -> String {
    let name = key.strip_prefix("fields.").unwrap_or(key);
    field_string(fields, name)
}

fn render_tokens(template: &str, lookup: impl Fn(&str) -> String) -> String {
    let mut out = String::new();
    let mut rest = template;
    while let Some(start) = rest.find('{') {
        out.push_str(&rest[..start]);
        rest = &rest[start + 1..];
        let Some(end) = rest.find('}') else {
            out.push('{');
            out.push_str(rest);
            return out;
        };
        out.push_str(&lookup(&rest[..end]));
        rest = &rest[end + 1..];
    }
    out.push_str(rest);
    out
}

/// Site path for Open preview. Field tokens keep their stored text; `{slug}` and `{id}` are the entry id.
pub fn preview_link(
    template: &str,
    id: &str,
    primary_key: Option<&str>,
    fields: &Map<String, Value>,
    _now: SystemTime,
) -> Result<String, String> {
    let primary = primary_key
        .map(|key| field_string(fields, key))
        .filter(|s| !s.is_empty())
        .unwrap_or_else(|| id.to_string());
    let rendered = render_tokens(template, |key| match key {
        "slug" | "id" => id.to_string(),
        "primary" => primary.clone(),
        other => lookup_key(other, fields),
    });
    let rendered = rendered.trim();
    if rendered.is_empty() {
        return Err("preview template rendered an empty path".into());
    }
    if rendered.contains("..")
        || rendered.contains('\\')
        || rendered.contains('\n')
        || rendered.contains(' ')
    {
        return Err("preview path must be a site path".into());
    }
    let path = if rendered.starts_with('/') {
        rendered.to_string()
    } else {
        format!("/{rendered}")
    };
    if path.starts_with("//") {
        return Err("preview path must be a site path".into());
    }
    Ok(path)
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;
    use std::time::UNIX_EPOCH;

    #[test]
    fn fills_slug_and_fields() {
        let mut fields = Map::new();
        fields.insert("category".into(), json!("news"));
        let path = preview_link(
            "/blog/{category}/{slug}/",
            "welcome",
            Some("title"),
            &fields,
            UNIX_EPOCH,
        )
        .unwrap();
        assert_eq!(path, "/blog/news/welcome/");
    }

    #[test]
    fn rejects_unsafe_paths() {
        let fields = Map::new();
        assert!(preview_link("/../etc", "a", None, &fields, UNIX_EPOCH).is_err());
    }
}
