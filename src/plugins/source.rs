//! Where the catalog comes from: the signed remote, the last verified cache, or the bundled copy.

use std::path::PathBuf;
use std::time::{Duration, Instant, SystemTime, UNIX_EPOCH};

use ed25519_dalek::VerifyingKey;
use serde::{Deserialize, Serialize};

use super::catalog::{compiled_public_key, decode_public_key, parse_entries, verify, CatalogEntry};
use crate::config::Config;
use crate::error::ApiError;
use crate::error::ErrorCode;

const CACHE_TTL_SECS: u64 = 24 * 60 * 60;
/// After a failed refresh, skip the network for this long.
const RETRY_AFTER: Duration = Duration::from_secs(5 * 60);
const BUNDLED: &str = include_str!("bundled-catalog.json");
/// Skill URL scheme for a tarball compiled into the app, so a built-in plugin installs offline.
const BUNDLED_SKILL_SCHEME: &str = "bundled:";
/// Skill tarballs compiled into the app, keyed by the path after `bundled:`. Still hash-checked.
const BUNDLED_SKILLS: &[(&str, &[u8])] = &[(
    "contact-form/skill-1.0.0.tar.gz",
    include_bytes!("bundled-skills/contact-form/skill-1.0.0.tar.gz"),
)];

#[derive(Serialize, Clone, Copy, Debug, PartialEq, Eq)]
#[serde(rename_all = "lowercase")]
pub enum Source {
    Remote,
    Cache,
    Bundled,
}

#[derive(Serialize, Clone, Debug)]
pub struct CatalogView {
    pub source: Source,
    pub stale: bool,
    pub entries: Vec<CatalogEntry>,
}

#[derive(Serialize, Deserialize)]
struct CacheFile {
    fetched_at: u64,
    body: String,
    sig: String,
}

pub struct PluginCatalog {
    url: Option<String>,
    key: Option<VerifyingKey>,
    cache_path: PathBuf,
    app_version: String,
    client: reqwest::Client,
    /// Held across a refresh so only one runs; holds when the last one failed.
    refresh: tokio::sync::Mutex<Option<Instant>>,
}

fn now_secs() -> u64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_secs())
        .unwrap_or(0)
}

impl PluginCatalog {
    pub fn new(config: &Config) -> Self {
        let key = config
            .plugins_public_key
            .as_deref()
            .and_then(decode_public_key)
            .or_else(compiled_public_key);
        let client = reqwest::Client::builder()
            .user_agent(concat!("orso/", env!("CARGO_PKG_VERSION")))
            .timeout(Duration::from_secs(15))
            .build()
            .unwrap_or_default();
        Self {
            url: config.plugins_catalog_url.clone(),
            key,
            cache_path: config.runtime_dir.join("plugins/catalog-cache.json"),
            app_version: crate::version().to_string(),
            client,
            refresh: tokio::sync::Mutex::new(None),
        }
    }

    /// The catalog to show. Never fails.
    pub async fn view(&self) -> CatalogView {
        let (Some(url), Some(key)) = (&self.url, &self.key) else {
            return self.bundled(false);
        };
        let mut last_failed = self.refresh.lock().await;
        let cached = self.read_cache(key);
        if let Some((fetched_at, entries)) = &cached {
            let now = now_secs();
            // A `fetched_at` in the future (clock skew, edited file) is never fresh.
            if *fetched_at <= now && now - *fetched_at < CACHE_TTL_SECS {
                return CatalogView {
                    source: Source::Cache,
                    stale: false,
                    entries: entries.clone(),
                };
            }
        }
        if last_failed.is_none_or(|at| at.elapsed() >= RETRY_AFTER) {
            if let Some(entries) = self.fetch(url, key).await {
                *last_failed = None;
                return CatalogView {
                    source: Source::Remote,
                    stale: false,
                    entries,
                };
            }
            *last_failed = Some(Instant::now());
        }
        match cached {
            Some((_, entries)) => CatalogView {
                source: Source::Cache,
                stale: true,
                entries,
            },
            None => self.bundled(true),
        }
    }

    pub async fn entry(&self, id: &str) -> Option<CatalogEntry> {
        self.view().await.entries.into_iter().find(|e| e.id == id)
    }

    fn bundled(&self, stale: bool) -> CatalogView {
        CatalogView {
            source: Source::Bundled,
            stale,
            entries: parse_entries(BUNDLED, &self.app_version).unwrap_or_default(),
        }
    }

    /// The cache, only if its signature verifies and its body parses.
    fn read_cache(&self, key: &VerifyingKey) -> Option<(u64, Vec<CatalogEntry>)> {
        let raw = std::fs::read_to_string(&self.cache_path).ok()?;
        let cache: CacheFile = serde_json::from_str(&raw).ok()?;
        if !verify(cache.body.as_bytes(), &cache.sig, key) {
            return None;
        }
        let entries = parse_entries(&cache.body, &self.app_version).ok()?;
        Some((cache.fetched_at, entries))
    }

    async fn fetch(&self, url: &str, key: &VerifyingKey) -> Option<Vec<CatalogEntry>> {
        let body = self.get_text(url).await?;
        let sig = self.get_text(&format!("{url}.sig")).await?;
        if !verify(body.as_bytes(), &sig, key) {
            return None;
        }
        let entries = parse_entries(&body, &self.app_version).ok()?;
        self.write_cache(&CacheFile {
            fetched_at: now_secs(),
            body,
            sig: sig.trim().to_string(),
        });
        Some(entries)
    }

    async fn get_text(&self, url: &str) -> Option<String> {
        let res = self.client.get(url).send().await.ok()?;
        if !res.status().is_success() {
            return None;
        }
        res.text().await.ok()
    }

    /// GET `url` as bytes, refusing more than `max` bytes. Failures are `AGENT_ERR` with reason
    /// `skill_download_failed`: none of the error codes is about a third-party host, and this
    /// is the one that maps to 502 (bad gateway).
    pub async fn download(&self, url: &str, max: u64) -> Result<Vec<u8>, ApiError> {
        let fail = |why: String| {
            ApiError::new(
                ErrorCode::AgentErr,
                format!("could not download the skill: {why}"),
            )
            .with_reason("skill_download_failed")
        };
        if let Some(path) = url.strip_prefix(BUNDLED_SKILL_SCHEME) {
            return bundled_skill(path)
                .map(<[u8]>::to_vec)
                .ok_or_else(|| fail(format!("no bundled skill {path}")));
        }
        let mut res = self
            .client
            .get(url)
            .send()
            .await
            .map_err(|e| fail(e.without_url().to_string()))?;
        if res.status() != reqwest::StatusCode::OK {
            return Err(fail(format!("server returned {}", res.status())));
        }
        let mut out = Vec::new();
        while let Some(chunk) = res
            .chunk()
            .await
            .map_err(|e| fail(e.without_url().to_string()))?
        {
            if out.len() as u64 + chunk.len() as u64 > max {
                return Err(fail("download is too large".into()));
            }
            out.extend_from_slice(&chunk);
        }
        Ok(out)
    }

    /// Best effort: a cache that cannot be written only costs a refetch.
    fn write_cache(&self, cache: &CacheFile) {
        let Ok(bytes) = serde_json::to_vec(cache) else {
            return;
        };
        let _ = crate::fs::write_private(&self.cache_path, &bytes);
    }
}

/// A skill tarball compiled into the app, by its path after `bundled:`.
fn bundled_skill(path: &str) -> Option<&'static [u8]> {
    BUNDLED_SKILLS
        .iter()
        .find(|(p, _)| *p == path)
        .map(|(_, bytes)| *bytes)
}
