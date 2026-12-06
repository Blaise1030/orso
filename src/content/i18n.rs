//! Translations: which locales a collection has, and how they are stored.
//!
//! - `scheme: files` — one file per language. An entry is named by its default-locale path
//!   relative to the collection (`about.md`, `guide/intro.md`); [`CollectionI18n::path_for`]
//!   maps it to any locale's file and [`CollectionI18n::classify`] maps a file back to its
//!   entry and locale.
//! - `scheme: fields` — language keys inside one file (`title: {en, fr}`). Every locale shares
//!   the same path; the form switches which language's values are edited.
use serde::Serialize;
use serde_json::{Map, Value};

/// Root `i18n`: the project's languages.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct RootI18n {
    pub default: String,
    pub locales: Vec<String>,
}

/// How a collection stores its translations.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "lowercase")]
pub enum I18nScheme {
    Files,
    Fields,
}

/// Where the locale goes in a file name.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum NamePosition {
    Prefix,
    Suffix,
}

/// Where the locale folder goes.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum FolderPosition {
    /// `{locale}/{collection path}/{entry}`.
    Root,
    /// `{collection path}/{locale}/{entry}`.
    Collection,
    /// `{collection path}/{entry folder}/{locale}/{file}`.
    Parent,
    /// A template with `{locale}` that replaces the collection path.
    Custom(String),
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum PathRule {
    Filename {
        position: NamePosition,
        separator: String,
    },
    Folder {
        position: FolderPosition,
    },
}

/// A collection's resolved translation settings.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct CollectionI18n {
    pub default: String,
    pub locales: Vec<String>,
    pub scheme: I18nScheme,
    #[serde(skip)]
    pub rule: PathRule,
    /// The default locale's file carries the locale too (`about.en.md`), instead of the
    /// plain name (`about.md`). Only used with [`I18nScheme::Files`].
    #[serde(skip)]
    pub explicit: bool,
}

fn valid_locale(code: &str) -> bool {
    let mut parts = code.split(['-', '_']);
    let lang = parts.next().unwrap_or("");
    (2..=3).contains(&lang.len())
        && lang.bytes().all(|b| b.is_ascii_alphabetic())
        && parts.all(|p| (1..=8).contains(&p.len()) && p.bytes().all(|b| b.is_ascii_alphanumeric()))
}

/// A version-control metadata folder name (`.git`, `.hg`, …), in any case.
pub(crate) fn version_control(part: &str) -> bool {
    [".git", ".hg", ".svn", ".bzr", "_darcs", ".fossil", ".jj"]
        .iter()
        .any(|v| part.eq_ignore_ascii_case(v))
}

fn locales_of(obj: &Map<String, Value>) -> Result<Option<Vec<String>>, String> {
    let Some(value) = obj.get("locales") else {
        return Ok(None);
    };
    let items = value
        .as_array()
        .filter(|a| !a.is_empty())
        .ok_or("i18n.locales must be a non-empty list of language codes")?;
    let mut out: Vec<String> = Vec::with_capacity(items.len());
    for item in items {
        let code = item.as_str().filter(|s| valid_locale(s)).ok_or_else(|| {
            format!("i18n.locales: {item} is not a language code like en or pt-BR")
        })?;
        if out.iter().any(|c| c == code) {
            return Err(format!("i18n.locales lists {code:?} twice"));
        }
        out.push(code.to_string());
    }
    Ok(Some(out))
}

fn default_of(obj: &Map<String, Value>, locales: &[String]) -> Result<String, String> {
    match obj.get("default") {
        None => Ok(locales[0].clone()),
        Some(Value::String(code)) if locales.contains(code) => Ok(code.clone()),
        Some(Value::String(code)) => {
            Err(format!("i18n.default {code:?} is not one of i18n.locales"))
        }
        Some(_) => Err("i18n.default must be a language code".into()),
    }
}

/// Parse the root `i18n` setting.
pub fn root_config(value: &Value) -> Result<RootI18n, String> {
    let obj = value
        .as_object()
        .ok_or("i18n must be an object with locales and default")?;
    let locales = locales_of(obj)?.ok_or("i18n needs locales")?;
    let default = default_of(obj, &locales)?;
    Ok(RootI18n { default, locales })
}

