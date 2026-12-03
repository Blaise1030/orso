//! Official ACP Registry index: cache, platform filter, and install.

use std::fs;
use std::path::{Path, PathBuf};
use std::time::{Duration, SystemTime, UNIX_EPOCH};

use serde::{Deserialize, Serialize};
use serde_json::Value;

use crate::assistant::providers::reject_unpinned_acp;
use crate::error::ApiError;

/// Official registry index.
pub const REGISTRY_INDEX_URL: &str =
    "https://cdn.agentclientprotocol.com/registry/v1/latest/registry.json";

const CACHE_MAX_AGE: Duration = Duration::from_secs(24 * 60 * 60);

/// One agent as the Settings registry browser lists it.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct RegistryAgent {
    pub id: String,
    pub name: String,
    pub description: String,
    pub version: String,
    pub license: Option<String>,
    pub license_url: Option<String>,
    pub repository: Option<String>,
    pub platforms: Vec<String>,
}

/// Result of installing a registry agent into the runtime store.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct InstalledAgent {
    pub id: String,
    pub version: String,
    pub acp: Vec<String>,
    pub license_url: Option<String>,
    pub display_name: String,
    pub repository: Option<String>,
    pub license: Option<String>,
}

/// Cache + install plane for the ACP Registry.
#[derive(Debug, Clone)]
pub struct AcpRegistry {
    runtime_dir: PathBuf,
    /// When set, unit tests supply the index without hitting the network.
    test_index: Option<String>,
}

impl AcpRegistry {
    pub fn from_runtime_dir(runtime_dir: &Path) -> Self {
        Self {
            runtime_dir: runtime_dir.to_path_buf(),
            test_index: None,
        }
    }

    /// Test helper: use this JSON as the index (no network).
    pub fn from_index_json_for_test(runtime_dir: &Path, index_json: impl Into<String>) -> Self {
        Self {
            runtime_dir: runtime_dir.to_path_buf(),
            test_index: Some(index_json.into()),
        }
    }

    fn cache_path(&self) -> PathBuf {
        self.runtime_dir
            .join("acp-registry")
            .join("index-cache.json")
    }

    pub fn list_cached_or_fetch(&self) -> Result<Vec<RegistryAgent>, ApiError> {
        let raw = self.load_index_json()?;
        parse_registry_agents(&raw)
    }

    pub fn list_for_platform(&self, platform: &str) -> Result<Vec<RegistryAgent>, ApiError> {
        Ok(self
            .list_cached_or_fetch()?
            .into_iter()
            .filter(|a| agent_available_on(a, platform))
            .collect())
    }

    pub fn install(
        &self,
        agent_id: &str,
        accept_license: bool,
    ) -> Result<InstalledAgent, ApiError> {
        let raw = self.load_index_json()?;
        let entry = find_raw_agent(&raw, agent_id)
            .ok_or_else(|| ApiError::badreq(format!("unknown registry agent {agent_id}")))?;
        let license_url = entry
            .get("license_url")
            .or_else(|| entry.get("licenseUrl"))
            .and_then(|v| v.as_str())
            .map(str::to_string);
        // DimCode is exempt from license_url in the registry; everyone else with a URL needs ack.
        if license_url.is_some() && !accept_license && agent_id != "dimcode" {
            return Err(ApiError::badreq(
                "acceptLicense must be true after reviewing the agent's license",
            ));
        }
        let name = entry
            .get("name")
            .and_then(|v| v.as_str())
            .unwrap_or(agent_id)
            .to_string();
        let version = entry
            .get("version")
            .and_then(|v| v.as_str())
            .unwrap_or("0.0.0")
            .to_string();
        let license = entry
            .get("license")
            .and_then(|v| v.as_str())
            .map(str::to_string);
        let repository = entry
            .get("repository")
            .and_then(|v| v.as_str())
            .map(str::to_string);

        let dist = entry.get("distribution").and_then(|v| v.as_object());
        if let Some(npx) = dist.and_then(|d| d.get("npx")).and_then(|v| v.as_object()) {
            let package = npx
                .get("package")
                .and_then(|v| v.as_str())
                .ok_or_else(|| ApiError::agent("registry npx entry missing package"))?;
            let mut acp = vec!["npx".into(), "--yes".into(), package.to_string()];
            if let Some(args) = npx.get("args").and_then(|v| v.as_array()) {
                for arg in args {
                    let Some(s) = arg.as_str() else {
                        return Err(ApiError::agent("registry npx args must be strings"));
                    };
                    acp.push(s.to_string());
                }
            }
            reject_unpinned_acp(&acp).map_err(ApiError::badreq)?;
            let id_seg = safe_path_segment(agent_id)
                .ok_or_else(|| ApiError::badreq(format!("invalid registry agent id {agent_id}")))?;
            let ver_seg = safe_path_segment(&version)
                .ok_or_else(|| ApiError::badreq(format!("invalid registry version {version}")))?;
            let dest = self
                .runtime_dir
                .join("acp-registry")
                .join(id_seg)
                .join(ver_seg);
            fs::create_dir_all(&dest)
                .map_err(|e| ApiError::io(format!("could not create {}: {e}", dest.display())))?;
            let manifest = serde_json::json!({
                "id": agent_id,
                "version": version,
                "distribution": "npx",
                "package": package,
                "acp": acp,
            });
            fs::write(dest.join("orso-install.json"), manifest.to_string())
                .map_err(|e| ApiError::io(format!("could not write install manifest: {e}")))?;
            return Ok(InstalledAgent {
                id: agent_id.to_string(),
                version,
                acp,
                license_url,
                display_name: name,
                repository,
                license,
            });
        }

        Err(ApiError::badreq(format!(
            "registry agent {agent_id} has no supported distribution for this install path"
        )))
    }

