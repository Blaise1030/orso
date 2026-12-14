package assistant

// Port of src/assistant/runtime/acp_registry.rs: the official ACP Registry index (cache,
// platform filter) and npx install.

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

// RegistryIndexURL is the official registry index.
const RegistryIndexURL = "https://cdn.agentclientprotocol.com/registry/v1/latest/registry.json"

const registryCacheMaxAge = 24 * time.Hour

// RegistryAgent is one agent as the Settings registry browser lists it.
type RegistryAgent struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Version     string   `json:"version"`
	License     *string  `json:"license"`
	LicenseURL  *string  `json:"licenseUrl"`
	Repository  *string  `json:"repository"`
	Platforms   []string `json:"platforms"`
}

// InstalledAgent is the result of installing a registry agent into the runtime store.
type InstalledAgent struct {
	ID          string
	Version     string
	ACP         []string
	LicenseURL  string
	DisplayName string
	Repository  string
	License     string
}

// ACPRegistry is the cache + install plane for the ACP Registry.
type ACPRegistry struct {
	runtimeDir string
	testIndex  *string
	// IndexURL is where the index is fetched from (RegistryIndexURL by default).
	IndexURL string
}

func NewACPRegistry(runtimeDir string) *ACPRegistry {
	return &ACPRegistry{runtimeDir: runtimeDir, IndexURL: RegistryIndexURL}
}

// ACPRegistryFromIndexJSON uses indexJSON as the index (no network); for tests.
func ACPRegistryFromIndexJSON(runtimeDir, indexJSON string) *ACPRegistry {
	return &ACPRegistry{runtimeDir: runtimeDir, testIndex: &indexJSON, IndexURL: RegistryIndexURL}
}

func (r *ACPRegistry) cachePath() string {
	return filepath.Join(r.runtimeDir, "acp-registry", "index-cache.json")
}

func (r *ACPRegistry) ListCachedOrFetch() ([]RegistryAgent, error) {
	raw, err := r.loadIndexJSON()
	if err != nil {
		return nil, err
	}
	return parseRegistryAgents(raw)
}

// ListForPlatform lists agents installable here (phase 1: npx only).
func (r *ACPRegistry) ListForPlatform(platformName string) ([]RegistryAgent, error) {
	all, err := r.ListCachedOrFetch()
	if err != nil {
		return nil, err
	}
	var out []RegistryAgent
	for _, a := range all {
		for _, p := range a.Platforms {
			if p == "npx" {
				out = append(out, a)
				break
			}
		}
	}
	return out, nil
}

func str(m map[string]any, key string) (string, bool) {
	s, ok := m[key].(string)
	return s, ok
}

// Install writes the npx install manifest for agentID and returns its pinned ACP argv.
func (r *ACPRegistry) Install(agentID string, acceptLicense bool) (*InstalledAgent, error) {
	raw, err := r.loadIndexJSON()
	if err != nil {
		return nil, err
	}
	entry := findRawAgent(raw, agentID)
	if entry == nil {
		return nil, platform.BadReq("unknown registry agent " + agentID)
	}
	licenseURL, hasLicenseURL := str(entry, "license_url")
	if _, present := entry["license_url"]; !present {
		licenseURL, hasLicenseURL = str(entry, "licenseUrl")
	}
	// DimCode is exempt from license_url in the registry; everyone else with a URL needs ack.
	if hasLicenseURL && !acceptLicense && agentID != "dimcode" {
		return nil, platform.BadReq("acceptLicense must be true after reviewing the agent's license")
	}
	name, ok := str(entry, "name")
	if !ok {
		name = agentID
	}
	version, ok := str(entry, "version")
	if !ok {
		version = "0.0.0"
	}
	license, _ := str(entry, "license")
	repository, _ := str(entry, "repository")
	dist, _ := entry["distribution"].(map[string]any)
	if npx, ok := dist["npx"].(map[string]any); ok {
		pkg, ok := str(npx, "package")
		if !ok {
			return nil, agentErr("registry npx entry missing package")
		}
		acp := []string{"npx", "--yes", pkg}
		if args, ok := npx["args"].([]any); ok {
			for _, a := range args {
				s, ok := a.(string)
				if !ok {
					return nil, agentErr("registry npx args must be strings")
				}
				acp = append(acp, s)
			}
		}
		if err := RejectUnpinnedACP(acp); err != nil {
			return nil, platform.BadReq(err.Error())
		}
		if !safePathSegment(agentID) {
			return nil, platform.BadReq("invalid registry agent id " + agentID)
		}
		if !safePathSegment(version) {
			return nil, platform.BadReq("invalid registry version " + version)
		}
		dest := filepath.Join(r.runtimeDir, "acp-registry", agentID, version)
		if err := os.MkdirAll(dest, 0o755); err != nil {
			return nil, platform.IOErr(fmt.Sprintf("could not create %s: %v", dest, err))
		}
		manifest := jsonText(struct {
			ID           string   `json:"id"`
			Version      string   `json:"version"`
			Distribution string   `json:"distribution"`
			Package      string   `json:"package"`
			ACP          []string `json:"acp"`
		}{agentID, version, "npx", pkg, acp})
		if err := os.WriteFile(filepath.Join(dest, "orso-install.json"), []byte(manifest), 0o644); err != nil {
			return nil, platform.IOErr(fmt.Sprintf("could not write install manifest: %v", err))
		}
		return &InstalledAgent{ID: agentID, Version: version, ACP: acp, LicenseURL: licenseURL,
			DisplayName: name, Repository: repository, License: license}, nil
	}
	return nil, platform.BadReq(fmt.Sprintf("registry agent %s has no supported distribution for this install path", agentID))
}