fn str_key<'a>(obj: &'a Map<String, Value>, key: &str) -> Result<Option<&'a str>, String> {
    match obj.get(key) {
        None => Ok(None),
        Some(Value::String(s)) => Ok(Some(s.as_str())),
        Some(_) => Err(format!("i18n.path.{key} must be a string")),
    }
}

fn path_rule(value: Option<&Value>) -> Result<(PathRule, bool), String> {
    let empty = Map::new();
    let obj = match value {
        None => &empty,
        Some(Value::Object(obj)) => obj,
        Some(_) => return Err("i18n.path must be an object".into()),
    };
    let explicit = match str_key(obj, "default")? {
        None | Some("omit") => false,
        Some("explicit") => true,
        Some(other) => {
            return Err(format!(
                "i18n.path.default {other:?} must be omit or explicit"
            ))
        }
    };
    let rule = match str_key(obj, "type")? {
        None | Some("filename") => {
            let position = match str_key(obj, "position")? {
                None | Some("suffix") => NamePosition::Suffix,
                Some("prefix") => NamePosition::Prefix,
                Some(other) => {
                    return Err(format!(
                        "i18n.path.position {other:?} must be prefix or suffix"
                    ))
                }
            };
            let separator = str_key(obj, "separator")?.unwrap_or(".");
            if separator.is_empty() || separator.contains(['/', '\\', '\0']) {
                return Err("i18n.path.separator must be a short text like . or _".into());
            }
            PathRule::Filename {
                position,
                separator: separator.to_string(),
            }
        }
        Some("folder") => {
            let position = match str_key(obj, "position")? {
                None | Some("collection") => FolderPosition::Collection,
                Some("root") => FolderPosition::Root,
                Some("parent") => FolderPosition::Parent,
                Some("custom") => {
                    let template = str_key(obj, "template")?
                        .map(|t| t.trim_matches('/'))
                        .filter(|t| {
                            t.contains("{locale}")
                                && !t
                                    .split('/')
                                    .any(|p| p == ".." || p.is_empty() || version_control(p))
                        })
                        .ok_or("i18n.path.template must be a folder path containing {locale}")?;
                    FolderPosition::Custom(template.to_string())
                }
                Some(other) => {
                    return Err(format!(
                        "i18n.path.position {other:?} must be root, collection, parent or custom"
                    ))
                }
            };
            PathRule::Folder { position }
        }
        Some(other) => {
            return Err(format!(
                "i18n.path.type {other:?} must be filename or folder"
            ))
        }
    };
    Ok((rule, explicit))
}

/// Resolve a collection's `i18n` against the root's. `locales` and `default` on the
/// collection override the root's.
pub fn collection_config(root: Option<&RootI18n>, value: &Value) -> Result<CollectionI18n, String> {
    let empty = Map::new();
    let obj = match value {
        Value::Bool(true) => &empty,
        Value::Object(obj) => obj,
        _ => return Err("i18n must be true or an object with scheme and path".into()),
    };
    let scheme = match obj.get("scheme") {
        None => I18nScheme::Files,
        Some(Value::String(s)) if s == "files" => I18nScheme::Files,
        Some(Value::String(s)) if s == "fields" => I18nScheme::Fields,
        Some(_) => return Err("i18n.scheme must be files or fields".into()),
    };
    let locales = match locales_of(obj)? {
        Some(locales) => locales,
        None => root
            .map(|r| r.locales.clone())
            .ok_or("i18n needs locales, here or in the root i18n")?,
    };
    let default = if obj.contains_key("default") {
        default_of(obj, &locales)?
    } else {
        match root {
            Some(r) if locales.contains(&r.default) => r.default.clone(),
            Some(r) => {
                return Err(format!(
                    "i18n.locales must include the default {:?}",
                    r.default
                ))
            }
            None => locales[0].clone(),
        }
    };
    let (rule, explicit) = match scheme {
        I18nScheme::Fields => (
            PathRule::Filename {
                position: NamePosition::Suffix,
                separator: ".".into(),
            },
            false,
        ),
        I18nScheme::Files => path_rule(obj.get("path"))?,
    };
    Ok(CollectionI18n {
        default,
        locales,
        scheme,
        rule,
        explicit,
    })
}