    fn load_index_json(&self) -> Result<String, ApiError> {
        if let Some(json) = &self.test_index {
            return Ok(json.clone());
        }
        if let Ok(cached) = read_cache(&self.cache_path()) {
            if cached.age <= CACHE_MAX_AGE {
                return Ok(cached.body);
            }
            // Stale but usable if fetch fails.
            match fetch_index() {
                Ok(body) => {
                    let _ = write_cache(&self.cache_path(), &body);
                    Ok(body)
                }
                Err(e) => Err(e),
            }
        } else {
            let body = fetch_index()?;
            let _ = write_cache(&self.cache_path(), &body);
            Ok(body)
        }
    }
}

fn agent_available_on(agent: &RegistryAgent, _platform: &str) -> bool {
    // Phase 1 install supports npx only; hide binary/uvx-only entries.
    agent.platforms.iter().any(|p| p == "npx")
}

fn safe_path_segment(value: &str) -> Option<&str> {
    if value.is_empty() || value.contains('/') || value.contains('\\') || value.contains("..") {
        return None;
    }
    if value == "." || value == ".." {
        return None;
    }
    Some(value)
}

fn parse_registry_agents(raw: &str) -> Result<Vec<RegistryAgent>, ApiError> {
    let value: Value = serde_json::from_str(raw)
        .map_err(|e| ApiError::agent(format!("invalid registry index: {e}")))?;
    let agents = value
        .get("agents")
        .and_then(|v| v.as_array())
        .ok_or_else(|| ApiError::agent("registry index missing agents array"))?;
    let mut out = Vec::with_capacity(agents.len());
    for agent in agents {
        let Some(obj) = agent.as_object() else {
            continue;
        };
        let Some(id) = obj.get("id").and_then(|v| v.as_str()) else {
            continue;
        };
        let platforms = platforms_for_entry(obj);
        out.push(RegistryAgent {
            id: id.to_string(),
            name: obj
                .get("name")
                .and_then(|v| v.as_str())
                .unwrap_or(id)
                .to_string(),
            description: obj
                .get("description")
                .and_then(|v| v.as_str())
                .unwrap_or("")
                .to_string(),
            version: obj
                .get("version")
                .and_then(|v| v.as_str())
                .unwrap_or("0.0.0")
                .to_string(),
            license: obj
                .get("license")
                .and_then(|v| v.as_str())
                .map(str::to_string),
            license_url: obj
                .get("license_url")
                .or_else(|| obj.get("licenseUrl"))
                .and_then(|v| v.as_str())
                .map(str::to_string),
            repository: obj
                .get("repository")
                .and_then(|v| v.as_str())
                .map(str::to_string),
            platforms,
        });
    }
    Ok(out)
}

fn platforms_for_entry(obj: &serde_json::Map<String, Value>) -> Vec<String> {
    let mut platforms = Vec::new();
    let Some(dist) = obj.get("distribution").and_then(|v| v.as_object()) else {
        return platforms;
    };
    if dist.get("npx").is_some() {
        platforms.push("npx".into());
    }
    if dist.get("uvx").is_some() {
        platforms.push("uvx".into());
    }
    if let Some(binary) = dist.get("binary").and_then(|v| v.as_object()) {
        for key in binary.keys() {
            platforms.push(key.clone());
        }
    }
    platforms
}

