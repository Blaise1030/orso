//! Runtime configuration for `orso serve`.

use std::ffi::OsString;
use std::path::PathBuf;

use rand::Rng;

/// Where GitHub lives. Overridable so tests can point at a fake server and a local bare repo.
#[derive(Debug, Clone)]
pub struct GithubConfig {
    /// OAuth App client id (device flow enabled). `None` disables sign-in.
    pub client_id: Option<String>,
    /// REST API base, e.g. `https://api.github.com`.
    pub api_url: String,
    /// Web base for `/login/device/code` and `/login/oauth/access_token`.
    pub web_url: String,
    /// Base for clone URLs: `{git_url}/{owner}/{repo}.git`.
    pub git_url: String,
    /// The GitHub CLI binary. An empty path disables the CLI login.
    pub gh_path: PathBuf,
    /// Global git config file to read the commit identity from (tests); `None` = the real one.
    pub git_global_config: Option<PathBuf>,
    /// How long a GitHub GET is reused without asking again (see `github::cache`). Zero still
    /// revalidates with ETags.
    pub get_cache_ttl: std::time::Duration,
}

/// orso's GitHub OAuth App, for sign-in through the device flow. Not a secret: the device flow
/// uses no client secret. `--github-client-id` / `ORSO_GITHUB_CLIENT_ID` override it.
pub const DEFAULT_CLIENT_ID: &str = "Ov23liUU4NzEYSAS8jY8";

impl Default for GithubConfig {
    fn default() -> Self {
        Self {
            client_id: None,
            api_url: "https://api.github.com".into(),
            web_url: "https://github.com".into(),
            git_url: "https://github.com".into(),
            gh_path: "gh".into(),
            git_global_config: None,
            get_cache_ttl: crate::github::cache::TTL,
        }
    }
}

impl GithubConfig {
    /// `orso serve`'s GitHub flags over the defaults. With no custom API base: orso's own client
    /// ID and sign-in on github.com. With one (GitHub Enterprise, the e2e stub): sign-in follows
    /// it, and there is no default client ID, since orso's app only exists on github.com. An
    /// empty client ID counts as unset.
    pub fn from_flags(
        client_id: Option<String>,
        api_url: Option<String>,
        web_url: Option<String>,
        git_url: Option<String>,
    ) -> Self {
        let d = Self::default();
        Self {
            client_id: client_id
                .filter(|id| !id.is_empty())
                .or_else(|| api_url.is_none().then(|| DEFAULT_CLIENT_ID.into())),
            web_url: web_url
                .or_else(|| api_url.clone())
                .unwrap_or(d.web_url.clone()),
            api_url: api_url.unwrap_or(d.api_url.clone()),
            git_url: git_url.unwrap_or(d.git_url.clone()),
            ..d
        }
    }
}

/// Resolve `gh` against `PATH` so git's credential helper gets an absolute path.
/// A path containing `/` is kept as is; an unresolvable name is returned unchanged.
pub fn resolve_gh(gh: &std::path::Path) -> PathBuf {
    if gh.as_os_str().is_empty() || gh.components().count() > 1 || gh.is_absolute() {
        return gh.to_path_buf();
    }
    std::env::var_os("PATH")
        .into_iter()
        .flat_map(|p| std::env::split_paths(&p).collect::<Vec<_>>())
        .map(|d| d.join(gh))
        .find(|c| c.is_file())
        .unwrap_or_else(|| gh.to_path_buf())
}

