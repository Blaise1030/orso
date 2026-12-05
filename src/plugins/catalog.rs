//! Catalog wire types, signature check and entry filtering. Pure: no I/O.

use base64::{engine::general_purpose::STANDARD, Engine};
use ed25519_dalek::{Signature, VerifyingKey};
use serde::{Deserialize, Serialize};

#[derive(Serialize, Deserialize, Clone, Debug, PartialEq)]
#[serde(rename_all = "lowercase")]
pub enum Category {
    Email,
    Hosting,
    Analytics,
    Design,
}

#[derive(Serialize, Deserialize, Clone, Debug, PartialEq)]
pub struct EnvVar {
    pub name: String,
    pub label: String,
    pub secret: bool,
}

#[derive(Serialize, Deserialize, Clone, Debug, PartialEq)]
#[serde(tag = "transport", rename_all = "lowercase")]
pub enum McpSpec {
    Stdio { package: String, env: Vec<EnvVar> },
    Http { url: String, env: Vec<EnvVar> },
}

#[derive(Serialize, Deserialize, Clone, Debug, PartialEq)]
pub struct Partner {
    pub referral_url: Option<String>,
    pub disclosure: String,
}

#[derive(Serialize, Deserialize, Clone, Debug, PartialEq)]
pub struct SkillRef {
    pub url: String,
    pub sha256: String,
}

#[derive(Serialize, Deserialize, Clone, Debug, PartialEq)]
pub struct CatalogEntry {
    pub id: String,
    pub name: String,
    pub category: Category,
    pub summary: String,
    pub when_to_suggest: String,
    pub logo: String,
    pub partner: Option<Partner>,
    pub skill: SkillRef,
    pub mcp: Option<McpSpec>,
    pub min_app_version: String,
}

/// Raw 32-byte ed25519 public key as base64. `None` for anything else (including the placeholder).
pub fn decode_public_key(b64: &str) -> Option<VerifyingKey> {
    let bytes = STANDARD.decode(b64.trim()).ok()?;
    let arr: [u8; 32] = bytes.try_into().ok()?;
    VerifyingKey::from_bytes(&arr).ok()
}

/// The catalog key compiled into the app; `None` while the file holds the placeholder.
pub fn compiled_public_key() -> Option<VerifyingKey> {
    decode_public_key(include_str!(
        "../../services/plugins-api/catalog-public-key.txt"
    ))
}

/// Verify a base64 ed25519 signature over the exact body bytes. Malformed input is `false`.
pub fn verify(body: &[u8], sig_b64: &str, key: &VerifyingKey) -> bool {
    let Ok(bytes) = STANDARD.decode(sig_b64.trim()) else {
        return false;
    };
    let Ok(sig) = Signature::from_slice(&bytes) else {
        return false;
    };
    key.verify_strict(body, &sig).is_ok()
}

/// `^[a-z0-9-]{1,40}$`
pub fn valid_id(id: &str) -> bool {
    (1..=40).contains(&id.len())
        && id
            .bytes()
            .all(|b| b.is_ascii_lowercase() || b.is_ascii_digit() || b == b'-')
}

/// Parse a catalog document, keeping the entries this app can show, in catalog order.
/// Entries that are unknown, malformed, badly named or need a newer app are skipped.
pub fn parse_entries(body: &str, app_version: &str) -> Result<Vec<CatalogEntry>, String> {
    let doc: serde_json::Value =
        serde_json::from_str(body).map_err(|e| format!("invalid catalog JSON: {e}"))?;
    if doc.get("schema").and_then(|s| s.as_u64()) != Some(1) {
        return Err("unsupported catalog schema".into());
    }
    let entries = doc
        .get("entries")
        .and_then(|e| e.as_array())
        .ok_or_else(|| "catalog entries is not an array".to_string())?;
    let app = semver::Version::parse(app_version).ok();
    Ok(entries
        .iter()
        .filter_map(|v| serde_json::from_value::<CatalogEntry>(v.clone()).ok())
        .filter(|e| valid_id(&e.id))
        .filter(
            |e| match (semver::Version::parse(&e.min_app_version), &app) {
                (Ok(min), Some(app)) => min <= *app,
                _ => false,
            },
        )
        .collect())
}

#[cfg(test)]
mod tests {
    use super::*;
    use ed25519_dalek::{Signer, SigningKey};
    use serde_json::{json, Value};

    const TEST_PUBLIC_KEY: &str =
        include_str!("../../services/plugins-api/test/fixtures/test-public-key.txt");

