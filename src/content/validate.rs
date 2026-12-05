//! Field validation against a FieldDescriptor tree (from `orso.yml` or the manifest), run before
//! every save. List lengths are checked against `minItems`/`maxItems`. Nested objects, list items and block/union items are checked too; each problem is
//! reported with its field path (`["seo", "title"]`, `["faq", 1, "question"]`) so the editor can
//! show it under that field.

use crate::error::ApiError;
use serde_json::{json, Map, Value};

/// Required values present (and not empty when `notEmpty`), JSON types match, string patterns match.
/// Returns `invalid_schema` (422) with one `{path, message}` per problem.
pub fn validate_fields(schema: &Value, fields: &Map<String, Value>) -> Result<(), ApiError> {
    refuse(field_issues(schema, fields))
}

/// `invalid_schema` (422) carrying `issues`, or `Ok` when there are none.
pub fn refuse(issues: Vec<Value>) -> Result<(), ApiError> {
    if issues.is_empty() {
        Ok(())
    } else {
        Err(
            ApiError::badreq("Content does not match the collection schema")
                .with_status(422)
                .with_reason("invalid_schema")
                .with_details(Value::Array(issues)),
        )
    }
}

/// Every problem in `fields`, as `{path, message}`.
pub fn field_issues(schema: &Value, fields: &Map<String, Value>) -> Vec<Value> {
    let mut issues = Vec::new();
    check_object(schema, fields, &mut Vec::new(), &mut issues);
    issues
}

/// `issue` with `index` put in front of its path (an item of a list file).
pub fn prefix_path(mut issue: Value, index: usize) -> Value {
    if let Some(path) = issue.get_mut("path").and_then(Value::as_array_mut) {
        path.insert(0, Value::from(index));
    }
    issue
}

fn check_object(
    schema: &Value,
    map: &Map<String, Value>,
    path: &mut Vec<Value>,
    issues: &mut Vec<Value>,
) {
    let Some(properties) = schema.get("properties").and_then(Value::as_object) else {
        return;
    };
    for (name, desc) in properties {
        path.push(Value::String(name.clone()));
        check_value(desc, map.get(name), path, issues);
        path.pop();
    }
}

fn check_value(
    desc: &Value,
    value: Option<&Value>,
    path: &mut Vec<Value>,
    issues: &mut Vec<Value>,
) {
    let required = desc.get("required").and_then(Value::as_bool) != Some(false);
    let mut issue = |message: &str| {
        issues.push(json!({ "path": path.clone(), "message": message }));
    };
    let value = match value {
        None | Some(Value::Null) => {
            if required {
                issue("required");
            }
            return;
        }
        Some(value) => value,
    };
    if !type_ok(desc, value) {
        let expected = desc.get("type").and_then(Value::as_str).unwrap_or("value");
        issue(&format!("expected {expected}"));
        return;
    }
    match value {
        Value::String(text) if text.is_empty() && not_empty(desc) && text_type(desc) => {
            issue("required");
        }
        // An empty optional value is not checked against the pattern.
        Value::String(text) if text.is_empty() => {}
        Value::String(text) => {
            if let Some(message) = pattern_problem(desc, text) {
                issue(&message);
            }
        }
        Value::Object(map) => {
            if desc.get("type").and_then(Value::as_str) == Some("union") {
                if let Some(variant) = chosen_variant(desc, map) {
                    check_object(variant, map, path, issues);
                }
            } else {
                check_object(desc, map, path, issues);
            }
        }
        Value::Array(items) => {
            if let Some(message) = count_problem(desc, items.len()) {
                issue(&message);
            }
            if let Some(item_desc) = desc.get("items") {
                for (index, item) in items.iter().enumerate() {
                    path.push(Value::from(index));
                    check_value(item_desc, Some(item), path, issues);
                    path.pop();
                }
            }
        }
        _ => {}
    }
}

/// `required: true` declared in `orso.yml`: an empty value counts as missing (Pages CMS).
/// Fields required by default, or by an Astro schema, only need to be present.
fn not_empty(desc: &Value) -> bool {
    desc.get("required").and_then(Value::as_bool) != Some(false)
        && desc.get("notEmpty").and_then(Value::as_bool) == Some(true)
}

