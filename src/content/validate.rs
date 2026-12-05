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

fn is_readonly(desc: &Value) -> bool {
    desc.get("readonly").and_then(Value::as_bool) == Some(true)
}

/// The union variant `value` is an instance of, picked by its discriminator.
fn variant_of<'a>(desc: &'a Value, value: Option<&Value>) -> Option<&'a Value> {
    let key = desc.get("discriminator")?.as_str()?;
    let tag = value?.get(key)?;
    desc.get("variants")?.as_array()?.iter().find(|v| {
        v["properties"][key]["values"]
            .as_array()
            .is_some_and(|values| values.contains(tag))
    })
}

fn readonly_changes(
    desc: &Value,
    old: Option<&Value>,
    new: Option<&Value>,
    path: &mut Vec<String>,
    changed: &mut Vec<Vec<String>>,
) {
    if is_readonly(desc) {
        if old != new {
            changed.push(path.clone());
        }
        return;
    }
    for (name, child) in desc
        .get("properties")
        .and_then(Value::as_object)
        .into_iter()
        .flatten()
    {
        path.push(name.clone());
        readonly_changes(child, field(old, name), field(new, name), path, changed);
        path.pop();
    }
    // A union item is checked against its own variant. Switching variant drops the old
    // variant's fields, so it is refused while any of its read-only fields holds a value.
    if let Some(before) = variant_of(desc, old) {
        match variant_of(desc, new) {
            Some(after) if std::ptr::eq(before, after) => {
                readonly_changes(before, old, new, path, changed)
            }
            _ => held_readonly(before, old, path, changed),
        }
    }
    // Items are matched by position: an item can't be removed or moved while it holds a
    // read-only value, and items added at the end carry no earlier value.
    if let (Some(items), Some(Value::Array(before))) = (desc.get("items"), old) {
        // A list dropped or replaced by something else removes every item.
        let after = match new {
            Some(Value::Array(after)) => after.as_slice(),
            _ => &[],
        };
        for (index, a) in before.iter().enumerate() {
            path.push(index.to_string());
            match after.get(index) {
                Some(b) => readonly_changes(items, Some(a), Some(b), path, changed),
                None => held_readonly(items, Some(a), path, changed),
            }
            path.pop();
        }
    }
}

/// Whether a read-only value is set: absent, null, `""`, `[]` and `{}` hold nothing.
fn holds_value(value: Option<&Value>) -> bool {
    match value {
        None | Some(Value::Null) => false,
        Some(Value::String(s)) => !s.is_empty(),
        Some(Value::Array(a)) => !a.is_empty(),
        Some(Value::Object(o)) => !o.is_empty(),
        Some(_) => true,
    }
}

