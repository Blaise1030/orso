//! File-type categories and upload naming for media libraries (Pages CMS parity).
//!
//! `categories` expand to the extension table below; an explicit `extensions` list overrides
//! them. When neither is set, a library accepts images only (orso's existing Media behaviour).

use crate::error::ApiError;
use serde::{Deserialize, Serialize};
use sha2::{Digest, Sha256};

/// Pages CMS category → extensions (from pagescms `src/lib/file-types.ts`).
pub const EXTENSION_CATEGORIES: &[(&str, &[&str])] = &[
    (
        "image",
        &[
            "jpg", "jpeg", "apng", "png", "gif", "svg", "ico", "avif", "bmp", "tif", "tiff", "webp",
        ],
    ),
    (
        "document",
        &[
            "pdf", "doc", "docx", "ppt", "pptx", "vxls", "xlsx", "txt", "rtf",
        ],
    ),
    (
        "video",
        &[
            "mp4", "avi", "mov", "wmv", "flv", "mpeg", "webm", "ogv", "ts", "3gp", "3g2",
        ],
    ),
    (
        "audio",
        &[
            "mp3", "wav", "aac", "ogg", "flac", "weba", "oga", "opus", "mid", "midi", "3gp", "3g2",
        ],
    ),
    (
        "compressed",
        &["zip", "rar", "7z", "tar", "gz", "tgz", "bz", "bz2"],
    ),
    (
        "code",
        &[
            "js", "jsx", "ts", "tsx", "html", "css", "scss", "json", "xml", "yaml", "yml", "md",
            "py", "rb", "php", "java", "c", "cpp", "h", "cs", "go", "rs", "sql",
        ],
    ),
    ("font", &["ttf", "otf", "woff", "woff2", "eot"]),
    ("spreadsheet", &["csv", "tsv", "ods"]),
];

/// Known category names.
pub fn category_names() -> impl Iterator<Item = &'static str> {
    EXTENSION_CATEGORIES.iter().map(|(name, _)| *name)
}

/// Extensions for one category, or `None` when the name is unknown.
pub fn category_extensions(category: &str) -> Option<&'static [&'static str]> {
    EXTENSION_CATEGORIES
        .iter()
        .find(|(name, _)| *name == category)
        .map(|(_, exts)| *exts)
}

/// Union of every listed category's extensions, lowercased and sorted unique.
pub fn extensions_for_categories(categories: &[String]) -> Result<Vec<String>, String> {
    let mut out = Vec::new();
    for category in categories {
        let Some(exts) = category_extensions(category) else {
            return Err(format!(
                "unknown media category {category:?}; use image, document, video, audio, compressed, code, font, or spreadsheet"
            ));
        };
        for ext in exts {
            let e = (*ext).to_string();
            if !out.contains(&e) {
                out.push(e);
            }
        }
    }
    out.sort();
    Ok(out)
}

/// How uploads are named in a media library.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Default)]
pub enum MediaRename {
    /// Keep the client's file name (Pages CMS default when `media` is set).
    #[default]
    Keep,
    /// URL-safe slug of the stem (`true` or `"safe"`).
    Safe,
    /// Random hex stem; extension kept.
    Random,
}

impl Serialize for MediaRename {
    fn serialize<S: serde::Serializer>(&self, s: S) -> Result<S::Ok, S::Error> {
        match self {
            Self::Keep => s.serialize_bool(false),
            Self::Safe => s.serialize_str("safe"),
            Self::Random => s.serialize_str("random"),
        }
    }
}

impl<'de> Deserialize<'de> for MediaRename {
    fn deserialize<D: serde::Deserializer<'de>>(d: D) -> Result<Self, D::Error> {
        struct V;
        impl<'de> serde::de::Visitor<'de> for V {
            type Value = MediaRename;
            fn expecting(&self, f: &mut std::fmt::Formatter) -> std::fmt::Result {
                f.write_str("false, true, \"safe\", or \"random\"")
            }
            fn visit_bool<E: serde::de::Error>(self, v: bool) -> Result<MediaRename, E> {
                Ok(if v {
                    MediaRename::Safe
                } else {
                    MediaRename::Keep
                })
            }
            fn visit_str<E: serde::de::Error>(self, v: &str) -> Result<MediaRename, E> {
                match v {
                    "safe" => Ok(MediaRename::Safe),
                    "random" => Ok(MediaRename::Random),
                    other => Err(E::custom(format!(
                        "rename must be false, true, \"safe\", or \"random\", not {other:?}"
                    ))),
                }
            }
        }
        d.deserialize_any(V)
    }
}