fn join(parts: &[&str]) -> String {
    parts
        .iter()
        .flat_map(|p| p.split('/'))
        .filter(|p| !p.is_empty() && *p != ".")
        .collect::<Vec<_>>()
        .join("/")
}

/// `dir/name.ext` → (`dir`, `name`, `.ext`). The extension is from the last dot.
fn split_file(rel: &str) -> (&str, &str, &str) {
    let (dir, file) = rel.rsplit_once('/').unwrap_or(("", rel));
    match file.rfind('.') {
        Some(i) if i > 0 => (dir, &file[..i], &file[i..]),
        _ => (dir, file, ""),
    }
}

impl CollectionI18n {
    fn plain(&self, locale: &str) -> bool {
        locale == self.default && !self.explicit
    }

    /// The locales whose files carry their code, longest first so `pt-BR` is tried before `pt`.
    fn translations(&self) -> impl Iterator<Item = &String> {
        let mut out: Vec<&String> = self.locales.iter().filter(|l| !self.plain(l)).collect();
        out.sort_by_key(|l| std::cmp::Reverse(l.len()));
        out.into_iter()
    }

    /// Repo-relative path of `locale`'s copy of the entry at `entry_rel` (relative to `base`,
    /// the collection path). With [`I18nScheme::Fields`] every language shares that path.
    pub fn path_for(&self, base: &str, entry_rel: &str, locale: &str) -> String {
        if self.scheme == I18nScheme::Fields || self.plain(locale) {
            return join(&[base, entry_rel]);
        }
        let (dir, stem, ext) = split_file(entry_rel);
        match &self.rule {
            PathRule::Filename {
                position,
                separator,
            } => {
                let file = match position {
                    NamePosition::Suffix => format!("{stem}{separator}{locale}{ext}"),
                    NamePosition::Prefix => format!("{locale}{separator}{stem}{ext}"),
                };
                join(&[base, dir, &file])
            }
            PathRule::Folder { position } => match position {
                FolderPosition::Root => join(&[locale, base, entry_rel]),
                FolderPosition::Collection => join(&[base, locale, entry_rel]),
                FolderPosition::Parent => join(&[base, dir, locale, &format!("{stem}{ext}")]),
                FolderPosition::Custom(t) => join(&[&t.replace("{locale}", locale), entry_rel]),
            },
        }
    }

    /// The entry (relative to `base`) and locale a repo-relative `path` holds, or `None` when
    /// it is not one of this collection's files. With [`I18nScheme::Fields`] the file is the
    /// default language's entry (every language shares it).
    pub fn classify(&self, base: &str, path: &str) -> Option<(String, String)> {
        let base = join(&[base]);
        let under = |root: &str| -> Option<String> {
            let root = join(&[root]);
            if root.is_empty() {
                return Some(path.to_string());
            }
            path.strip_prefix(&root)?
                .strip_prefix('/')
                .filter(|r| !r.is_empty())
                .map(str::to_string)
        };
        if self.scheme == I18nScheme::Fields {
            return under(&base).map(|rel| (rel, self.default.clone()));
        }
        let fallback = |rel: String| (!self.explicit).then(|| (rel, self.default.clone()));
        match &self.rule {
            PathRule::Filename {
                position,
                separator,
            } => {
                let rel = under(&base)?;
                let (dir, stem, ext) = split_file(&rel);
                for locale in self.translations() {
                    let name = match position {
                        NamePosition::Suffix => stem
                            .strip_suffix(locale.as_str())
                            .and_then(|s| s.strip_suffix(separator.as_str())),
                        NamePosition::Prefix => stem
                            .strip_prefix(locale.as_str())
                            .and_then(|s| s.strip_prefix(separator.as_str())),
                    };
                    if let Some(name) = name.filter(|n| !n.is_empty()) {
                        return Some((join(&[dir, &format!("{name}{ext}")]), locale.clone()));
                    }
                }
                fallback(rel)
            }
            PathRule::Folder { position } => {
                for locale in self.translations() {
                    let found = match position {
                        FolderPosition::Root => under(&join(&[locale, &base])),
                        FolderPosition::Collection => under(&join(&[&base, locale])),
                        FolderPosition::Custom(t) => under(&t.replace("{locale}", locale)),
                        FolderPosition::Parent => under(&base).and_then(|rel| {
                            let (dir, file) = rel.rsplit_once('/')?;
                            let (parent, last) = dir.rsplit_once('/').unwrap_or(("", dir));
                            (last == locale).then(|| join(&[parent, file]))
                        }),
                    };
                    if let Some(rel) = found {
                        return Some((rel, locale.clone()));
                    }
                }
                let rel = under(&base)?;
                // A plain default file never sits inside a locale folder of its collection.
                let inside_locale = match position {
                    FolderPosition::Collection => rel
                        .split_once('/')
                        .is_some_and(|(first, _)| self.locales.iter().any(|l| l == first)),
                    FolderPosition::Parent => rel
                        .rsplit_once('/')
                        .map(|(dir, _)| dir.rsplit('/').next().unwrap_or(dir))
                        .is_some_and(|last| self.locales.iter().any(|l| l == last)),
                    _ => false,
                };
                if inside_locale {
                    return None;
                }
                fallback(rel)
            }
        }
    }

