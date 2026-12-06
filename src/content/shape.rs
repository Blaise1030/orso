//! Pure helpers for `orso.json` content: patterns, file names, preview templates,
//! document formats, and schema-only saves. No I/O.

use serde_json::{json, Map, Value};
use std::time::{SystemTime, UNIX_EPOCH};

pub const FORMATS: &[&str] = &[
    "yaml-frontmatter",
    "json-frontmatter",
    "toml-frontmatter",
    "yaml",
    "json",
    "toml",
    "datagrid",
    "code",
    "raw",
];

/// Kinds that store a structured document and have no Markdown body.
pub fn document_kind(kind: &str) -> bool {
    matches!(kind, "json" | "yaml" | "toml" | "datagrid")
}

pub fn infer_kind(pattern_or_path: &str) -> String {
    let name = pattern_or_path
        .rsplit('/')
        .next()
        .unwrap_or(pattern_or_path);
    if name.ends_with(".mdx") {
        "mdx".into()
    } else if name.ends_with(".json") {
        "json".into()
    } else if name.ends_with(".yml") || name.ends_with(".yaml") {
        "yaml".into()
    } else if name.ends_with(".toml") {
        "toml".into()
    } else if name.ends_with(".csv") {
        "datagrid".into()
    } else {
        "markdown".into()
    }
}

pub fn default_pattern(kind: &str) -> &'static str {
    match kind {
        "mdx" => "*.mdx",
        "json" => "*.json",
        "yaml" => "*.yml",
        "toml" => "*.toml",
        "datagrid" => "*.csv",
        "code" | "raw" => "*.txt",
        _ => "*.md",
    }
}

/// `format` plus an optional `kind` must agree. Frontmatter formats are markdown,
/// unless kind is explicitly `mdx`.
pub fn kind_for_format(format: &str, kind: Option<&str>) -> Result<String, String> {
    let implied = match format {
        "yaml-frontmatter" | "json-frontmatter" | "toml-frontmatter" => "markdown",
        "yaml" => "yaml",
        "json" => "json",
        "toml" => "toml",
        "datagrid" => "datagrid",
        "code" => "code",
        "raw" => "raw",
        _ => return Err(format!("format {format:?} is not supported")),
    };
    match kind {
        None => Ok(implied.into()),
        Some("mdx") if implied == "markdown" => Ok("mdx".into()),
        Some(k) if k == implied => Ok(k.into()),
        Some(k) => Err(format!("kind {k:?} does not match format {format:?}")),
    }
}

/// `list: true` can only rewrite a whole document that is allowed to be an array.
pub fn list_format_ok(kind: &str, format: Option<&str>) -> bool {
    match format {
        Some("json" | "yaml" | "datagrid") => true,
        Some(_) => false,
        None => matches!(kind, "json" | "yaml" | "datagrid"),
    }
}

pub fn pattern_ok(kind: &str, pattern: &str, subfolders: bool) -> bool {
    if pattern.is_empty()
        || pattern.contains('\0')
        || pattern.contains("..")
        || pattern.contains('\\')
    {
        return false;
    }
    let recursive = pattern.starts_with("**/");
    if recursive && !subfolders {
        return false;
    }
    let body = pattern.strip_prefix("**/").unwrap_or(pattern);
    match kind {
        "json" => {
            body == "*.json" || (!recursive && !body.contains('*') && body.ends_with(".json"))
        }
        "markdown" => body == "*.md",
        "mdx" => body == "*.mdx",
        "yaml" => {
            body == "*.yml"
                || body == "*.yaml"
                || (!recursive
                    && !body.contains('*')
                    && (body.ends_with(".yml") || body.ends_with(".yaml")))
        }
        "toml" => {
            body == "*.toml" || (!recursive && !body.contains('*') && body.ends_with(".toml"))
        }
        "datagrid" => {
            body == "*.csv" || (!recursive && !body.contains('*') && body.ends_with(".csv"))
        }
        "code" | "raw" => simple_glob(body, recursive),
        _ => false,
    }
}

fn simple_glob(body: &str, recursive: bool) -> bool {
    if let Some(ext) = body.strip_prefix("*.") {
        return !ext.is_empty() && ext.chars().all(|c| c.is_ascii_alphanumeric());
    }
    !recursive && !body.contains('*') && !body.contains('/') && body.contains('.')
}

/// Extension a glob pattern adds to an entry id, including the dot (`.md`). Empty for a literal filename.
pub fn pattern_extension(pattern: &str) -> String {
    let body = pattern.strip_prefix("**/").unwrap_or(pattern);
    match body.strip_prefix('*') {
        Some(ext) if ext.starts_with('.') => ext.to_string(),
        _ => String::new(),
    }
}

/// Whether `rel` (path relative to the collection directory) is an entry of `pattern`.
pub fn listed(rel: &str, pattern: &str, subfolders: bool, exclude: &[String]) -> bool {
    if rel.is_empty() || rel.split('/').any(|p| p == "." || p == "..") {
        return false;
    }
    let name = rel.rsplit('/').next().unwrap_or(rel);
    if exclude.iter().any(|e| e == name || e == rel) {
        return false;
    }
    let nested = rel.contains('/');
    let recursive = subfolders || pattern.starts_with("**/");
    if nested && !recursive {
        return false;
    }
    let body = pattern.strip_prefix("**/").unwrap_or(pattern);
    if let Some(ext) = body.strip_prefix('*') {
        ext.starts_with('.') && name.ends_with(ext)
    } else {
        !nested && name == body
    }
}

/// Entry id for a collection-relative path: folders stay, the extension goes.
pub fn id_of(rel: &str) -> String {
    let (dir, name) = match rel.rfind('/') {
        Some(at) => (&rel[..at], &rel[at + 1..]),
        None => ("", rel),
    };
    let stem = match name.rfind('.') {
        Some(at) if at > 0 => &name[..at],
        _ => name,
    };
    if dir.is_empty() {
        stem.to_string()
    } else {
        format!("{dir}/{stem}")
    }
}

pub fn valid_slug(slug: &str) -> bool {
    !slug.is_empty()
        && slug.len() <= 100
        && slug.split('-').all(|part| {
            !part.is_empty()
                && part
                    .bytes()
                    .all(|b| b.is_ascii_lowercase() || b.is_ascii_digit())
        })
}

