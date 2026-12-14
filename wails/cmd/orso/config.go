package main

// The serve config (src/config.rs Config, GithubConfig). The auth token rules, runtime dir and
// gh resolution live in platform (ParseToken, ResolveToken, DefaultRuntimeDir, ResolveGh).

import (
	"os"
	"path/filepath"
	"time"
)

// DefaultHostname is advertised in the ready URL; the daemon still binds 127.0.0.1.
const DefaultHostname = "orso.localhost"

// githubCacheTTL is src/github/cache.rs TTL: how long a GitHub GET is reused.
const githubCacheTTL = 15 * time.Second

// defaultPluginsCatalogURL is compiled in like Rust's option_env!("ORSO_PLUGINS_CATALOG_URL"):
// go build -ldflags "-X main.defaultPluginsCatalogURL=https://…/v1/catalog".
var defaultPluginsCatalogURL = ""

// version is CARGO_PKG_VERSION; override with -ldflags "-X main.version=…".
var version = "0.1.24"

// GithubConfig is where GitHub lives; overridable so tests point at a stub and a bare repo.
// "" means unset for the optional fields.
type GithubConfig struct {
	ClientID        string // OAuth App client id; "" disables sign-in
	APIURL          string // REST API base
	WebURL          string // web base for the device flow
	GitURL          string // clone URL base: {GitURL}/{owner}/{repo}.git
	GhPath          string // the GitHub CLI; "" disables the CLI login
	GitGlobalConfig string // global git config to read the identity from (tests); "" = real one
	GetCacheTTL     time.Duration
}

// DefaultGithub is GithubConfig::default.
func DefaultGithub() GithubConfig {
	return GithubConfig{
		APIURL:      "https://api.github.com",
		WebURL:      "https://github.com",
		GitURL:      "https://github.com",
		GhPath:      "gh",
		GetCacheTTL: githubCacheTTL,
	}
}

// Config is what `orso serve` hands the daemon. Optional strings are "" when unset.
type Config struct {
	Port         int
	Origin       string // hosted PWA origin allowed via CORS + the Host allowlist
	ProjectsDir  string
	NoAuth       bool
	Token        string // "" only when NoAuth
	AgentsConfig string
	Github       GithubConfig
	// UIURL is printed in the ready link instead of the daemon's own address (dev: Vite).
	UIURL string
	// HookExe is what chat agents run as `$ORSO_HOOK_EXE ctl …`; "" = this binary
	// (platform.HookExePath).
	HookExe string
	// SearchPath is where the setup check looks for git, gh and agent CLIs; nil = own PATH.
	SearchPath *string
	RuntimeDir string
	// RuntimeBaseURL points runtime downloads at a mirror (ORSO_RUNTIME_BASE); nil = default.
	RuntimeBaseURL *string
	RuntimeLock    string // lock file instead of the embedded one (tests: ORSO_RUNTIME_LOCK)
	// RuntimeTarget is the managed-runtime target to use instead of this machine's
	// ("darwin-arm64" or "darwin-x64"; tests: ORSO_RUNTIME_TARGET); "" = this machine's.
	RuntimeTarget string
	OpenBrowser   bool
	Hostname      string
	// PluginsCatalogURL is the signed partner-plugin catalog ("" = bundled only).
	PluginsCatalogURL string
	PluginsPublicKey  string // base64 ed25519 key overriding the compiled one
}

func home() string {
	if h, ok := os.LookupEnv("HOME"); ok {
		return h
	}
	return "."
}

func defaultProjectsDir() string  { return filepath.Join(home(), "orso-projects") }
func defaultAgentsConfig() string { return filepath.Join(home(), ".config/orso/agents.json") }