    /// Folder to list to find every default-locale file.
    pub fn scan_base(&self, base: &str) -> String {
        if !self.explicit {
            return join(&[base]);
        }
        match &self.rule {
            PathRule::Filename { .. } => join(&[base]),
            PathRule::Folder { position } => match position {
                FolderPosition::Root => join(&[&self.default, base]),
                FolderPosition::Collection => join(&[base, &self.default]),
                FolderPosition::Parent => join(&[base]),
                FolderPosition::Custom(t) => join(&[&t.replace("{locale}", &self.default)]),
            },
        }
    }

    /// A new entry name that would read as a translation (or not as this collection's default
    /// file at all), like `about.fr.md` with suffix names or `fr/intro.md` with locale folders.
    pub fn reserved(&self, base: &str, entry_rel: &str) -> bool {
        let path = self.path_for(base, entry_rel, &self.default);
        self.classify(base, &path) != Some((entry_rel.to_string(), self.default.clone()))
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    fn root() -> RootI18n {
        root_config(&json!({"default": "en", "locales": ["en", "fr", "de"]})).unwrap()
    }

    fn cfg(path: Value) -> CollectionI18n {
        collection_config(Some(&root()), &json!({"scheme": "files", "path": path})).unwrap()
    }

    fn pair(rel: &str, locale: &str) -> Option<(String, String)> {
        Some((rel.to_string(), locale.to_string()))
    }

    #[test]
    fn root_needs_locales_and_a_default_among_them() {
        assert_eq!(root().default, "en");
        assert_eq!(root().locales, ["en", "fr", "de"]);
        let first = root_config(&json!({"locales": ["fr", "en"]})).unwrap();
        assert_eq!(first.default, "fr");
        assert!(root_config(&json!({"default": "en"})).is_err());
        assert!(root_config(&json!({"default": "es", "locales": ["en"]})).is_err());
        assert!(root_config(&json!({"locales": ["en", "en"]})).is_err());
        assert!(root_config(&json!({"locales": ["english/us"]})).is_err());
        assert!(root_config(&json!({"locales": ["pt-BR", "zh_Hant"]})).is_ok());
    }

    #[test]
    fn filename_suffix_omit_puts_the_locale_before_the_extension() {
        let c = cfg(json!({"type": "filename", "position": "suffix"}));
        assert_eq!(
            c.path_for("content/pages", "about.md", "en"),
            "content/pages/about.md"
        );
        assert_eq!(
            c.path_for("content/pages", "about.md", "fr"),
            "content/pages/about.fr.md"
        );
        assert_eq!(
            c.classify("content/pages", "content/pages/about.fr.md"),
            pair("about.md", "fr")
        );
        assert_eq!(
            c.classify("content/pages", "content/pages/about.md"),
            pair("about.md", "en")
        );
        assert_eq!(c.classify("content/pages", "elsewhere/about.md"), None);
    }

    #[test]
    fn filename_prefix_with_a_separator() {
        let c = cfg(json!({"type": "filename", "position": "prefix", "separator": "_"}));
        assert_eq!(
            c.path_for("pages", "guide/about.md", "de"),
            "pages/guide/de_about.md"
        );
        assert_eq!(
            c.classify("pages", "pages/guide/de_about.md"),
            pair("guide/about.md", "de")
        );
        assert_eq!(
            c.classify("pages", "pages/guide/about.md"),
            pair("guide/about.md", "en")
        );
    }

    #[test]
    fn a_locale_that_starts_another_does_not_swallow_it() {
        let c = collection_config(
            None,
            &json!({"locales": ["en", "pt", "pt-BR"], "path": {"position": "prefix", "separator": "-"}}),
        )
        .unwrap();
        assert_eq!(
            c.classify("pages", "pages/pt-BR-about.md"),
            pair("about.md", "pt-BR")
        );
        assert_eq!(
            c.classify("pages", "pages/pt-about.md"),
            pair("about.md", "pt")
        );
    }

    #[test]
    fn a_dotted_name_that_is_not_a_locale_is_its_own_entry() {
        let c = cfg(json!({"type": "filename"}));
        assert_eq!(
            c.classify("content/pages", "content/pages/about.es.md"),
            pair("about.es.md", "en")
        );
        assert_eq!(
            c.classify("pages", "pages/notes.v2.md"),
            pair("notes.v2.md", "en")
        );
    }

    #[test]
    fn suffix_with_a_separator_and_explicit_prefix() {
        let suffix = cfg(json!({"type": "filename", "separator": "-"}));
        assert_eq!(
            suffix.path_for("pages", "about.md", "fr"),
            "pages/about-fr.md"
        );
        assert_eq!(
            suffix.classify("pages", "pages/about-fr.md"),
            pair("about.md", "fr")
        );
        let prefix = cfg(json!({"type": "filename", "position": "prefix", "default": "explicit"}));
        assert_eq!(
            prefix.path_for("pages", "about.md", "en"),
            "pages/en.about.md"
        );
        assert_eq!(
            prefix.classify("pages", "pages/en.about.md"),
            pair("about.md", "en")
        );
        assert_eq!(prefix.classify("pages", "pages/about.md"), None);
    }

    #[test]
    fn explicit_default_names_the_default_locale_too() {
        let c = cfg(json!({"type": "filename", "default": "explicit"}));
        assert_eq!(c.path_for("pages", "about.md", "en"), "pages/about.en.md");
        assert_eq!(
            c.classify("pages", "pages/about.en.md"),
            pair("about.md", "en")
        );
        // A plain file is not part of an explicit collection.
        assert_eq!(c.classify("pages", "pages/about.md"), None);
        assert_eq!(c.scan_base("pages"), "pages");
    }

    #[test]
    fn folder_positions() {
        let collection = cfg(json!({"type": "folder", "position": "collection"}));
        assert_eq!(
            collection.path_for("docs", "intro.md", "fr"),
            "docs/fr/intro.md"
        );
        assert_eq!(
            collection.classify("docs", "docs/fr/intro.md"),
            pair("intro.md", "fr")
        );
        assert_eq!(
            collection.classify("docs", "docs/intro.md"),
            pair("intro.md", "en")
        );

        let root = cfg(json!({"type": "folder", "position": "root"}));
        assert_eq!(
            root.path_for("src/docs", "intro.md", "fr"),
            "fr/src/docs/intro.md"
        );
        assert_eq!(
            root.classify("src/docs", "fr/src/docs/intro.md"),
            pair("intro.md", "fr")
        );
        assert_eq!(
            root.path_for("src/docs", "intro.md", "en"),
            "src/docs/intro.md"
        );

        let parent = cfg(json!({"type": "folder", "position": "parent"}));
        assert_eq!(
            parent.path_for("docs", "guide/intro.md", "fr"),
            "docs/guide/fr/intro.md"
        );
        assert_eq!(
            parent.classify("docs", "docs/guide/fr/intro.md"),
            pair("guide/intro.md", "fr")
        );
        assert_eq!(
            parent.classify("docs", "docs/guide/intro.md"),
            pair("guide/intro.md", "en")
        );

        let custom =
            cfg(json!({"type": "folder", "position": "custom", "template": "i18n/{locale}/docs"}));
        assert_eq!(
            custom.path_for("docs", "intro.md", "de"),
            "i18n/de/docs/intro.md"
        );
        assert_eq!(
            custom.classify("docs", "i18n/de/docs/intro.md"),
            pair("intro.md", "de")
        );
        assert_eq!(custom.path_for("docs", "intro.md", "en"), "docs/intro.md");
    }

    #[test]
    fn explicit_folders_scan_the_default_locale_folder() {
        let c = cfg(json!({"type": "folder", "position": "collection", "default": "explicit"}));
        assert_eq!(c.path_for("docs", "intro.md", "en"), "docs/en/intro.md");
        assert_eq!(c.scan_base("docs"), "docs/en");
        assert_eq!(
            c.classify("docs", "docs/en/intro.md"),
            pair("intro.md", "en")
        );
        assert_eq!(c.classify("docs", "docs/intro.md"), None);
        let root = cfg(json!({"type": "folder", "position": "root", "default": "explicit"}));
        assert_eq!(root.scan_base("docs"), "en/docs");
    }

    #[test]
    fn names_that_read_as_translations_are_reserved_with_omit() {
        let suffix = cfg(json!({"type": "filename", "separator": "-"}));
        assert!(suffix.reserved("pages", "news-fr.md"));
        assert!(!suffix.reserved("pages", "news.md"));
        assert!(!suffix.reserved("pages", "news-france.md"));
        let folder = cfg(json!({"type": "folder"}));
        assert!(folder.reserved("docs", "fr/intro.md"));
        assert!(!folder.reserved("docs", "guide/intro.md"));
        let parent = cfg(json!({"type": "folder", "position": "parent"}));
        assert!(parent.reserved("docs", "guide/de/intro.md"));
        // With explicit names nothing is ambiguous.
        let explicit = cfg(json!({"type": "filename", "separator": "-", "default": "explicit"}));
        assert!(!explicit.reserved("pages", "news-fr.md"));
    }

    #[test]
    fn collection_overrides_root_locales_and_default() {
        let c = collection_config(Some(&root()), &json!({"locales": ["en", "fr"]})).unwrap();
        assert_eq!(c.locales, ["en", "fr"]);
        assert_eq!(c.default, "en");
        let c = collection_config(
            Some(&root()),
            &json!({"locales": ["fr", "es"], "default": "es"}),
        )
        .unwrap();
        assert_eq!(c.default, "es");
        // Without its own default, the root's must still be one of its locales.
        assert!(collection_config(Some(&root()), &json!({"locales": ["fr", "es"]})).is_err());
        let shorthand = collection_config(Some(&root()), &json!(true)).unwrap();
        assert_eq!(shorthand.locales, ["en", "fr", "de"]);
        assert_eq!(
            shorthand.rule,
            PathRule::Filename {
                position: NamePosition::Suffix,
                separator: ".".into()
            }
        );
        assert!(collection_config(None, &json!({"scheme": "files"})).is_err());
        assert!(collection_config(None, &json!({"locales": ["en", "fr"]})).is_ok());
    }

    #[test]
    fn fields_scheme_keeps_one_file_for_every_language() {
        let c = collection_config(Some(&root()), &json!({"scheme": "fields"})).unwrap();
        assert_eq!(c.scheme, I18nScheme::Fields);
        assert_eq!(
            c.path_for("content/products", "mug.md", "en"),
            "content/products/mug.md"
        );
        assert_eq!(
            c.path_for("content/products", "mug.md", "fr"),
            "content/products/mug.md"
        );
        assert_eq!(
            c.classify("content/products", "content/products/mug.md"),
            Some(("mug.md".into(), "en".into()))
        );
    }

    #[test]
    fn bad_collection_settings_are_refused() {
        let r = root();
        for bad in [
            json!({"scheme": "other"}),
            json!({"path": {"type": "zip"}}),
            json!({"path": {"type": "filename", "position": "middle"}}),
            json!({"path": {"type": "filename", "separator": "/"}}),
            json!({"path": {"type": "folder", "position": "custom"}}),
            json!({"path": {"type": "folder", "position": "custom", "template": "../{locale}"}}),
            json!({"path": {"type": "folder", "position": "custom", "template": ".git/{locale}"}}),
            json!({"path": {"type": "folder", "position": "custom", "template": "vendor/.GIT/{locale}"}}),
            json!({"path": {"type": "folder", "position": "custom", "template": "{locale}/.hg"}}),
            json!({"path": {"default": "sometimes"}}),
            json!("files"),
        ] {
            assert!(collection_config(Some(&r), &bad).is_err(), "{bad}");
        }
    }
}