/// `strict` is the create/rename rule (slug segments). Updates of an existing flat id
/// may use [`valid_rel_id`] with `strict` false via the caller.
pub fn valid_rel_id(id: &str, subfolders: bool) -> bool {
    if id.is_empty() || id.len() > 200 || id.contains('\\') || id.contains('\0') {
        return false;
    }
    if !subfolders {
        return valid_slug(id);
    }
    if id.starts_with('/') || id.ends_with('/') {
        return false;
    }
    id.split('/').all(valid_slug)
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum FilenameVisibility {
    Hidden,
    Create,
    Always,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct FilenameSpec {
    pub template: String,
    pub field: FilenameVisibility,
}

pub fn filename_spec(value: &Value) -> Result<FilenameSpec, String> {
    match value {
        Value::String(template) if !template.is_empty() && !template.contains('\n') => {
            if let Some(problem) = template_problem(template) {
                return Err(problem.into());
            }
            Ok(FilenameSpec {
                template: template.clone(),
                field: FilenameVisibility::Hidden,
            })
        }
        Value::Object(obj) => {
            let template = obj
                .get("template")
                .and_then(Value::as_str)
                .filter(|s| !s.is_empty() && !s.contains('\n'))
                .ok_or_else(|| "filename.template must be a non-empty string".to_string())?;
            if let Some(problem) = template_problem(template) {
                return Err(problem.into());
            }
            let field = match obj.get("field") {
                None | Some(Value::Bool(false)) => FilenameVisibility::Hidden,
                Some(Value::Bool(true)) => FilenameVisibility::Always,
                Some(Value::String(s)) if s == "create" => FilenameVisibility::Create,
                Some(_) => return Err("filename.field must be false, true, or \"create\"".into()),
            };
            Ok(FilenameSpec {
                template: template.to_string(),
                field,
            })
        }
        _ => Err("filename must be a template string or { template, field }".into()),
    }
}

pub fn delimiters_of(value: Option<&Value>) -> Result<Option<(String, String)>, String> {
    match value {
        None => Ok(None),
        Some(Value::String(s)) if !s.is_empty() && !s.contains('\n') => {
            Ok(Some((s.clone(), s.clone())))
        }
        Some(Value::Array(items)) if items.len() == 2 => {
            let open = items[0]
                .as_str()
                .filter(|s| !s.is_empty() && !s.contains('\n'))
                .ok_or_else(|| "delimiters must be non-empty strings".to_string())?;
            let close = items[1]
                .as_str()
                .filter(|s| !s.is_empty() && !s.contains('\n'))
                .ok_or_else(|| "delimiters must be non-empty strings".to_string())?;
            Ok(Some((open.to_string(), close.to_string())))
        }
        _ => Err("delimiters must be a string or a pair of strings".into()),
    }
}

fn slugify(value: &str) -> String {
    let mut out = String::new();
    let mut hyphen = false;
    for c in value.chars() {
        if c.is_ascii_alphanumeric() {
            out.push(c.to_ascii_lowercase());
            hyphen = false;
        } else if !hyphen && !out.is_empty() {
            out.push('-');
            hyphen = true;
        }
    }
    while out.ends_with('-') {
        out.pop();
    }
    out
}

fn field_string(fields: &Map<String, Value>, key: &str) -> String {
    match fields.get(key) {
        Some(Value::String(s)) => s.clone(),
        Some(Value::Number(n)) => n.to_string(),
        Some(Value::Bool(b)) => b.to_string(),
        _ => String::new(),
    }
}

fn lookup_key<'a>(key: &'a str, fields: &'a Map<String, Value>) -> String {
    let name = key.strip_prefix("fields.").unwrap_or(key);
    field_string(fields, name)
}

struct Clock {
    year: i32,
    month: u32,
    day: u32,
    hour: u32,
    minute: u32,
    second: u32,
}

fn clock(now: SystemTime) -> Clock {
    let secs = now
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_secs())
        .unwrap_or(0);
    let days = (secs / 86_400) as i64;
    let tod = secs % 86_400;
    let (year, month, day) = civil_from_days(days);
    Clock {
        year,
        month,
        day,
        hour: (tod / 3600) as u32,
        minute: ((tod % 3600) / 60) as u32,
        second: (tod % 60) as u32,
    }
}

/// Howard Hinnant's civil_from_days, days since Unix epoch.
fn civil_from_days(days: i64) -> (i32, u32, u32) {
    let z = days + 719_468;
    let era = if z >= 0 { z } else { z - 146_096 } / 146_097;
    let doe = (z - era * 146_097) as u64;
    let yoe = (doe - doe / 1460 + doe / 36524 - doe / 146_096) / 365;
    let y = yoe as i64 + era * 400;
    let doy = doe - (365 * yoe + yoe / 4 - yoe / 100);
    let mp = (5 * doy + 2) / 153;
    let d = doy - (153 * mp + 2) / 5 + 1;
    let m = if mp < 10 { mp + 3 } else { mp - 9 };
    let y = if m <= 2 { y + 1 } else { y };
    (y as i32, m as u32, d as u32)
}

