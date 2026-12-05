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
