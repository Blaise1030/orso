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
    // Localized fields store `{en: …, fr: …}`; check each language against the inner type.
    if super::shape::is_localized(desc) {
        let value = match value {
            None | Some(Value::Null) => {
                if required {
                    issue("required");
                }
                return;
            }
            Some(value) => value,
        };
        let Some(map) = value.as_object() else {
            issue("expected object");
            return;
        };
        let mut inner = desc.clone();
        if let Some(obj) = inner.as_object_mut() {
            obj.remove("localized");
        }
        for (locale, slot) in map {
            path.push(Value::String(locale.clone()));
            check_value(&inner, Some(slot), path, issues);
            path.pop();
        }
        return;
    }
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
