package plugins

import (
	"crypto/ed25519"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

const (
	cacheTTLSecs = 24 * 60 * 60
	// After a failed refresh, skip the network for this long.
	retryAfter         = 5 * time.Minute
	bundledSkillScheme = "bundled:"
)

// Copies of src/plugins/bundled-catalog.json and bundled-skills/; keep them in step.
//
//go:embed bundled-catalog.json
var bundledCatalog string

//go:embed bundled-skills/contact-form/skill-1.0.0.tar.gz
var contactFormSkill []byte

var bundledSkills = map[string][]byte{"contact-form/skill-1.0.0.tar.gz": contactFormSkill}

// CatalogView is GET /api/plugins/catalog: source is "remote", "cache" or "bundled".
type CatalogView struct {
	Source  string         `json:"source"`
	Stale   bool           `json:"stale"`
	Entries []CatalogEntry `json:"entries"`
}

type cacheFile struct {
	FetchedAt uint64 `json:"fetched_at"`
	Body      string `json:"body"`
	Sig       string `json:"sig"`
}

// Config is the part of the daemon config the catalog reads.
type Config struct {
	RuntimeDir string
	CatalogURL string // empty: never fetch
	PublicKey  string // base64; empty uses the compiled key
	AppVersion string
}

// Catalog fetches the signed catalog, caches it under <runtime>/plugins/catalog-cache.json for
// 24h, and falls back to the last verified cache, then the bundled copy.
type Catalog struct {
	url        string
	key        ed25519.PublicKey
	cachePath  string
	appVersion string
	client     *http.Client

	mu         sync.Mutex // held across a refresh so only one runs
	lastFailed time.Time
}

func NewCatalog(cfg Config) *Catalog {
	key := DecodePublicKey(cfg.PublicKey)
	if key == nil {
		key = CompiledPublicKey()
	}
	return &Catalog{url: cfg.CatalogURL, key: key, appVersion: cfg.AppVersion,
		cachePath: filepath.Join(cfg.RuntimeDir, "plugins", "catalog-cache.json"),
		client:    &http.Client{Timeout: 15 * time.Second}}
}

// View is the catalog to show. Never fails.
func (c *Catalog) View() CatalogView {
	if c.url == "" || c.key == nil {
		return c.bundled(false)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	fetchedAt, cached, haveCache := c.readCache()
	now := uint64(time.Now().Unix())
	// A fetched_at in the future (clock skew, edited file) is never fresh.
	if haveCache && fetchedAt <= now && now-fetchedAt < cacheTTLSecs {
		return CatalogView{"cache", false, cached}
	}
	if c.lastFailed.IsZero() || time.Since(c.lastFailed) >= retryAfter {
		if entries, ok := c.fetch(); ok {
			c.lastFailed = time.Time{}
			return CatalogView{"remote", false, entries}
		}
		c.lastFailed = time.Now()
	}
	if haveCache {
		return CatalogView{"cache", true, cached}
	}
	return c.bundled(true)
}

// Entry is the catalog entry with this id, if shown.
func (c *Catalog) Entry(id string) (CatalogEntry, bool) {
	for _, e := range c.View().Entries {
		if e.ID == id {
			return e, true
		}
	}
	return CatalogEntry{}, false
}

func (c *Catalog) bundled(stale bool) CatalogView {
	entries, err := ParseEntries(bundledCatalog, c.appVersion)
	if err != nil {
		entries = []CatalogEntry{}
	}
	return CatalogView{"bundled", stale, entries}
}

// readCache is the cache, only if its signature verifies and its body parses.
func (c *Catalog) readCache() (uint64, []CatalogEntry, bool) {
	raw, err := os.ReadFile(c.cachePath)
	var cache cacheFile
	if err != nil || json.Unmarshal(raw, &cache) != nil || !Verify([]byte(cache.Body), cache.Sig, c.key) {
		return 0, nil, false
	}
	entries, err := ParseEntries(cache.Body, c.appVersion)
	return cache.FetchedAt, entries, err == nil
}

func (c *Catalog) fetch() ([]CatalogEntry, bool) {
	body, ok := c.getText(c.url)
	if !ok {
		return nil, false
	}
	sig, ok := c.getText(c.url + ".sig")
	if !ok || !Verify([]byte(body), sig, c.key) {
		return nil, false
	}
	entries, err := ParseEntries(body, c.appVersion)
	if err != nil {
		return nil, false
	}
	// Best effort: a cache that cannot be written only costs a refetch.
	if b, err := json.Marshal(cacheFile{uint64(time.Now().Unix()), body, strings.TrimSpace(sig)}); err == nil {
		_ = platform.WritePrivate(c.cachePath, b)
	}
	return entries, true
}

func (c *Catalog) get(url string) (*http.Response, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "orso/"+c.appVersion)
	return c.client.Do(req)
}

func (c *Catalog) getText(url string) (string, bool) {
	res, err := c.get(url)
	if err != nil {
		return "", false
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return "", false
	}
	b, err := io.ReadAll(res.Body)
	return string(b), err == nil
}

// Download GETs url as bytes, refusing more than max. Failures are AGENT_ERR (502) with reason
// skill_download_failed. A bundled:<path> url is the tarball compiled into the app.
func (c *Catalog) Download(url string, max int64) ([]byte, error) {
	fail := func(why string) error {
		return (&platform.Error{Status: http.StatusBadGateway, Code: "AGENT_ERR",
			Message: "could not download the skill: " + why}).WithReason("skill_download_failed")
	}
	if path, ok := strings.CutPrefix(url, bundledSkillScheme); ok {
		if b, ok := bundledSkills[path]; ok {
			return b, nil
		}
		return nil, fail("no bundled skill " + path)
	}
	res, err := c.get(url)
	if err != nil {
		return nil, fail("request failed") // the error text carries the URL; Rust strips it too
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fail(fmt.Sprintf("server returned %s", res.Status))
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, max+1))
	if err != nil {
		return nil, fail("download interrupted")
	}
	if int64(len(b)) > max {
		return nil, fail("download is too large")
	}
	return b, nil
}