fn pad2(n: u32) -> String {
    format!("{n:02}")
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

/// Id (path without the pattern's extension) produced by a filename template.
pub fn filename_id(
    template: &str,
    extension: &str,
    primary_key: Option<&str>,
    fallback_slug: &str,
    fields: &Map<String, Value>,
    now: SystemTime,
) -> String {
    let clock = clock(now);
    // A leading `/` means "from the collection's root"; the caller places other names in a folder.
    let template = template.strip_prefix('/').unwrap_or(template);
    // Without `view.primary`, the first of title, name and label that has a value.
    let primary = match primary_key {
        Some(key) => slugify(&field_string(fields, key)),
        None => ["title", "name", "label"]
            .iter()
            .map(|key| slugify(&field_string(fields, key)))
            .find(|s| !s.is_empty())
            .unwrap_or_default(),
    };
    let primary = if primary.is_empty() {
        fallback_slug.to_string()
    } else {
        primary
    };
    let rendered = render_tokens(template, |key| match key {
        "primary" | "slug" => primary.clone(),
        "year" => clock.year.to_string(),
        "month" => pad2(clock.month),
        "day" => pad2(clock.day),
        "hour" => pad2(clock.hour),
        "minute" => pad2(clock.minute),
        "second" => pad2(clock.second),
        other => slugify(&lookup_key(other, fields)),
    });
    // Empty segments are kept so `valid_rel_id` refuses the name rather than hiding them.
    match rendered.strip_suffix(extension) {
        Some(stem) if !extension.is_empty() => stem.to_string(),
        _ => rendered,
    }
}

/// Why a filename template cannot name files: one leading `/` is allowed (start from the
/// collection's root), and every other segment must be a plain name.
fn template_problem(template: &str) -> Option<&'static str> {
    if template.starts_with("//") {
        return Some("filename template starts with more than one /");
    }
    if template.contains('\\') {
        return Some("filename template uses a backslash; use / between folders");
    }
    let segments = template.strip_prefix('/').unwrap_or(template).split('/');
    for segment in segments {
        if segment.is_empty() {
            return Some("filename template has an empty folder or file name");
        }
        if segment == "." || segment == ".." {
            return Some("filename template uses . or .. as a folder");
        }
    }
    None
}

/// Site path for Open preview. Field tokens keep their stored text.
pub fn preview_link(
    template: &str,
    id: &str,
    primary_key: Option<&str>,
    fields: &Map<String, Value>,
    now: SystemTime,
) -> Result<String, String> {
    let clock = clock(now);
    let primary = primary_key
        .map(|key| field_string(fields, key))
        .filter(|s| !s.is_empty())
        .unwrap_or_else(|| id.to_string());
    let rendered = render_tokens(template, |key| match key {
        "slug" | "id" => id.to_string(),
        "primary" => primary.clone(),
        "year" => clock.year.to_string(),
        "month" => pad2(clock.month),
        "day" => pad2(clock.day),
        "hour" => pad2(clock.hour),
        "minute" => pad2(clock.minute),
        "second" => pad2(clock.second),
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

fn split_frontmatter<'a>(source: &'a str, open: &str, close: &str) -> Option<(&'a str, &'a str)> {
    let mut lines = source.split_inclusive('\n');
    let first = lines.next()?;
    if first.trim_end_matches(['\n', '\r']) != open {
        return None;
    }
    let mut body_at = first.len();
    let start = body_at;
    for line in lines {
        if line.trim_end_matches(['\n', '\r']) == close {
            return Some((&source[start..body_at], &source[body_at + line.len()..]));
        }
        body_at += line.len();
    }
    None
}

fn effective_format<'a>(kind: &str, format: Option<&'a str>) -> &'a str {
    format.unwrap_or(match kind {
        "json" => "json",
        "yaml" => "yaml",
        "toml" => "toml",
        "datagrid" => "datagrid",
        "code" => "code",
        "raw" => "raw",
        _ => "yaml-frontmatter",
    })
}

pub fn parse_document(
    kind: &str,
    format: Option<&str>,
    delimiters: Option<(&str, &str)>,
    source: &str,
) -> (Value, String) {
    let format = effective_format(kind, format);
    let (open, close) = delimiters.unwrap_or(("---", "---"));
    match format {
        "json" => (
            serde_json::from_str(source).unwrap_or(Value::Null),
            String::new(),
        ),
        "yaml" => (
            serde_yaml::from_str(source).unwrap_or(Value::Null),
            String::new(),
        ),
        "toml" => (parse_toml(source).unwrap_or(Value::Null), String::new()),
        "datagrid" => (Value::Array(parse_csv(source)), String::new()),
        "code" | "raw" => (Value::Object(Map::new()), source.to_string()),
        "json-frontmatter" => match split_frontmatter(source, open, close) {
            Some((fm, body)) => (
                serde_json::from_str(fm).unwrap_or(Value::Null),
                body.to_string(),
            ),
            None => (Value::Null, source.to_string()),
        },
        "toml-frontmatter" => match split_frontmatter(source, open, close) {
            Some((fm, body)) => (parse_toml(fm).unwrap_or(Value::Null), body.to_string()),
            None => (Value::Null, source.to_string()),
        },
        _ => match split_frontmatter(source, open, close) {
            Some((fm, body)) => (
                serde_yaml::from_str(fm).unwrap_or(Value::Null),
                body.to_string(),
            ),
            None => (Value::Null, source.to_string()),
        },
    }
}

pub fn render_document(
    kind: &str,
    format: Option<&str>,
    delimiters: Option<(&str, &str)>,
    fields: &Value,
    body: &str,
) -> Result<String, String> {
    let format = effective_format(kind, format);
    let (open, close) = delimiters.unwrap_or(("---", "---"));
    match format {
        "json" => {
            if !body.is_empty() {
                return Err("JSON entries have no body".into());
            }
            let text = serde_json::to_string_pretty(fields).map_err(|e| e.to_string())?;
            Ok(format!("{text}\n"))
        }
        "yaml" => {
            if !body.is_empty() {
                return Err("YAML entries have no body".into());
            }
            serde_yaml::to_string(fields).map_err(|e| e.to_string())
        }
        "toml" => {
            if !body.is_empty() {
                return Err("TOML entries have no body".into());
            }
            let value = json_to_toml(fields)?;
            toml::to_string(&value).map_err(|e| e.to_string())
        }
        "datagrid" => {
            if !body.is_empty() {
                return Err("datagrid entries have no body".into());
            }
            let rows = fields.as_array().cloned().unwrap_or_else(|| {
                fields
                    .as_object()
                    .map(|m| vec![Value::Object(m.clone())])
                    .unwrap_or_default()
            });
            Ok(write_csv(&rows))
        }
        "code" | "raw" => Ok(body.to_string()),
        other => {
            let Some(map) = fields.as_object() else {
                return Err("frontmatter entries are objects".into());
            };
            let fm = match other {
                "json-frontmatter" => {
                    serde_json::to_string_pretty(map).map_err(|e| e.to_string())?
                }
                "toml-frontmatter" => {
                    let value = json_to_toml(fields)?;
                    toml::to_string(&value).map_err(|e| e.to_string())?
                }
                _ => yaml_flow(map),
            };
            let fm = fm.trim_end_matches('\n');
            Ok(format!("{open}\n{fm}\n{close}\n{body}"))
        }
    }
}