#[derive(Debug, Clone)]
pub struct Config {
    pub port: u16,
    /// Hosted PWA origin allowed via CORS + Host allowlist.
    pub origin: Option<String>,
    pub projects_dir: PathBuf,
    pub no_auth: bool,
    /// Auth token. `None` only when `no_auth` is set.
    pub token: Option<String>,
    pub agents_config: Option<PathBuf>,
    pub github: GithubConfig,
    /// Base URL printed in the ready link instead of the daemon's own address (dev: the Vite
    /// server, so the link opens the live HMR app rather than the embedded `web/dist` build).
    pub ui_url: Option<String>,
    /// Executable chat agents run as `$ORSO_HOOK_EXE ctl …`. `None` = this daemon's own
    /// binary ([`Config::hook_exe_path`]); tests point it at the built `orso`.
    pub hook_exe: Option<PathBuf>,
    /// Directories the setup check searches for git, gh and the agent CLIs, `PATH`-style.
    /// `None` = the daemon's own `PATH`.
    pub search_path: Option<OsString>,
    /// Where managed Node and assistant builds are installed.
    /// `ORSO_RUNTIME_DIR` overrides the default.
    pub runtime_dir: PathBuf,
    /// Point runtime downloads at a mirror or a test stub server.
    pub runtime_base_url: Option<String>,
    /// Lock file to install from instead of the one embedded in the daemon (tests).
    pub runtime_lock: Option<PathBuf>,
    /// Managed-runtime target to use instead of this machine's (tests).
    pub runtime_target: Option<crate::assistant::runtime::RuntimeTarget>,
    /// Open the ready URL in the system browser after bind (`orso serve --open`).
    pub open_browser: bool,
    /// Hostname used in the ready URL (default [`crate::DEFAULT_HOSTNAME`]).
    /// The daemon still binds `127.0.0.1`; this only changes the advertised link.
    pub hostname: String,
    /// Full URL of the signed partner-plugin catalog (e.g. `https://…/v1/catalog`; the signature is
    /// fetched from `<url>.sig`). `None` = bundled only.
    pub plugins_catalog_url: Option<String>,
    /// Base64 ed25519 public key overriding the compiled one (tests, staging).
    pub plugins_public_key: Option<String>,
}

/// Tests build configs with `..Default::default()`, so the default must never run the
/// `gh` installed on the machine: the CLI login is off unless a config enables it.
impl Default for Config {
    fn default() -> Self {
        Self {
            port: 0,
            origin: None,
            projects_dir: PathBuf::new(),
            no_auth: false,
            token: None,
            agents_config: None,
            github: GithubConfig {
                gh_path: PathBuf::new(),
                // Tests change GitHub's state behind the daemon's back.
                get_cache_ttl: std::time::Duration::ZERO,
                ..GithubConfig::default()
            },
            ui_url: None,
            hook_exe: None,
            search_path: None,
            runtime_dir: default_runtime_dir(),
            runtime_base_url: std::env::var("ORSO_RUNTIME_BASE").ok(),
            runtime_lock: None,
            runtime_target: None,
            open_browser: false,
            hostname: crate::DEFAULT_HOSTNAME.to_string(),
            plugins_catalog_url: option_env!("ORSO_PLUGINS_CATALOG_URL").map(String::from),
            plugins_public_key: None,
        }
    }
}

impl Config {
    /// Absolute path of the hook executable: `hook_exe`, else the running binary.
    pub fn hook_exe_path(&self) -> PathBuf {
        self.hook_exe
            .clone()
            .or_else(|| std::env::current_exe().ok())
            .unwrap_or_else(|| PathBuf::from("orso"))
    }

    /// Reject configs whose token is not URL/cookie safe.
    pub fn validate(&self) -> Result<(), String> {
        match &self.token {
            Some(t) => parse_token(t).map(|_| ()),
            None => Ok(()),
        }
    }

    /// Fill in the token: explicit `--token`, else 32 random bytes as hex.
    /// With `--no-auth` no token is generated.
    pub fn resolve_token(no_auth: bool, token: Option<String>) -> Option<String> {
        if no_auth {
            token
        } else {
            Some(token.unwrap_or_else(random_token))
        }
    }
}

/// Where managed runtimes live. `ORSO_RUNTIME_DIR` wins; otherwise the per-user
/// application data directory (`~/Library/Application Support/orso/runtimes` on macOS).
pub fn default_runtime_dir() -> PathBuf {
    if let Some(dir) = std::env::var_os("ORSO_RUNTIME_DIR").filter(|dir| !dir.is_empty()) {
        return PathBuf::from(dir);
    }
    let home = std::env::var_os("HOME")
        .map(PathBuf::from)
        .unwrap_or_else(|| PathBuf::from("."));
    if cfg!(target_os = "macos") {
        return home.join("Library/Application Support/orso/runtimes");
    }
    if let Some(data) = std::env::var_os("XDG_DATA_HOME").filter(|dir| !dir.is_empty()) {
        return PathBuf::from(data).join("orso/runtimes");
    }
    home.join(".local/share/orso/runtimes")
}

