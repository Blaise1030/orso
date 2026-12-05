//! Light field validation against a FieldDescriptor tree (from `orso.json` or the manifest).

use crate::error::ApiError;
use serde_json::{json, Map, Value};

/// Required keys present; basic JSON type checks. Returns `invalid_schema` on failure.
pub fn validate_fields(schema: &Value, fields: &Map<String, Value>) -> Result<(), ApiError> {
    let mut issues = Vec::new();
    let Some(properties) = schema.get("properties").and_then(Value::as_object) else {
        return Ok(());
    };
    for (name, desc) in properties {
        let required = desc.get("required").and_then(Value::as_bool) != Some(false);
        match fields.get(name) {
            None if required => {
                issues.push(json!({ "path": [name], "message": "required" }));
            }
            Some(value) if !type_ok(desc, value) => {
                issues.push(json!({
                    "path": [name],
                    "message": format!("expected {}", desc.get("type").and_then(Value::as_str).unwrap_or("value"))
                }));
            }
            Some(Value::String(text)) => {
                if let Some(pattern) = desc.get("pattern").and_then(Value::as_str) {
                    match regex::Regex::new(pattern) {
                        Ok(re) if !re.is_match(text) => {
                            let message = desc
                                .get("patternMessage")
                                .and_then(Value::as_str)
                                .unwrap_or("does not match the pattern");
                            issues.push(json!({ "path": [name], "message": message }));
                        }
                        Err(_) => issues.push(json!({
                            "path": [name],
                            "message": "pattern is not a valid regular expression"
                        })),
                        _ => {}
                    }
                }
            }
            _ => {}
        }
    }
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

/// Refuses a save that changes a `readonly` field: `new` is compared with `old`, the entry as it
/// is on disk. A read-only object, list or union makes everything inside it read-only too.
pub fn check_readonly(schema: &Value, old: &Value, new: &Value) -> Result<(), ApiError> {
    let mut changed = Vec::new();
    readonly_changes(schema, Some(old), Some(new), &mut Vec::new(), &mut changed);
    if changed.is_empty() {
        return Ok(());
    }
    let names: Vec<String> = changed.iter().map(|p| p.join(".")).collect();
    let verb = if names.len() == 1 { "is" } else { "are" };
    let issues = changed
        .iter()
        .map(|p| json!({ "path": p, "message": "read-only" }))
        .collect();
    Err(
        ApiError::badreq(format!("{} {verb} read-only", names.join(", ")))
            .with_reason("read_only")
            .with_details(Value::Array(issues)),
    )
}

fn field<'a>(value: Option<&'a Value>, name: &str) -> Option<&'a Value> {
    value.and_then(Value::as_object).and_then(|m| m.get(name))
}

fn readonly_changes(
    desc: &Value,
    old: Option<&Value>,
    new: Option<&Value>,
    path: &mut Vec<String>,
    changed: &mut Vec<Vec<String>>,
) {
    if desc.get("readonly").and_then(Value::as_bool) == Some(true) {
        if old != new {
            changed.push(path.clone());
        }
        return;
    }
    // Object fields, and the fields of every union variant (a variant's own fields only appear
    // in values of that variant, so the others compare as absent on both sides).
    let mut properties: Vec<&Map<String, Value>> = Vec::new();
    if let Some(props) = desc.get("properties").and_then(Value::as_object) {
        properties.push(props);
    }
    for variant in desc
        .get("variants")
        .and_then(Value::as_array)
        .into_iter()
        .flatten()
    {
        if let Some(props) = variant.get("properties").and_then(Value::as_object) {
            properties.push(props);
        }
    }
    for props in properties {
        for (name, child) in props {
            path.push(name.clone());
            readonly_changes(child, field(old, name), field(new, name), path, changed);
            path.pop();
        }
    }
    // List items present on both sides; added and removed items carry no earlier value.
    if let (Some(items), Some(Value::Array(before)), Some(Value::Array(after))) =
        (desc.get("items"), old, new)
    {
        for (index, (a, b)) in before.iter().zip(after).enumerate() {
            path.push(index.to_string());
            readonly_changes(items, Some(a), Some(b), path, changed);
            path.pop();
        }
    }
}

