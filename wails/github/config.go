package github

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ConfigFromEnv is the GitHub half of `orso serve`'s flags (src/main.rs), read from the
// environment the e2e stub sets: ORSO_GITHUB_CLIENT_ID (default: orso's own app, unless the API URL is set), ORSO_GITHUB_API_URL,
// ORSO_GITHUB_WEB_URL (defaults to the API URL when that is set, else https://github.com, as in Rust), ORSO_GITHUB_GIT_URL,
// ORSO_GITHUB_APP_SLUG (default: orso's app's, along with its client ID) and ORSO_GITHUB_CACHE_TTL_MS. An empty value counts as unset, like clap's env handling.
func ConfigFromEnv(getenv func(string) string) Config {
	cfg := DefaultConfig()
	apiURL := getenv("ORSO_GITHUB_API_URL")
	if apiURL != "" {
		cfg.APIURL = apiURL
		cfg.WebURL = apiURL
	}
	if v := getenv("ORSO_GITHUB_CLIENT_ID"); v != "" {
		cfg.ClientID = v
	} else if apiURL == "" {
		cfg.ClientID, cfg.AppSlug = DefaultClientID, DefaultAppSlug // orso's app only exists on github.com
	}
	if v := getenv("ORSO_GITHUB_WEB_URL"); v != "" {
		cfg.WebURL = v
	}
	if v := getenv("ORSO_GITHUB_APP_SLUG"); v != "" {
		cfg.AppSlug = v
	}
	if v := getenv("ORSO_GITHUB_GIT_URL"); v != "" {
		cfg.GitURL = v
	}
	if ms, err := strconv.ParseUint(getenv("ORSO_GITHUB_CACHE_TTL_MS"), 10, 64); err == nil {
		cfg.GetCacheTTL = time.Duration(ms) * time.Millisecond
	}
	cfg.GhPath = ResolveGh("gh", getenv("PATH"))
	return cfg
}

// ResolveGh resolves gh against path so git's credential helper gets an absolute path. A path
// with a separator, or "", is kept as is; an unresolvable name is returned unchanged.
func ResolveGh(gh, path string) string {
	if gh == "" || strings.ContainsRune(gh, filepath.Separator) {
		return gh
	}
	for _, dir := range filepath.SplitList(path) {
		c := filepath.Join(dir, gh)
		if fi, err := os.Stat(c); err == nil && fi.Mode().IsRegular() {
			return c
		}
	}
	return gh
}