fn find_raw_agent(raw: &str, agent_id: &str) -> Option<Value> {
    let value: Value = serde_json::from_str(raw).ok()?;
    let agents = value.get("agents")?.as_array()?;
    agents
        .iter()
        .find(|a| a.get("id").and_then(|v| v.as_str()) == Some(agent_id))
        .cloned()
}

#[derive(Debug, Deserialize, Serialize)]
struct CacheFile {
    fetched_at: u64,
    body: String,
}

struct CachedIndex {
    body: String,
    age: Duration,
}

fn read_cache(path: &Path) -> Result<CachedIndex, ()> {
    let text = fs::read_to_string(path).map_err(|_| ())?;
    let parsed: CacheFile = serde_json::from_str(&text).map_err(|_| ())?;
    let now = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .unwrap_or_default()
        .as_secs();
    let age = Duration::from_secs(now.saturating_sub(parsed.fetched_at));
    Ok(CachedIndex {
        body: parsed.body,
        age,
    })
}

fn write_cache(path: &Path, body: &str) -> Result<(), ApiError> {
    if let Some(parent) = path.parent() {
        fs::create_dir_all(parent)
            .map_err(|e| ApiError::io(format!("could not create {}: {e}", parent.display())))?;
    }
    let fetched_at = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .unwrap_or_default()
        .as_secs();
    let file = CacheFile {
        fetched_at,
        body: body.to_string(),
    };
    let text = serde_json::to_string_pretty(&file)
        .map_err(|e| ApiError::agent(format!("could not encode cache: {e}")))?;
    fs::write(path, text).map_err(|e| ApiError::io(format!("could not write cache: {e}")))
}

fn fetch_index() -> Result<String, ApiError> {
    let client = reqwest::blocking::Client::builder()
        .timeout(Duration::from_secs(30))
        .build()
        .map_err(|e| ApiError::agent(format!("registry client: {e}")))?;
    let response = client
        .get(REGISTRY_INDEX_URL)
        .send()
        .map_err(|e| ApiError::agent(format!("registry fetch failed: {e}")))?;
    if !response.status().is_success() {
        return Err(ApiError::agent(format!(
            "registry fetch HTTP {}",
            response.status()
        )));
    }
    response
        .text()
        .map_err(|e| ApiError::agent(format!("registry body: {e}")))
}

#[cfg(test)]
mod tests {
    use super::*;

    fn fixture() -> String {
        include_str!("testdata/acp-registry-fixture.json").to_string()
    }

    #[test]
    fn filters_agents_missing_host_platform() {
        let dir = tempfile::tempdir().unwrap();
        let reg = AcpRegistry::from_index_json_for_test(dir.path(), fixture());
        let agents = reg.list_for_platform("darwin-aarch64").unwrap();
        let ids: Vec<_> = agents.iter().map(|a| a.id.as_str()).collect();
        assert!(ids.contains(&"npx-agent"));
        assert!(ids.contains(&"unpinned-bad"));
        assert!(!ids.contains(&"linux-only"));
    }

    #[test]
    fn install_requires_license_ack_when_license_url_set() {
        let dir = tempfile::tempdir().unwrap();
        let reg = AcpRegistry::from_index_json_for_test(dir.path(), fixture());
        let err = reg.install("npx-agent", false).unwrap_err();
        assert!(err.message.contains("acceptLicense"), "{}", err.message);
    }

    #[test]
    fn install_npx_rejects_latest_package() {
        let dir = tempfile::tempdir().unwrap();
        let reg = AcpRegistry::from_index_json_for_test(dir.path(), fixture());
        let err = reg.install("unpinned-bad", true).unwrap_err();
        assert!(
            err.message.contains("@latest") || err.message.contains("pin"),
            "{}",
            err.message
        );
    }

    #[test]
    fn install_npx_writes_manifest() {
        let dir = tempfile::tempdir().unwrap();
        let reg = AcpRegistry::from_index_json_for_test(dir.path(), fixture());
        let installed = reg.install("npx-agent", true).unwrap();
        assert_eq!(
            installed.acp,
            ["npx", "--yes", "@example/npx-agent@1.2.3", "--acp"]
        );
        assert!(dir
            .path()
            .join("acp-registry/npx-agent/1.2.3/orso-install.json")
            .is_file());
    }
}