/// Longest accepted explicit token.
pub const MAX_TOKEN_LEN: usize = 128;

/// Validate a token: non-empty hex (`[0-9a-fA-F]`), at most [`MAX_TOKEN_LEN`] chars.
/// This is the same alphabet as the random default, so it is safe in URLs and cookies.
pub fn parse_token(s: &str) -> Result<String, String> {
    if s.is_empty() || s.len() > MAX_TOKEN_LEN || !s.bytes().all(|b| b.is_ascii_hexdigit()) {
        return Err(format!(
            "token must be 1-{MAX_TOKEN_LEN} hex characters (0-9, a-f), so it is safe in URLs and cookies"
        ));
    }
    Ok(s.to_string())
}

/// 32 random bytes, hex-encoded.
pub fn random_token() -> String {
    let mut bytes = [0u8; 32];
    rand::rng().fill_bytes(&mut bytes);
    bytes.iter().map(|b| format!("{b:02x}")).collect()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn github_flags_unset_use_orsos_client_id() {
        let c = GithubConfig::from_flags(None, None, None, None);
        assert_eq!(c.client_id.as_deref(), Some("Ov23liUU4NzEYSAS8jY8"));
    }

    #[test]
    fn github_flags_with_a_custom_api_have_no_default_client_id() {
        // orso's app lives on github.com: on GitHub Enterprise its client ID can't sign in, and
        // without one the UI falls back to the GitHub CLI.
        let c =
            GithubConfig::from_flags(None, Some("https://ghe.example/api/v3".into()), None, None);
        assert_eq!(c.client_id, None);
    }

    #[test]
    fn github_flags_treat_an_empty_client_id_as_unset() {
        let c = GithubConfig::from_flags(Some(String::new()), None, None, None);
        assert_eq!(c.client_id.as_deref(), Some("Ov23liUU4NzEYSAS8jY8"));
    }

    #[test]
    fn github_flags_unset_sign_in_through_github_com_not_the_api_host() {
        let c = GithubConfig::from_flags(None, None, None, None);
        assert_eq!(c.api_url, "https://api.github.com");
        assert_eq!(c.web_url, "https://github.com");
        assert_eq!(c.git_url, "https://github.com");
    }

    #[test]
    fn github_flags_override_the_client_id_and_a_custom_api_moves_sign_in_with_it() {
        let c =
            GithubConfig::from_flags(Some("cid".into()), Some("http://stub".into()), None, None);
        assert_eq!(c.client_id.as_deref(), Some("cid"));
        assert_eq!(c.api_url, "http://stub");
        assert_eq!(c.web_url, "http://stub");
        let c = GithubConfig::from_flags(
            None,
            Some("http://stub".into()),
            Some("http://web".into()),
            None,
        );
        assert_eq!(c.web_url, "http://web");
    }

    #[test]
    fn random_token_is_valid() {
        let t = random_token();
        assert_eq!(t.len(), 64);
        assert!(parse_token(&t).is_ok());
    }

    #[test]
    fn rejects_reserved_and_unsafe_tokens() {
        for bad in [
            "",
            "a;b",
            "a b",
            "a&t=b",
            "a=b",
            "a%20b",
            "a\r\nb",
            "tok\u{e9}n",
            "a,b",
            "\"x\"",
            "g",
            "secret",
        ] {
            assert!(parse_token(bad).is_err(), "should reject {bad:?}");
        }
        assert!(parse_token(&"a".repeat(MAX_TOKEN_LEN + 1)).is_err());
        assert!(parse_token("abc123DEF").is_ok());
    }

    #[test]
    fn validate_checks_configured_token() {
        let mut c = Config {
            port: 0,
            origin: None,
            projects_dir: ".".into(),
            no_auth: false,
            token: Some("a;b".into()),
            agents_config: None,
            ..Default::default()
        };
        assert!(c.validate().is_err());
        c.token = Some("ab12".into());
        assert!(c.validate().is_ok());
    }
}