/// Types whose empty string means "not filled in".
fn text_type(desc: &Value) -> bool {
    matches!(
        desc.get("type").and_then(Value::as_str),
        Some(
            "string" | "date" | "image" | "enum" | "reference" | "code" | "uuid" | "file" | "color"
        )
    )
}

/// The author's message (or a default) when `text` fails the field's `pattern`.
fn pattern_problem(desc: &Value, text: &str) -> Option<String> {
    let pattern = desc.get("pattern").and_then(Value::as_str)?;
    match regex::Regex::new(pattern) {
        Ok(re) if !re.is_match(text) => Some(
            desc.get("patternMessage")
                .and_then(Value::as_str)
                .unwrap_or("does not match the pattern")
                .to_string(),
        ),
        Ok(_) => None,
        Err(_) => Some("pattern is not a valid regular expression".into()),
    }
}

/// A list shorter than `minItems` or longer than `maxItems`.
fn count_problem(desc: &Value, count: usize) -> Option<String> {
    let plural = |n: u64| if n == 1 { "item" } else { "items" };
    if let Some(min) = desc.get("minItems").and_then(Value::as_u64) {
        if (count as u64) < min {
            return Some(format!("add at least {min} {}", plural(min)));
        }
    }
    if let Some(max) = desc.get("maxItems").and_then(Value::as_u64) {
        if (count as u64) > max {
            return Some(format!("use at most {max} {}", plural(max)));
        }
    }
    None
}

/// The union variant whose discriminator literal matches the item's.
fn chosen_variant<'a>(desc: &'a Value, map: &Map<String, Value>) -> Option<&'a Value> {
    let discriminator = desc.get("discriminator").and_then(Value::as_str)?;
    let chosen = map.get(discriminator)?;
    desc.get("variants")?.as_array()?.iter().find(|variant| {
        variant
            .get("properties")
            .and_then(|p| p.get(discriminator))
            .and_then(|d| d.get("values"))
            .and_then(Value::as_array)
            .and_then(|values| values.first())
            == Some(chosen)
    })
}