impl MediaRename {
    /// Parse from a JSON value used in `orso.yml`.
    pub fn from_value(value: &serde_json::Value) -> Result<Self, String> {
        match value {
            serde_json::Value::Bool(false) | serde_json::Value::Null => Ok(Self::Keep),
            serde_json::Value::Bool(true) => Ok(Self::Safe),
            serde_json::Value::String(s) if s == "safe" => Ok(Self::Safe),
            serde_json::Value::String(s) if s == "random" => Ok(Self::Random),
            serde_json::Value::String(s) if s == "false" => Ok(Self::Keep),
            other => Err(format!(
                "rename must be false, true, \"safe\", or \"random\", not {other}"
            )),
        }
    }
}

/// Apply `rename` to a client's file name (folder parts already stripped).
/// `seed` makes `random` stable for the same upload (client id or bytes hash).
pub fn rename_filename(filename: &str, rename: MediaRename, seed: &str) -> String {
    let base = filename.rsplit(['/', '\\']).next().unwrap_or(filename);
    let base: String = base.chars().filter(|c| !c.is_control()).collect();
    let base = base.trim().trim_start_matches('.').trim();
    let (stem, ext) = match base.rsplit_once('.') {
        Some((stem, ext))
            if !stem.trim().is_empty()
                && (1..=8).contains(&ext.len())
                && ext.chars().all(|c| c.is_ascii_alphanumeric()) =>
        {
            (
                stem.trim().to_string(),
                format!(".{}", ext.to_ascii_lowercase()),
            )
        }
        _ => (base.to_string(), String::new()),
    };
    match rename {
        MediaRename::Keep => {
            let stem = if stem.is_empty() { "file" } else { &stem };
            format!("{stem}{}", if ext.is_empty() { ".bin" } else { &ext })
        }
        MediaRename::Safe => {
            let safe = slug_stem(&stem);
            format!("{safe}{ext}")
        }
        MediaRename::Random => {
            let mut hasher = Sha256::new();
            hasher.update(seed.as_bytes());
            hasher.update(b"\0");
            hasher.update(filename.as_bytes());
            let digest = hasher.finalize();
            let hex: String = digest.iter().take(12).map(|b| format!("{b:02x}")).collect();
            format!("{hex}{ext}")
        }
    }
}

fn slug_stem(stem: &str) -> String {
    let mut slug = String::new();
    for c in stem.chars() {
        if c.is_ascii_alphanumeric() {
            slug.push(c.to_ascii_lowercase());
        } else if !slug.ends_with('-') {
            slug.push('-');
        }
    }
    let slug = slug.trim_matches('-').chars().take(120).collect::<String>();
    if slug.is_empty() {
        "file".into()
    } else {
        slug
    }
}

/// The file's extension from its name, lowercased, or `""`.
pub fn file_extension(filename: &str) -> String {
    let base = filename.rsplit(['/', '\\']).next().unwrap_or(filename);
    match base.rsplit_once('.') {
        Some((stem, ext))
            if !stem.is_empty()
                && !stem.starts_with('.')
                && (1..=8).contains(&ext.len())
                && ext.chars().all(|c| c.is_ascii_alphanumeric()) =>
        {
            ext.to_ascii_lowercase()
        }
        _ => String::new(),
    }
}

/// Allowed extensions for a library: explicit `extensions`, else categories, else images only.
pub fn allowed_extensions(
    categories: &[String],
    extensions: Option<&[String]>,
) -> Result<Vec<String>, String> {
    if let Some(exts) = extensions {
        let mut out: Vec<String> = exts
            .iter()
            .map(|e| e.trim_start_matches('.').to_ascii_lowercase())
            .filter(|e| !e.is_empty())
            .collect();
        out.sort();
        out.dedup();
        return Ok(out);
    }
    if !categories.is_empty() {
        return extensions_for_categories(categories);
    }
    Ok(category_extensions("image")
        .unwrap()
        .iter()
        .map(|e| (*e).to_string())
        .collect())
}

/// Whether `filename`'s extension is in `allowed` (case-insensitive).
pub fn extension_allowed(filename: &str, allowed: &[String]) -> bool {
    let ext = file_extension(filename);
    !ext.is_empty() && allowed.iter().any(|a| a == &ext)
}