func (r *ACPRegistry) loadIndexJSON() (string, error) {
	if r.testIndex != nil {
		return *r.testIndex, nil
	}
	// A stale cache is not used when the fetch fails (as in Rust).
	if body, age, ok := readRegistryCache(r.cachePath()); ok && age <= registryCacheMaxAge {
		return body, nil
	}
	body, err := r.fetchIndex()
	if err != nil {
		return "", err
	}
	_ = writeRegistryCache(r.cachePath(), body)
	return body, nil
}

func safePathSegment(v string) bool {
	return v != "" && !strings.ContainsAny(v, `/\`) && !strings.Contains(v, "..") && v != "."
}

func optStr(m map[string]any, keys ...string) *string {
	for _, k := range keys {
		if v, present := m[k]; present {
			if s, ok := v.(string); ok {
				return &s
			}
			return nil
		}
	}
	return nil
}

func parseRegistryAgents(raw string) ([]RegistryAgent, error) {
	var index struct {
		Agents *[]json.RawMessage `json:"agents"`
	}
	if err := json.Unmarshal([]byte(raw), &index); err != nil {
		return nil, agentErr(fmt.Sprintf("invalid registry index: %v", err))
	}
	if index.Agents == nil {
		return nil, agentErr("registry index missing agents array")
	}
	out := []RegistryAgent{}
	for _, a := range *index.Agents {
		var obj map[string]any
		if json.Unmarshal(a, &obj) != nil || obj == nil {
			continue
		}
		id, ok := str(obj, "id")
		if !ok {
			continue
		}
		agent := RegistryAgent{ID: id, Name: id, Version: "0.0.0", Platforms: platformsForEntry(a)}
		if s, ok := str(obj, "name"); ok {
			agent.Name = s
		}
		if s, ok := str(obj, "description"); ok {
			agent.Description = s
		}
		if s, ok := str(obj, "version"); ok {
			agent.Version = s
		}
		agent.License = optStr(obj, "license")
		agent.LicenseURL = optStr(obj, "license_url", "licenseUrl")
		agent.Repository = optStr(obj, "repository")
		out = append(out, agent)
	}
	return out, nil
}

// platformsForEntry keeps binary platform keys in index order.
func platformsForEntry(raw json.RawMessage) []string {
	platforms := []string{}
	var entry struct {
		Distribution map[string]json.RawMessage `json:"distribution"`
	}
	if json.Unmarshal(raw, &entry) != nil || entry.Distribution == nil {
		return platforms
	}
	if _, ok := entry.Distribution["npx"]; ok {
		platforms = append(platforms, "npx")
	}
	if _, ok := entry.Distribution["uvx"]; ok {
		platforms = append(platforms, "uvx")
	}
	if binary, ok := entry.Distribution["binary"]; ok {
		if keys, isObj, err := orderedObject(binary); err == nil && isObj {
			for _, k := range keys {
				platforms = append(platforms, k.key)
			}
		}
	}
	return platforms
}

func findRawAgent(raw, agentID string) map[string]any {
	var index struct {
		Agents []any `json:"agents"`
	}
	if json.Unmarshal([]byte(raw), &index) != nil {
		return nil
	}
	for _, a := range index.Agents {
		if obj, ok := a.(map[string]any); ok {
			if id, _ := str(obj, "id"); id == agentID {
				return obj
			}
		}
	}
	return nil
}

type registryCache struct {
	FetchedAt uint64 `json:"fetched_at"`
	Body      string `json:"body"`
}

func readRegistryCache(path string) (string, time.Duration, bool) {
	text, err := os.ReadFile(path)
	if err != nil {
		return "", 0, false
	}
	var c registryCache
	if json.Unmarshal(text, &c) != nil {
		return "", 0, false
	}
	now := uint64(time.Now().Unix())
	age := time.Duration(0)
	if now > c.FetchedAt {
		age = time.Duration(now-c.FetchedAt) * time.Second
	}
	return c.Body, age, true
}

func writeRegistryCache(path, body string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return platform.IOErr(fmt.Sprintf("could not create %s: %v", filepath.Dir(path), err))
	}
	text, err := jsonPretty(registryCache{FetchedAt: uint64(time.Now().Unix()), Body: body})
	if err != nil {
		return agentErr(fmt.Sprintf("could not encode cache: %v", err))
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		return platform.IOErr(fmt.Sprintf("could not write cache: %v", err))
	}
	return nil
}

func (r *ACPRegistry) fetchIndex() (string, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(r.IndexURL)
	if err != nil {
		return "", agentErr(fmt.Sprintf("registry fetch failed: %v", err))
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", agentErr(fmt.Sprintf("registry fetch HTTP %s", resp.Status))
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", agentErr(fmt.Sprintf("registry body: %v", err))
	}
	return string(body), nil
}