/// JSON-looking YAML so YAML 1.1 parsers (Astro) do not reinterpret dates.
fn yaml_flow(fields: &Map<String, Value>) -> String {
    let mut yaml = String::new();
    for (key, value) in fields {
        let plain = key
            .chars()
            .next()
            .is_some_and(|c| c.is_ascii_alphabetic() || c == '_')
            && key.chars().all(|c| c.is_ascii_alphanumeric() || c == '_');
        let key = if plain {
            key.clone()
        } else {
            Value::from(key.as_str()).to_string()
        };
        yaml.push_str(&format!("{key}: {value}\n"));
    }
    yaml
}

fn parse_toml(source: &str) -> Option<Value> {
    let value: toml::Value = toml::from_str(source).ok()?;
    Some(toml_to_json(value))
}

fn toml_to_json(value: toml::Value) -> Value {
    match value {
        toml::Value::String(s) => Value::String(s),
        toml::Value::Integer(i) => Value::Number(i.into()),
        toml::Value::Float(f) => serde_json::Number::from_f64(f)
            .map(Value::Number)
            .unwrap_or(Value::Null),
        toml::Value::Boolean(b) => Value::Bool(b),
        toml::Value::Datetime(d) => Value::String(d.to_string()),
        toml::Value::Array(items) => Value::Array(items.into_iter().map(toml_to_json).collect()),
        toml::Value::Table(table) => {
            let mut map = Map::new();
            for (k, v) in table {
                map.insert(k, toml_to_json(v));
            }
            Value::Object(map)
        }
    }
}

fn json_to_toml(value: &Value) -> Result<toml::Value, String> {
    match value {
        Value::Null => Err("TOML cannot store null".into()),
        Value::Bool(b) => Ok(toml::Value::Boolean(*b)),
        Value::Number(n) => {
            if let Some(i) = n.as_i64() {
                Ok(toml::Value::Integer(i))
            } else if let Some(f) = n.as_f64() {
                Ok(toml::Value::Float(f))
            } else {
                Err("TOML cannot store this number".into())
            }
        }
        Value::String(s) => Ok(toml::Value::String(s.clone())),
        Value::Array(items) => Ok(toml::Value::Array(
            items
                .iter()
                .map(json_to_toml)
                .collect::<Result<Vec<_>, _>>()?,
        )),
        Value::Object(map) => {
            let mut table = toml::map::Map::new();
            for (k, v) in map {
                table.insert(k.clone(), json_to_toml(v)?);
            }
            Ok(toml::Value::Table(table))
        }
    }
}

fn parse_csv(source: &str) -> Vec<Value> {
    let rows = csv_rows(source);
    let Some((header, rest)) = rows.split_first() else {
        return Vec::new();
    };
    if header.is_empty() {
        return Vec::new();
    }
    rest.iter()
        .filter(|row| row.iter().any(|c| !c.is_empty()))
        .map(|row| {
            let mut map = Map::new();
            for (i, key) in header.iter().enumerate() {
                if key.is_empty() {
                    continue;
                }
                map.insert(
                    key.clone(),
                    Value::String(row.get(i).cloned().unwrap_or_default()),
                );
            }
            Value::Object(map)
        })
        .collect()
}

fn csv_rows(source: &str) -> Vec<Vec<String>> {
    let mut rows = Vec::new();
    let mut row = Vec::new();
    let mut cell = String::new();
    let mut chars = source.chars().peekable();
    let mut quoted = false;
    while let Some(c) = chars.next() {
        if quoted {
            if c == '"' {
                if chars.peek() == Some(&'"') {
                    chars.next();
                    cell.push('"');
                } else {
                    quoted = false;
                }
            } else {
                cell.push(c);
            }
            continue;
        }
        match c {
            '"' if cell.is_empty() => quoted = true,
            ',' => {
                row.push(std::mem::take(&mut cell));
            }
            '\n' => {
                row.push(std::mem::take(&mut cell));
                rows.push(std::mem::take(&mut row));
            }
            '\r' => {}
            _ => cell.push(c),
        }
    }
    if !cell.is_empty() || !row.is_empty() {
        row.push(cell);
        rows.push(row);
    }
    rows
}

fn write_csv(rows: &[Value]) -> String {
    let mut headers: Vec<String> = Vec::new();
    for row in rows {
        if let Some(map) = row.as_object() {
            for key in map.keys() {
                if !headers.iter().any(|h| h == key) {
                    headers.push(key.clone());
                }
            }
        }
    }
    let mut out = String::new();
    push_csv_row(
        &mut out,
        &headers.iter().map(|h| h.as_str()).collect::<Vec<_>>(),
    );
    for row in rows {
        let map = row.as_object();
        let cells: Vec<String> = headers
            .iter()
            .map(|key| match map.and_then(|m| m.get(key)) {
                Some(Value::String(s)) => s.clone(),
                Some(Value::Null) | None => String::new(),
                Some(other) => other.to_string(),
            })
            .collect();
        push_csv_row(
            &mut out,
            &cells.iter().map(String::as_str).collect::<Vec<_>>(),
        );
    }
    out
}

fn push_csv_row(out: &mut String, cells: &[&str]) {
    for (i, cell) in cells.iter().enumerate() {
        if i > 0 {
            out.push(',');
        }
        if cell.contains([',', '"', '\n', '\r']) {
            out.push('"');
            out.push_str(&cell.replace('"', "\"\""));
            out.push('"');
        } else {
            out.push_str(cell);
        }
    }
    out.push('\n');
}

/// Whether this descriptor stores one value per language (`localized: true`).
pub fn is_localized(schema: &Value) -> bool {
    schema.get("localized").and_then(Value::as_bool) == Some(true)
}