fn type_ok(desc: &Value, value: &Value) -> bool {
    let Some(t) = desc.get("type").and_then(Value::as_str) else {
        return true;
    };
    match t {
        "string" | "date" | "image" | "literal" | "enum" | "reference" | "code" | "uuid"
        | "file" | "color" => value.is_string(),
        "number" => value.is_number(),
        "boolean" => value.is_boolean(),
        "array" => value.is_array(),
        "object" | "union" => value.is_object(),
        _ => true,
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn issues(schema: Value, fields: Value) -> Vec<Value> {
        field_issues(&schema, fields.as_object().unwrap())
    }

    fn product() -> Value {
        json!({
            "type": "object",
            "properties": {
                "sku": {
                    "type": "string",
                    "required": true,
                    "notEmpty": true,
                    "pattern": "^[A-Z]{2}-[0-9]{3}$",
                    "patternMessage": "Use two capitals, a dash and three digits"
                },
                "note": { "type": "string", "required": false, "pattern": "^x" },
                "seo": {
                    "type": "object",
                    "required": true,
                    "properties": {
                        "title": { "type": "string", "required": true, "notEmpty": true },
                        "slug": { "type": "string", "required": false, "pattern": "^[a-z-]+$" }
                    }
                },
                "faq": {
                    "type": "array",
                    "required": false,
                    "items": {
                        "type": "object",
                        "required": true,
                        "properties": { "question": { "type": "string", "required": true, "notEmpty": true } }
                    }
                },
                "blocks": {
                    "type": "array",
                    "required": false,
                    "items": {
                        "type": "union",
                        "required": true,
                        "discriminator": "type",
                        "variants": [{
                            "type": "object",
                            "properties": {
                                "type": { "type": "literal", "required": true, "values": ["hero"] },
                                "heading": { "type": "string", "required": true, "notEmpty": true }
                            }
                        }]
                    }
                }
            }
        })
    }

    #[test]
    fn valid_nested_content_passes() {
        let fields = json!({
            "sku": "AB-123",
            "seo": { "title": "Hi", "slug": "hi" },
            "faq": [{ "question": "Why?" }],
            "blocks": [{ "type": "hero", "heading": "Hello" }]
        });
        assert_eq!(issues(product(), fields), Vec::<Value>::new());
    }

    #[test]
    fn nested_required_empty_or_missing_is_reported_at_its_path() {
        let found = issues(
            product(),
            json!({ "sku": "AB-123", "seo": { "title": "" } }),
        );
        assert_eq!(
            found,
            vec![json!({ "path": ["seo", "title"], "message": "required" })]
        );
        let found = issues(product(), json!({ "sku": "AB-123", "seo": {} }));
        assert_eq!(
            found,
            vec![json!({ "path": ["seo", "title"], "message": "required" })]
        );
    }

    #[test]
    fn pattern_failure_uses_the_custom_message() {
        let found = issues(product(), json!({ "sku": "abc", "seo": { "title": "Hi" } }));
        assert_eq!(
            found,
            vec![
                json!({ "path": ["sku"], "message": "Use two capitals, a dash and three digits" })
            ]
        );
    }

    #[test]
    fn nested_pattern_is_checked_and_optional_empty_values_pass() {
        let found = issues(
            product(),
            json!({ "sku": "AB-123", "note": "", "seo": { "title": "Hi", "slug": "Not OK" } }),
        );
        assert_eq!(
            found,
            vec![json!({ "path": ["seo", "slug"], "message": "does not match the pattern" })]
        );
    }

    #[test]
    fn list_and_block_items_report_indexed_paths() {
        let found = issues(
            product(),
            json!({
                "sku": "AB-123",
                "seo": { "title": "Hi" },
                "faq": [{ "question": "Why?" }, { "question": "" }],
                "blocks": [{ "type": "hero", "heading": "" }]
            }),
        );
        assert_eq!(
            found,
            vec![
                json!({ "path": ["faq", 1, "question"], "message": "required" }),
                json!({ "path": ["blocks", 0, "heading"], "message": "required" }),
            ]
        );
    }

    #[test]
    fn a_field_required_by_default_may_be_empty_but_not_missing() {
        let schema = json!({
            "type": "object",
            "properties": { "summary": { "type": "string", "required": true } }
        });
        assert_eq!(
            issues(schema.clone(), json!({ "summary": "" })),
            Vec::<Value>::new()
        );
        assert_eq!(
            issues(schema, json!({})),
            vec![json!({ "path": ["summary"], "message": "required" })]
        );
    }

    #[test]
    fn list_limits_are_checked_on_save() {
        let schema = json!({
            "type": "object",
            "properties": {
                "faq": { "type": "array", "required": true, "minItems": 1, "maxItems": 2,
                    "items": { "type": "string", "required": true } }
            }
        });
        assert_eq!(
            issues(schema.clone(), json!({ "faq": [] })),
            vec![json!({ "path": ["faq"], "message": "add at least 1 item" })]
        );
        assert_eq!(
            issues(schema.clone(), json!({ "faq": ["a", "b", "c"] })),
            vec![json!({ "path": ["faq"], "message": "use at most 2 items" })]
        );
        assert_eq!(issues(schema, json!({ "faq": ["a"] })), Vec::<Value>::new());
        let three = json!({ "type": "object", "properties": {
            "faq": { "type": "array", "required": true, "minItems": 3, "items": { "type": "string" } } } });
        assert_eq!(
            issues(three, json!({ "faq": ["a"] })),
            vec![json!({ "path": ["faq"], "message": "add at least 3 items" })]
        );
    }

    #[test]
    fn validate_fields_refuses_with_invalid_schema_details() {
        let fields = json!({ "sku": "abc", "seo": { "title": "" } });
        let err = validate_fields(&product(), fields.as_object().unwrap()).unwrap_err();
        assert_eq!(err.reason, Some("invalid_schema"));
        assert_eq!(
            err.details.as_ref().and_then(Value::as_array).map(Vec::len),
            Some(2)
        );
    }
}