/// Check the bytes match a known type for `ext` when we can (PDF, images). Unknown types pass
/// on extension alone.
pub fn bytes_match_extension(bytes: &[u8], ext: &str) -> bool {
    match ext {
        "png" => bytes.starts_with(b"\x89PNG\r\n\x1a\n"),
        "jpg" | "jpeg" => bytes.starts_with(&[0xFF, 0xD8, 0xFF]),
        "gif" => bytes.starts_with(b"GIF87a") || bytes.starts_with(b"GIF89a"),
        "webp" => bytes.len() >= 12 && &bytes[..4] == b"RIFF" && &bytes[8..12] == b"WEBP",
        "pdf" => bytes.starts_with(b"%PDF"),
        "zip" | "docx" | "xlsx" | "pptx" => bytes.starts_with(&[0x50, 0x4B]), // PK
        _ => true,
    }
}

/// Refuse an upload whose extension is not allowed, or whose bytes don't match a known type.
pub fn refuse_disallowed(filename: &str, bytes: &[u8], allowed: &[String]) -> Result<(), ApiError> {
    let ext = file_extension(filename);
    if ext.is_empty() || !allowed.iter().any(|a| a == &ext) {
        let kinds = if allowed.len() <= 8 {
            allowed.join(", ")
        } else {
            format!(
                "{}, …",
                allowed
                    .iter()
                    .take(6)
                    .cloned()
                    .collect::<Vec<_>>()
                    .join(", ")
            )
        };
        return Err(ApiError::badreq(format!(
            "{filename}: only these types are allowed here: {kinds}"
        ))
        .with_reason("unsupported_media"));
    }
    if !bytes_match_extension(bytes, &ext) {
        return Err(
            ApiError::badreq(format!("{filename}: the file is not a valid {ext}"))
                .with_reason("unsupported_media"),
        );
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn categories_expand_to_the_pages_cms_extension_table() {
        let image = category_extensions("image").unwrap();
        assert!(image.contains(&"png"));
        assert!(image.contains(&"webp"));
        let doc = extensions_for_categories(&["document".into()]).unwrap();
        assert!(doc.contains(&"pdf".to_string()));
        assert!(doc.contains(&"docx".to_string()));
        let mixed = extensions_for_categories(&["image".into(), "document".into()]).unwrap();
        assert!(mixed.contains(&"png".to_string()) && mixed.contains(&"pdf".to_string()));
        assert!(extensions_for_categories(&["nope".into()]).is_err());
    }

    #[test]
    fn extensions_override_categories() {
        let allowed =
            allowed_extensions(&["image".into()], Some(&["pdf".into(), "PDF".into()][..])).unwrap();
        assert_eq!(allowed, vec!["pdf".to_string()]);
        assert!(extension_allowed("a.PDF", &allowed));
        assert!(!extension_allowed("a.png", &allowed));
    }

    #[test]
    fn without_categories_or_extensions_only_images_are_allowed() {
        let allowed = allowed_extensions(&[], None).unwrap();
        assert!(extension_allowed("a.png", &allowed));
        assert!(!extension_allowed("a.pdf", &allowed));
    }

    #[test]
    fn rename_modes_keep_safe_and_random() {
        assert_eq!(
            rename_filename("Launch Deck.pdf", MediaRename::Keep, "id"),
            "Launch Deck.pdf"
        );
        assert_eq!(
            rename_filename("Launch Deck.pdf", MediaRename::Safe, "id"),
            "launch-deck.pdf"
        );
        let a = rename_filename("Launch Deck.pdf", MediaRename::Random, "seed-a");
        let b = rename_filename("Launch Deck.pdf", MediaRename::Random, "seed-a");
        let c = rename_filename("Launch Deck.pdf", MediaRename::Random, "seed-b");
        assert_eq!(a, b);
        assert_ne!(a, c);
        assert!(a.ends_with(".pdf"));
        assert_eq!(a.len(), 24 + 4); // 12 bytes hex + .pdf
    }

    #[test]
    fn daemon_refuses_disallowed_types_by_extension_and_bytes() {
        let pdf_only = vec!["pdf".to_string()];
        let pdf = b"%PDF-1.4\n%";
        refuse_disallowed("ok.pdf", pdf, &pdf_only).unwrap();
        let err = refuse_disallowed("no.png", b"\x89PNG\r\n\x1a\n", &pdf_only).unwrap_err();
        assert_eq!(err.reason.as_deref(), Some("unsupported_media"));
        let fake = refuse_disallowed("lie.pdf", b"not a pdf", &pdf_only).unwrap_err();
        assert_eq!(fake.reason.as_deref(), Some("unsupported_media"));
    }
}