/// Project stored fields to the values shown for `locale`: localized maps unwrap to that
/// language's value; shared fields pass through.
pub fn project_locale(schema: &Value, stored: &Value, locale: &str) -> Value {
    if is_localized(schema) {
        return match stored {
            Value::Object(map) => map.get(locale).cloned().unwrap_or(Value::Null),
            other => other.clone(),
        };
    }
    match (schema.get("type").and_then(Value::as_str), stored) {
        (Some("object"), Value::Object(map)) => {
            let Some(props) = schema.get("properties").and_then(Value::as_object) else {
                return stored.clone();
            };
            let mut out = Map::new();
            for (key, child) in props {
                if let Some(value) = map.get(key) {
                    let projected = project_locale(child, value, locale);
                    if projected != Value::Null {
                        out.insert(key.clone(), projected);
                    }
                }
            }
            // Keep keys the schema does not name (merge / unknown).
            for (key, value) in map {
                if !props.contains_key(key) {
                    out.insert(key.clone(), value.clone());
                }
            }
            Value::Object(out)
        }
        (Some("array"), Value::Array(items)) => {
            if let Some(item_schema) = schema.get("items") {
                Value::Array(
                    items
                        .iter()
                        .map(|item| project_locale(item_schema, item, locale))
                        .collect(),
                )
            } else {
                stored.clone()
            }
        }
        _ => stored.clone(),
    }
}

/// Merge the form's values for `locale` back into the stored localized maps. Shared fields
/// take the edited value; localized fields update only that language's slot.
pub fn merge_locale(schema: &Value, stored: &Value, edited: &Value, locale: &str) -> Value {
    if is_localized(schema) {
        let mut map = match stored {
            Value::Object(map) => map.clone(),
            _ => Map::new(),
        };
        match edited {
            Value::Null => {
                map.remove(locale);
            }
            value => {
                map.insert(locale.to_string(), value.clone());
            }
        }
        return Value::Object(map);
    }
    match (schema.get("type").and_then(Value::as_str), edited) {
        (Some("object"), Value::Object(edited_map)) => {
            let Some(props) = schema.get("properties").and_then(Value::as_object) else {
                return edited.clone();
            };
            let stored_map = stored.as_object().cloned().unwrap_or_default();
            let mut out = Map::new();
            for (key, child) in props {
                let stored_child = stored_map.get(key).cloned().unwrap_or(Value::Null);
                match edited_map.get(key) {
                    None if is_localized(child) => {
                        // The form omitted this locale's value; keep the other languages.
                        if stored_child != Value::Null {
                            out.insert(key.clone(), stored_child);
                        }
                    }
                    None => {}
                    Some(edited_child) => {
                        out.insert(
                            key.clone(),
                            merge_locale(child, &stored_child, edited_child, locale),
                        );
                    }
                }
            }
            for (key, value) in &stored_map {
                if !props.contains_key(key) {
                    out.insert(key.clone(), value.clone());
                }
            }
            for (key, value) in edited_map {
                if !props.contains_key(key) {
                    out.insert(key.clone(), value.clone());
                }
            }
            Value::Object(out)
        }
        (Some("array"), Value::Array(items)) => {
            if let Some(item_schema) = schema.get("items") {
                Value::Array(
                    items
                        .iter()
                        .enumerate()
                        .map(|(i, item)| {
                            let stored_item = stored
                                .as_array()
                                .and_then(|a| a.get(i))
                                .cloned()
                                .unwrap_or(Value::Null);
                            merge_locale(item_schema, &stored_item, item, locale)
                        })
                        .collect(),
                )
            } else {
                edited.clone()
            }
        }
        _ => edited.clone(),
    }
}

/// Refuse `localized: true` nested under another `localized: true` (Pages CMS).
pub fn check_localized_fields(fields: &Value) -> Result<(), String> {
    check_localized_array(fields, false)
}

/// Whether any field in a Pages CMS fields array sets `localized: true`.
pub fn fields_mark_localized(fields: &Value) -> bool {
    let Some(arr) = fields.as_array() else {
        return false;
    };
    for field in arr {
        let Some(obj) = field.as_object() else {
            continue;
        };
        if obj.get("localized").and_then(Value::as_bool) == Some(true) {
            return true;
        }
        if let Some(nested) = obj.get("fields") {
            if fields_mark_localized(nested) {
                return true;
            }
        }
        if let Some(items) = obj.get("items") {
            if (items.get("type").is_some() || items.get("component").is_some())
                && fields_mark_localized(&Value::Array(vec![items.clone()]))
            {
                return true;
            }
        }
        if let Some(blocks) = obj.get("blocks").and_then(Value::as_array) {
            for block in blocks {
                if let Some(nested) = block.get("fields") {
                    if fields_mark_localized(nested) {
                        return true;
                    }
                }
            }
        }
    }
    false
}

fn check_localized_array(fields: &Value, under_localized: bool) -> Result<(), String> {
    let Some(arr) = fields.as_array() else {
        return Ok(());
    };
    for field in arr {
        let Some(obj) = field.as_object() else {
            continue;
        };
        let localized = obj.get("localized").and_then(Value::as_bool) == Some(true);
        if localized && under_localized {
            let name = obj.get("name").and_then(Value::as_str).unwrap_or("field");
            return Err(format!(
                "{name:?} sets localized inside another localized field; mark only one level"
            ));
        }
        if let Some(nested) = obj.get("fields") {
            check_localized_array(nested, under_localized || localized)?;
        }
        if let Some(items) = obj.get("items") {
            if items.get("type").is_some() || items.get("component").is_some() {
                check_localized_array(
                    &Value::Array(vec![items.clone()]),
                    under_localized || localized,
                )?;
            }
        }
        if let Some(blocks) = obj.get("blocks").and_then(Value::as_array) {
            for block in blocks {
                if let Some(nested) = block.get("fields") {
                    check_localized_array(nested, under_localized || localized)?;
                }
            }
        }
    }
    Ok(())
}

/// Problems when a required localized field is missing or empty for any of `locales`.
pub fn localized_required_issues(schema: &Value, fields: &Value, locales: &[String]) -> Vec<Value> {
    let mut issues = Vec::new();
    check_localized_required(schema, Some(fields), locales, &mut Vec::new(), &mut issues);
    issues
}