fn type_ok(desc: &Value, value: &Value) -> bool {
    let Some(t) = desc.get("type").and_then(Value::as_str) else {
        return true;
    };
    match t {
        "string" | "date" | "image" | "literal" | "enum" | "reference" | "code" | "uuid"
        | "file" => value.is_string(),
        "number" => value.is_number(),
        "boolean" => value.is_boolean(),
        "array" => value.is_array(),
        "object" => value.is_object(),
        "union" | "unsupported" => true,
        _ => true,
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn schema() -> Value {
        json!({ "type": "object", "properties": {
            "title": { "type": "string" },
            "date": { "type": "date", "readonly": true },
            "seo": { "type": "object", "properties": {
                "canonical": { "type": "string", "readonly": true },
                "summary": { "type": "string" }
            }},
            "meta": { "type": "object", "readonly": true, "properties": {
                "id": { "type": "string" }
            }},
            "links": { "type": "array", "items": { "type": "object", "properties": {
                "url": { "type": "string", "readonly": true },
                "label": { "type": "string" }
            }}}
        }})
    }

    fn old() -> Value {
        json!({ "title": "A", "date": "2026-01-01", "seo": { "canonical": "c", "summary": "s" },
            "meta": { "id": "1" }, "links": [{ "url": "u", "label": "l" }] })
    }

    #[test]
    fn readonly_unchanged_values_pass() {
        let mut new = old();
        new["title"] = json!("B");
        new["seo"]["summary"] = json!("t");
        new["links"][0]["label"] = json!("m");
        assert!(check_readonly(&schema(), &old(), &new).is_ok());
    }

    #[test]
    fn readonly_top_level_change_is_refused_with_its_name() {
        let mut new = old();
        new["date"] = json!("2027-01-01");
        let err = check_readonly(&schema(), &old(), &new).unwrap_err();
        assert_eq!(err.reason, Some("read_only"));
        assert_eq!(err.message, "date is read-only");
    }

    #[test]
    fn readonly_removed_or_added_value_is_a_change() {
        let mut new = old();
        new.as_object_mut().unwrap().remove("date");
        assert!(check_readonly(&schema(), &old(), &new).is_err());
        let mut before = old();
        before.as_object_mut().unwrap().remove("date");
        assert!(check_readonly(&schema(), &before, &old()).is_err());
    }

    #[test]
    fn readonly_nested_field_is_checked_at_its_path() {
        let mut new = old();
        new["seo"]["canonical"] = json!("d");
        let err = check_readonly(&schema(), &old(), &new).unwrap_err();
        assert_eq!(err.message, "seo.canonical is read-only");
    }

    #[test]
    fn readonly_is_inherited_by_fields_of_a_readonly_object() {
        let mut new = old();
        new["meta"]["id"] = json!("2");
        let err = check_readonly(&schema(), &old(), &new).unwrap_err();
        assert_eq!(err.message, "meta is read-only");
    }

    #[test]
    fn readonly_field_in_list_items_is_checked_per_item() {
        let mut new = old();
        new["links"][0]["url"] = json!("v");
        let err = check_readonly(&schema(), &old(), &new).unwrap_err();
        assert_eq!(err.message, "links.0.url is read-only");
        // A new item may set its own value.
        let mut added = old();
        added["links"]
            .as_array_mut()
            .unwrap()
            .push(json!({ "url": "w", "label": "x" }));
        assert!(check_readonly(&schema(), &old(), &added).is_ok());
    }

    #[test]
    fn readonly_field_of_a_union_variant_is_checked() {
        let schema = json!({ "type": "object", "properties": { "blocks": { "type": "array",
        "items": { "type": "union", "discriminator": "type", "variants": [
            { "type": "object", "properties": { "type": { "type": "literal" }, "id": { "type": "string", "readonly": true } } },
            { "type": "object", "properties": { "type": { "type": "literal" }, "text": { "type": "string" } } }
        ]}}}});
        let old =
            json!({ "blocks": [{ "type": "hero", "id": "a" }, { "type": "copy", "text": "x" }] });
        let mut new = old.clone();
        new["blocks"][1]["text"] = json!("y");
        assert!(check_readonly(&schema, &old, &new).is_ok());
        new["blocks"][0]["id"] = json!("b");
        let err = check_readonly(&schema, &old, &new).unwrap_err();
        assert_eq!(err.message, "blocks.0.id is read-only");
    }
}