/// Collects the read-only fields of `value` that hold a value, for a value being removed.
fn held_readonly(
    desc: &Value,
    value: Option<&Value>,
    path: &mut Vec<String>,
    changed: &mut Vec<Vec<String>>,
) {
    if is_readonly(desc) {
        if holds_value(value) {
            changed.push(path.clone());
        }
        return;
    }
    for (name, child) in desc
        .get("properties")
        .and_then(Value::as_object)
        .into_iter()
        .flatten()
    {
        path.push(name.clone());
        held_readonly(child, field(value, name), path, changed);
        path.pop();
    }
    if let Some(variant) = variant_of(desc, value) {
        held_readonly(variant, value, path, changed);
    }
    if let (Some(items), Some(Value::Array(list))) = (desc.get("items"), value) {
        for (index, item) in list.iter().enumerate() {
            path.push(index.to_string());
            held_readonly(items, Some(item), path, changed);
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
            }}},
            "tags": { "type": "array", "readonly": true, "items": { "type": "string" } }
        }})
    }

    fn old() -> Value {
        json!({ "title": "A", "date": "2026-01-01", "seo": { "canonical": "c", "summary": "s" },
            "meta": { "id": "1" }, "links": [{ "url": "u", "label": "l" }], "tags": ["a"] })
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
        let err = check_readonly(&schema(), &old(), &new).unwrap_err();
        assert_eq!(err.message, "date is read-only");
        let mut before = old();
        before.as_object_mut().unwrap().remove("date");
        let err = check_readonly(&schema(), &before, &old()).unwrap_err();
        assert_eq!(err.message, "date is read-only");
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
            { "type": "object", "properties": { "type": { "type": "literal", "values": ["hero"] }, "id": { "type": "string", "readonly": true } } },
            { "type": "object", "properties": { "type": { "type": "literal", "values": ["copy"] }, "text": { "type": "string" } } }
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

    #[test]
    fn readonly_changes_are_named_together() {
        let mut new = old();
        new["date"] = json!("2027-01-01");
        new["seo"]["canonical"] = json!("d");
        let err = check_readonly(&schema(), &old(), &new).unwrap_err();
        assert_eq!(err.message, "date, seo.canonical are read-only");
        assert_eq!(err.details.unwrap()[1]["path"], json!(["seo", "canonical"]));
    }

    #[test]
    fn readonly_list_refuses_added_and_removed_items() {
        let mut new = old();
        new["tags"] = json!(["a", "b"]);
        let err = check_readonly(&schema(), &old(), &new).unwrap_err();
        assert_eq!(err.message, "tags is read-only");
        new["tags"] = json!([]);
        let err = check_readonly(&schema(), &old(), &new).unwrap_err();
        assert_eq!(err.message, "tags is read-only");
    }

    fn two_links() -> Value {
        let mut v = old();
        v["links"] = json!([{ "url": "u0", "label": "a" }, { "url": "u1", "label": "b" }]);
        v
    }

    #[test]
    fn readonly_list_item_holding_a_value_cannot_be_removed() {
        let mut new = two_links();
        new["links"].as_array_mut().unwrap().remove(1);
        let err = check_readonly(&schema(), &two_links(), &new).unwrap_err();
        assert_eq!(err.message, "links.1.url is read-only");
        // Removing the first item shifts the second into its place.
        let mut new = two_links();
        new["links"].as_array_mut().unwrap().remove(0);
        let err = check_readonly(&schema(), &two_links(), &new).unwrap_err();
        assert_eq!(err.message, "links.0.url, links.1.url are read-only");
    }

    #[test]
    fn readonly_list_items_cannot_be_reordered() {
        let mut new = two_links();
        new["links"].as_array_mut().unwrap().swap(0, 1);
        let err = check_readonly(&schema(), &two_links(), &new).unwrap_err();
        assert_eq!(err.message, "links.0.url, links.1.url are read-only");
    }

    #[test]
    fn readonly_list_item_with_no_value_can_be_removed() {
        let mut before = two_links();
        before["links"][1] = json!({ "url": "", "label": "b" });
        let mut new = before.clone();
        new["links"].as_array_mut().unwrap().remove(1);
        assert!(check_readonly(&schema(), &before, &new).is_ok());
        before["links"][1] = json!({ "label": "b" });
        assert!(check_readonly(&schema(), &before, &new).is_ok());
    }

    #[test]
    fn readonly_values_in_a_dropped_or_replaced_list_are_a_change() {
        let mut new = two_links();
        new.as_object_mut().unwrap().remove("links");
        let err = check_readonly(&schema(), &two_links(), &new).unwrap_err();
        assert_eq!(err.message, "links.0.url, links.1.url are read-only");
        new["links"] = json!(null);
        assert!(check_readonly(&schema(), &two_links(), &new).is_err());
        new["links"] = json!("x");
        assert!(check_readonly(&schema(), &two_links(), &new).is_err());
        // A list with nothing read-only in it may still be dropped.
        let mut empty = two_links();
        empty["links"] = json!([{ "url": "", "label": "a" }]);
        let mut gone = empty.clone();
        gone.as_object_mut().unwrap().remove("links");
        assert!(check_readonly(&schema(), &empty, &gone).is_ok());
    }

    fn blocks_schema() -> Value {
        json!({ "type": "object", "properties": { "blocks": { "type": "array",
        "items": { "type": "union", "discriminator": "type", "variants": [
            { "type": "object", "properties": { "type": { "type": "literal", "values": ["hero"] },
                "title": { "type": "string", "readonly": true } } },
            { "type": "object", "properties": { "type": { "type": "literal", "values": ["copy"] },
                "title": { "type": "string" } } }
        ]}}}})
    }

    #[test]
    fn readonly_union_uses_the_variant_of_each_item() {
        let old = json!({ "blocks": [{ "type": "hero", "title": "a" }, { "type": "copy", "title": "x" }] });
        // `title` is only read-only on hero blocks.
        let mut new = old.clone();
        new["blocks"][1]["title"] = json!("y");
        assert!(check_readonly(&blocks_schema(), &old, &new).is_ok());
        new["blocks"][0]["title"] = json!("b");
        let err = check_readonly(&blocks_schema(), &old, &new).unwrap_err();
        assert_eq!(err.message, "blocks.0.title is read-only");
    }

    #[test]
    fn readonly_union_item_holding_a_value_cannot_switch_variant() {
        let old = json!({ "blocks": [{ "type": "hero", "title": "a" }] });
        let new = json!({ "blocks": [{ "type": "copy", "title": "a" }] });
        let err = check_readonly(&blocks_schema(), &old, &new).unwrap_err();
        assert_eq!(err.message, "blocks.0.title is read-only");
        let empty = json!({ "blocks": [{ "type": "hero", "title": "" }] });
        assert!(check_readonly(&blocks_schema(), &empty, &new).is_ok());
    }
}