fn check_localized_required(
    schema: &Value,
    value: Option<&Value>,
    locales: &[String],
    path: &mut Vec<Value>,
    issues: &mut Vec<Value>,
) {
    if is_localized(schema) {
        let required = schema.get("required").and_then(Value::as_bool) != Some(false);
        let not_empty = schema.get("notEmpty").and_then(Value::as_bool) == Some(true);
        if !required {
            return;
        }
        let map = value.and_then(Value::as_object);
        for locale in locales {
            let slot = map.and_then(|m| m.get(locale));
            let missing = match slot {
                None | Some(Value::Null) => true,
                Some(Value::String(s)) if not_empty && s.is_empty() => true,
                Some(Value::Array(a)) if not_empty && a.is_empty() => true,
                Some(Value::Object(o)) if not_empty && o.is_empty() => true,
                _ => false,
            };
            if missing {
                issues.push(json!({ "path": path.clone(), "message": "required" }));
                return;
            }
        }
        return;
    }
    match (schema.get("type").and_then(Value::as_str), value) {
        (Some("object"), Some(Value::Object(map))) => {
            let Some(props) = schema.get("properties").and_then(Value::as_object) else {
                return;
            };
            for (key, child) in props {
                path.push(Value::String(key.clone()));
                check_localized_required(child, map.get(key), locales, path, issues);
                path.pop();
            }
        }
        (Some("array"), Some(Value::Array(items))) => {
            if let Some(item_schema) = schema.get("items") {
                for (i, item) in items.iter().enumerate() {
                    path.push(Value::from(i));
                    check_localized_required(item_schema, Some(item), locales, path, issues);
                    path.pop();
                }
            }
        }
        _ => {}
    }
}