    fn signing_key(seed: u8) -> SigningKey {
        SigningKey::from_bytes(&[seed; 32])
    }

    fn sign(key: &SigningKey, body: &[u8]) -> String {
        STANDARD.encode(key.sign(body).to_bytes())
    }

    fn entry(id: &str) -> Value {
        json!({
            "id": id, "name": "N", "category": "email", "summary": "s",
            "when_to_suggest": "w", "logo": "l.svg",
            "partner": { "referral_url": "https://x.test", "disclosure": "d" },
            "skill": { "url": "https://x.test/s.md", "sha256": "ab" },
            "mcp": { "transport": "stdio", "package": "pkg", "env": [] },
            "min_app_version": "0.1.0"
        })
    }

    fn doc(entries: Vec<Value>) -> String {
        json!({ "schema": 1, "generated_at": "now", "entries": entries }).to_string()
    }

    fn ids(body: &str) -> Vec<String> {
        parse_entries(body, "0.1.20")
            .unwrap()
            .into_iter()
            .map(|e| e.id)
            .collect()
    }

    #[test]
    fn decode_public_key_cases() {
        assert!(decode_public_key("REPLACE_WITH_PRODUCTION_PUBLIC_KEY").is_none());
        assert!(decode_public_key("").is_none());
        assert!(decode_public_key(&STANDARD.encode([1u8; 31])).is_none());
        assert!(decode_public_key(TEST_PUBLIC_KEY).is_some());
    }

    #[test]
    fn compiled_key_is_still_the_placeholder() {
        // Pins today's placeholder. This test changes when the real production key lands.
        assert!(compiled_public_key().is_none());
    }

    #[test]
    fn verify_cases() {
        let key = signing_key(7);
        let vk = key.verifying_key();
        let body = b"{\"schema\":1}".to_vec();
        let sig = sign(&key, &body);
        assert!(verify(&body, &sig, &vk));
        let mut flipped = body.clone();
        flipped[0] ^= 1;
        assert!(!verify(&flipped, &sig, &vk));
        assert!(!verify(&body, "!!", &vk));
        assert!(!verify(&body, &sign(&signing_key(8), &body), &vk));
    }

    #[test]
    fn valid_id_cases() {
        assert!(valid_id("resend"));
        assert!(valid_id("a-1"));
        assert!(!valid_id("Bad!"));
        assert!(!valid_id(""));
        assert!(!valid_id(&"a".repeat(41)));
        assert!(valid_id(&"a".repeat(40)));
    }

    #[test]
    fn parses_two_entries_in_order() {
        assert_eq!(ids(&doc(vec![entry("one"), entry("two")])), ["one", "two"]);
    }

    #[test]
    fn rejects_bad_documents() {
        assert!(parse_entries(&json!({"schema": 2, "entries": []}).to_string(), "0.1.20").is_err());
        assert!(parse_entries(&json!({"schema": 1, "entries": {}}).to_string(), "0.1.20").is_err());
        assert!(parse_entries("not json", "0.1.20").is_err());
    }

    #[test]
    fn unknown_category_skips_only_that_entry() {
        let mut bad = entry("two");
        bad["category"] = json!("payments");
        assert_eq!(
            ids(&doc(vec![entry("one"), bad, entry("three")])),
            ["one", "three"]
        );
    }

    #[test]
    fn skips_missing_field_transport_and_bad_id() {
        let mut no_summary = entry("a");
        no_summary.as_object_mut().unwrap().remove("summary");
        let mut sse = entry("b");
        sse["mcp"]["transport"] = json!("sse");
        assert!(ids(&doc(vec![no_summary, sse, entry("Bad!")])).is_empty());
    }

    #[test]
    fn min_app_version_gates_entries() {
        let with = |v: &str| {
            let mut e = entry("x");
            e["min_app_version"] = json!(v);
            ids(&doc(vec![e]))
        };
        assert!(with("99.0.0").is_empty());
        assert_eq!(with("0.1.20"), ["x"]);
        assert!(with("1.2").is_empty());
    }

    #[test]
    fn partner_may_be_null_or_empty() {
        let mut none = entry("a");
        none["partner"] = Value::Null;
        let mut empty = entry("b");
        empty["partner"] = json!({ "referral_url": null, "disclosure": "" });
        let got = parse_entries(&doc(vec![none, empty]), "0.1.20").unwrap();
        assert_eq!(got.len(), 2);
        assert!(got[0].partner.is_none());
    }
}