/// Drop keys the schema does not define. Objects and arrays of objects are walked.
/// A schema without `properties` is left alone. Keys named in `hiddenKeys` (fields declared
/// `hidden`, so not in `properties`) are kept as they are. Localized fields keep their locale
/// keys and walk each language's value against the inner type.
pub fn retain_schema(schema: &Value, value: &mut Value) {
    if is_localized(schema) {
        if let Value::Object(map) = value {
            let mut inner = schema.clone();
            if let Some(obj) = inner.as_object_mut() {
                obj.remove("localized");
            }
            for slot in map.values_mut() {
                retain_schema(&inner, slot);
            }
        }
        return;
    }
    let kind = schema.get("type").and_then(Value::as_str);
    // A union value is checked against its own variant, picked by its discriminator. A value
    // of no configured variant (renamed, hidden or removed since) is left as it is.
    if kind == Some("union") && value.is_object() {
        let chosen = schema
            .get("discriminator")
            .and_then(Value::as_str)
            .and_then(|key| Some((key, value.get(key)?)))
            .and_then(|(key, name)| {
                schema.get("variants")?.as_array()?.iter().find(|v| {
                    v.get("properties")
                        .and_then(|p| p.get(key))
                        .and_then(|d| d.get("values"))
                        .and_then(|vals| vals.get(0))
                        == Some(name)
                })
            });
        if let Some(variant) = chosen {
            retain_schema(variant, value);
        }
        return;
    }
    match (kind, &mut *value) {
        (Some("object"), Value::Object(map)) => {
            let Some(props) = schema.get("properties").and_then(Value::as_object) else {
                return;
            };
            let hidden = schema.get("hiddenKeys").and_then(Value::as_array);
            let keys: Vec<String> = map.keys().cloned().collect();
            for key in keys {
                if hidden.is_some_and(|h| h.iter().any(|k| k.as_str() == Some(key.as_str()))) {
                    continue;
                }
                match props.get(&key) {
                    Some(child) => {
                        if let Some(slot) = map.get_mut(&key) {
                            retain_schema(child, slot);
                        }
                    }
                    None => {
                        map.remove(&key);
                    }
                }
            }
        }
        (Some("array"), Value::Array(items)) => {
            if let Some(item_schema) = schema.get("items") {
                for item in items {
                    retain_schema(item_schema, item);
                }
            }
        }
        _ => {}
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    fn fields(value: Value) -> Map<String, Value> {
        value.as_object().cloned().unwrap()
    }

    #[test]
    fn globstar_needs_subfolders_and_flat_globs_stay() {
        assert!(pattern_ok("markdown", "*.md", false));
        assert!(!pattern_ok("markdown", "**/*.md", false));
        assert!(pattern_ok("markdown", "**/*.md", true));
        assert!(pattern_ok("code", "*.ts", false));
        assert!(pattern_ok("datagrid", "*.csv", false));
        assert!(pattern_ok("json", "site.json", false));
        assert!(!pattern_ok("markdown", "*.json", false));
    }

    #[test]
    fn listing_skips_excluded_and_nested_until_asked() {
        assert!(listed("hello.md", "*.md", false, &[]));
        assert!(!listed("guides/hello.md", "*.md", false, &[]));
        assert!(listed("guides/hello.md", "*.md", true, &[]));
        assert!(!listed("README.md", "*.md", false, &["README.md".into()]));
        assert_eq!(id_of("guides/hello.md"), "guides/hello");
    }

    #[test]
    fn filename_template_uses_primary_and_date() {
        let now = SystemTime::UNIX_EPOCH + std::time::Duration::from_secs(1_764_374_400);
        // 2025-11-29 00:00:00 UTC is not this constant; pin via clock by checking tokens exist.
        let map = fields(json!({"title": "Hello World"}));
        let id = filename_id(
            "{year}-{month}-{day}-{primary}.md",
            ".md",
            Some("title"),
            "untitled",
            &map,
            now,
        );
        assert!(id.ends_with("-hello-world"), "{id}");
        assert!(!id.ends_with(".md"), "{id}");
        assert!(valid_rel_id(
            filename_id("{year}/{primary}", "", Some("title"), "untitled", &map, now).as_str(),
            true
        ));
    }

    /// 2026-03-01 09:05:07 UTC.
    fn march_first() -> SystemTime {
        UNIX_EPOCH + std::time::Duration::from_secs(1_772_355_907)
    }

    #[test]
    fn filename_fills_time_parts_and_fields_by_either_name() {
        let map = fields(json!({"title": "Hello World", "category": "News / Updates"}));
        let id = |t: &str| filename_id(t, ".md", Some("title"), "untitled", &map, march_first());
        assert_eq!(
            id("{year}{month}{day}-{hour}{minute}{second}-{primary}.md"),
            "20260301-090507-hello-world"
        );
        assert_eq!(
            id("{fields.category}/{category}-{slug}.md"),
            "news-updates/news-updates-hello-world"
        );
    }

    #[test]
    fn filename_primary_is_view_primary_else_title_name_or_label() {
        let id = |primary: Option<&str>, v: Value| {
            filename_id(
                "{primary}.md",
                ".md",
                primary,
                "untitled",
                &fields(v),
                march_first(),
            )
        };
        assert_eq!(id(None, json!({"name": "Ada Lovelace"})), "ada-lovelace");
        assert_eq!(
            id(None, json!({"label": "Big Sale", "name": ""})),
            "big-sale"
        );
        assert_eq!(id(None, json!({"title": "T", "name": "N"})), "t");
        assert_eq!(id(None, json!({"name": "N", "label": "L"})), "n");
        assert_eq!(
            id(Some("sku"), json!({"title": "T", "sku": "AB-1"})),
            "ab-1"
        );
        assert_eq!(id(None, json!({})), "untitled");
    }

    #[test]
    fn filename_with_a_leading_slash_starts_from_the_collection_root() {
        let map = fields(json!({"title": "Hello"}));
        let id = filename_id(
            "/{year}/{primary}.md",
            ".md",
            Some("title"),
            "untitled",
            &map,
            march_first(),
        );
        assert_eq!(id, "2026/hello");
    }

    #[test]
    fn filename_keeps_an_empty_generated_segment_so_it_is_refused() {
        let map = fields(json!({"title": "Hi"}));
        let id = filename_id(
            "{fields.missing}/{primary}.md",
            ".md",
            Some("title"),
            "untitled",
            &map,
            march_first(),
        );
        assert!(!valid_rel_id(&id, true), "{id}");
    }

    #[test]
    fn filename_templates_with_unusable_segments_are_rejected() {
        for ok in [
            "{primary}.md",
            "/{year}/{primary}.md",
            "{primary}/_index.md",
            "{year}-{month}-{day}-{primary}.md",
        ] {
            assert!(filename_spec(&json!(ok)).is_ok(), "{ok}");
        }
        for bad in [
            "//{primary}.md",
            "a\\{primary}.md",
            "../{primary}.md",
            "a/./{primary}.md",
            "a//{primary}.md",
            "{primary}/",
            "/",
        ] {
            assert!(filename_spec(&json!(bad)).is_err(), "{bad}");
            assert!(
                filename_spec(&json!({"template": bad, "field": "create"})).is_err(),
                "{bad}"
            );
        }
    }

    #[test]
    fn preview_link_fills_slug_and_fields() {
        let map = fields(json!({"category": "news"}));
        let path = preview_link(
            "/blog/{category}/{slug}/",
            "welcome",
            Some("title"),
            &map,
            UNIX_EPOCH,
        )
        .unwrap();
        assert_eq!(path, "/blog/news/welcome/");
        assert!(preview_link("/../etc", "a", None, &map, UNIX_EPOCH).is_err());
    }

    #[test]
    fn frontmatter_delimiters_and_csv_round_trip() {
        let source = "+++\ntitle: Hi\n+++\nBody\n";
        let (fields, body) = parse_document("markdown", None, Some(("+++", "+++")), source);
        assert_eq!(fields["title"], "Hi");
        assert_eq!(body, "Body\n");
        let csv = "title,note\nHello,\"a, b\"\n";
        let rows = parse_document("datagrid", None, None, csv).0;
        assert_eq!(rows[0]["title"], "Hello");
        assert_eq!(rows[0]["note"], "a, b");
    }

    #[test]
    fn retain_schema_drops_unknown_keys() {
        let schema = json!({
            "type": "object",
            "properties": { "title": { "type": "string" } }
        });
        let mut value = json!({"title": "Hi", "extra": 1});
        retain_schema(&schema, &mut value);
        assert_eq!(value, json!({"title": "Hi"}));
    }

    #[test]
    fn retain_schema_keeps_hidden_keys_at_every_level() {
        let schema = json!({
            "type": "object",
            "hiddenKeys": ["legacyId"],
            "properties": {
                "title": { "type": "string" },
                "seo": {
                    "type": "object",
                    "hiddenKeys": ["tracking"],
                    "properties": { "title": { "type": "string" } }
                },
                "blocks": {
                    "type": "array",
                    "items": {
                        "type": "union",
                        "discriminator": "type",
                        "variants": [{
                            "type": "object",
                            "hiddenKeys": ["key"],
                            "properties": { "type": { "type": "literal", "values": ["hero"] } }
                        }]
                    }
                }
            }
        });
        let mut value = json!({
            "title": "Hi", "legacyId": 42, "extra": 1,
            "seo": { "title": "S", "tracking": "t", "junk": true },
            "blocks": [{ "type": "hero", "key": "k", "junk": 1 }]
        });
        retain_schema(&schema, &mut value);
        assert_eq!(
            value,
            json!({
                "title": "Hi", "legacyId": 42,
                "seo": { "title": "S", "tracking": "t" },
                "blocks": [{ "type": "hero", "key": "k" }]
            })
        );
    }

    fn hero_union() -> Value {
        json!({ "type": "object", "properties": { "hero": {
            "type": "union", "discriminator": "type", "variants": [
                { "type": "object", "properties": {
                    "type": { "type": "literal", "values": ["image"] },
                    "media": { "type": "object", "properties": { "src": {}, "alt": {} } }
                } },
                { "type": "object", "properties": {
                    "type": { "type": "literal", "values": ["video"] },
                    "media": { "type": "object", "properties": { "url": {} } }
                } }
            ]
        } } })
    }

    #[test]
    fn retain_schema_checks_a_union_against_its_own_variant() {
        // Both variants have `media`, shaped differently: the image's keeps its own keys.
        let mut value = json!({ "hero": { "type": "image", "media": { "src": "a.png", "alt": "A", "url": "x" } } });
        retain_schema(&hero_union(), &mut value);
        assert_eq!(
            value,
            json!({ "hero": { "type": "image", "media": { "src": "a.png", "alt": "A" } } })
        );
    }

    #[test]
    fn retain_schema_leaves_a_union_value_of_no_known_variant_alone() {
        let mut value = json!({ "hero": { "type": "gallery", "items": 3 } });
        retain_schema(&hero_union(), &mut value);
        assert_eq!(value, json!({ "hero": { "type": "gallery", "items": 3 } }));
    }

    #[test]
    fn toml_object_round_trips() {
        let rendered =
            render_document("toml", None, None, &json!({"title": "Hi", "n": 2}), "").unwrap();
        let parsed = parse_document("toml", None, None, &rendered).0;
        assert_eq!(parsed["title"], "Hi");
        assert_eq!(parsed["n"], 2);
    }

    /// A field with `localized: true` stores one value per language.
    #[test]
    fn localized_field_is_a_map_of_locale_to_value() {
        let schema = json!({
            "type": "object",
            "properties": {
                "title": { "type": "string", "localized": true },
                "price": { "type": "number" }
            }
        });
        let stored = json!({ "title": { "en": "Red mug", "fr": "Mug rouge" }, "price": 12 });
        assert_eq!(
            project_locale(&schema, &stored, "fr"),
            json!({ "title": "Mug rouge", "price": 12 })
        );
        let edited = json!({ "title": "Mug rouge", "price": 15 });
        assert_eq!(
            merge_locale(&schema, &stored, &edited, "fr"),
            json!({ "title": { "en": "Red mug", "fr": "Mug rouge" }, "price": 15 })
        );
    }

    /// An object with `localized: true` stores the whole object per language.
    #[test]
    fn localized_object_is_a_map_of_locale_to_object() {
        let schema = json!({
            "type": "object",
            "properties": {
                "hero": {
                    "type": "object",
                    "localized": true,
                    "properties": { "title": { "type": "string" } }
                }
            }
        });
        let stored = json!({ "hero": { "en": { "title": "Hi" }, "fr": { "title": "Bonjour" } } });
        assert_eq!(
            project_locale(&schema, &stored, "fr"),
            json!({ "hero": { "title": "Bonjour" } })
        );
        let edited = json!({ "hero": { "title": "Salut" } });
        assert_eq!(
            merge_locale(&schema, &stored, &edited, "fr"),
            json!({ "hero": { "en": { "title": "Hi" }, "fr": { "title": "Salut" } } })
        );
    }

    /// A list with `localized: true` stores a separate list per language.
    #[test]
    fn localized_list_is_a_map_of_locale_to_array() {
        let schema = json!({
            "type": "object",
            "properties": {
                "tags": {
                    "type": "array",
                    "localized": true,
                    "items": { "type": "string" }
                }
            }
        });
        let stored = json!({ "tags": { "en": ["a", "b"], "fr": ["x"] } });
        assert_eq!(
            project_locale(&schema, &stored, "fr"),
            json!({ "tags": ["x"] })
        );
        let edited = json!({ "tags": ["x", "y"] });
        assert_eq!(
            merge_locale(&schema, &stored, &edited, "fr"),
            json!({ "tags": { "en": ["a", "b"], "fr": ["x", "y"] } })
        );
    }

    /// When the entry itself is localized, the whole document is one object per language.
    #[test]
    fn localized_entry_is_a_map_of_locale_to_fields() {
        let schema = json!({
            "type": "object",
            "localized": true,
            "properties": {
                "title": { "type": "string" },
                "price": { "type": "number" }
            }
        });
        let stored = json!({
            "en": { "title": "Red mug", "price": 12 },
            "fr": { "title": "Mug rouge", "price": 12 }
        });
        assert_eq!(
            project_locale(&schema, &stored, "fr"),
            json!({ "title": "Mug rouge", "price": 12 })
        );
        let edited = json!({ "title": "Mug rouge", "price": 15 });
        assert_eq!(
            merge_locale(&schema, &stored, &edited, "fr"),
            json!({
                "en": { "title": "Red mug", "price": 12 },
                "fr": { "title": "Mug rouge", "price": 15 }
            })
        );
    }

    /// Nested `localized: true` inside an already-localized field is refused.
    #[test]
    fn nested_localized_is_rejected() {
        assert!(check_localized_fields(&json!([
            { "name": "title", "type": "string", "localized": true }
        ]))
        .is_ok());
        let nested_object = json!([
            {
                "name": "hero",
                "type": "object",
                "localized": true,
                "fields": [
                    { "name": "title", "type": "string", "localized": true }
                ]
            }
        ]);
        let err = check_localized_fields(&nested_object).unwrap_err();
        assert!(
            err.contains("\"title\"") && err.contains("localized"),
            "{err}"
        );
        let nested_list = json!([
            {
                "name": "tags",
                "type": "array",
                "localized": true,
                "items": { "name": "tag", "type": "string", "localized": true }
            }
        ]);
        let err = check_localized_fields(&nested_list).unwrap_err();
        assert!(
            err.contains("\"tag\"") && err.contains("localized"),
            "{err}"
        );
    }

    /// A required localized field needs a value in every language.
    #[test]
    fn required_localized_field_needs_every_language() {
        let schema = json!({
            "type": "object",
            "properties": {
                "title": { "type": "string", "required": true, "notEmpty": true, "localized": true },
                "blurb": { "type": "string", "required": false, "localized": true },
                "price": { "type": "number", "required": true }
            }
        });
        let locales = ["en".into(), "fr".into()];
        let missing_fr = json!({ "title": { "en": "Red mug" }, "price": 12 });
        assert_eq!(
            localized_required_issues(&schema, &missing_fr, &locales),
            vec![json!({ "path": ["title"], "message": "required" })]
        );
        let empty_fr = json!({ "title": { "en": "Red mug", "fr": "" }, "price": 12 });
        assert_eq!(
            localized_required_issues(&schema, &empty_fr, &locales),
            vec![json!({ "path": ["title"], "message": "required" })]
        );
        let ok = json!({ "title": { "en": "Red mug", "fr": "Mug rouge" }, "price": 12 });
        assert!(localized_required_issues(&schema, &ok, &locales).is_empty());
    }
}
