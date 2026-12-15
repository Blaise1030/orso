// Package plugins is the port of src/plugins: the signed partner-plugin catalog, skill installs
// and the per-project install list.
package plugins

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// EnvVar is one variable an MCP server needs.
type EnvVar struct {
	Name   string `json:"name"`
	Label  string `json:"label"`
	Secret bool   `json:"secret"`
}

// McpSpec is {"transport":"stdio",package,env} or {"transport":"http",url,env}.
type McpSpec struct {
	Transport string   `json:"transport"`
	Package   *string  `json:"package,omitempty"`
	URL       *string  `json:"url,omitempty"`
	Env       []EnvVar `json:"env"`
}

type Partner struct {
	ReferralURL *string `json:"referral_url"`
	Disclosure  string  `json:"disclosure"`
}

type SkillRef struct {
	URL    string `json:"url"`
	Sha256 string `json:"sha256"`
}

// CatalogEntry mirrors services/plugins-api/src/catalog-types.ts; field order is serde's.
type CatalogEntry struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Category      string   `json:"category"`
	Summary       string   `json:"summary"`
	WhenToSuggest string   `json:"when_to_suggest"`
	Logo          string   `json:"logo"`
	Partner       *Partner `json:"partner"`
	Skill         SkillRef `json:"skill"`
	Mcp           *McpSpec `json:"mcp"`
	MinAppVersion string   `json:"min_app_version"`
}

// DecodePublicKey reads a raw 32-byte ed25519 key as base64; nil for anything else.
// shortcut: Rust also rejects 32 bytes that are not a curve point; here such a key just never
// verifies. Add the point check if a key ever comes from somewhere untrusted.
func DecodePublicKey(b64 string) ed25519.PublicKey {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil
	}
	return ed25519.PublicKey(b)
}

// compiledPublicKey is services/plugins-api/catalog-public-key.txt; nil while it is the placeholder.
const compiledPublicKeyText = "REPLACE_WITH_PRODUCTION_PUBLIC_KEY"

func CompiledPublicKey() ed25519.PublicKey { return DecodePublicKey(compiledPublicKeyText) }

// Verify checks a base64 ed25519 signature over the exact body bytes. Malformed input is false.
// shortcut: crypto/ed25519 is RFC 8032 verification; ed25519-dalek's verify_strict also rejects
// small-order keys and R. Only matters for a malicious key, which is compiled in.
func Verify(body []byte, sigB64 string, key ed25519.PublicKey) bool {
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sigB64))
	if err != nil || len(sig) != ed25519.SignatureSize || len(key) != ed25519.PublicKeySize {
		return false
	}
	return ed25519.Verify(key, body, sig)
}

// ValidID is ^[a-z0-9-]{1,40}$.
func ValidID(id string) bool {
	if len(id) < 1 || len(id) > 40 {
		return false
	}
	for _, b := range []byte(id) {
		if !(b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '-') {
			return false
		}
	}
	return true
}

// ParseEntries keeps the entries this app can show, in catalog order; unknown, malformed,
// badly named or too-new entries are skipped.
func ParseEntries(body, appVersion string) ([]CatalogEntry, error) {
	var doc struct {
		Schema  json.RawMessage
		Entries json.RawMessage
	}
	if err := json.Unmarshal([]byte(body), &doc); err != nil {
		return nil, errors.New("invalid catalog JSON: " + err.Error())
	}
	if string(doc.Schema) != "1" {
		return nil, errors.New("unsupported catalog schema")
	}
	var raw []json.RawMessage
	if json.Unmarshal(doc.Entries, &raw) != nil || len(doc.Entries) == 0 || doc.Entries[0] != '[' {
		return nil, errors.New("catalog entries is not an array")
	}
	app, appOK := parseSemver(appVersion)
	entries := []CatalogEntry{}
	for _, r := range raw {
		e, ok := parseEntry(r)
		if !ok || !ValidID(e.ID) {
			continue
		}
		// A build without a release version ("dev", from an unflagged go build) can't be compared: keep the entry.
		if min, ok := parseSemver(e.MinAppVersion); ok && (!appOK || compareSemver(min, app) <= 0) {
			entries = append(entries, e)
		}
	}
	return entries, nil
}

// parseEntry is serde's strict decode: required fields present and non-null, enums known.
func parseEntry(r json.RawMessage) (CatalogEntry, bool) {
	var w struct {
		ID, Name, Category, Summary, WhenToSuggest, Logo, MinAppVersion *string
		Partner                                                         *struct {
			ReferralURL *string `json:"referral_url"`
			Disclosure  *string
		}
		Skill *struct{ URL, Sha256 *string }
		Mcp   *struct {
			Transport, Package, URL *string
			Env                     *[]struct {
				Name, Label *string
				Secret      *bool
			}
		}
	}
	// encoding/json matches when_to_suggest only via tags; map the snake_case ones by hand.
	var snake struct {
		WhenToSuggest *string `json:"when_to_suggest"`
		MinAppVersion *string `json:"min_app_version"`
	}
	if json.Unmarshal(r, &w) != nil || json.Unmarshal(r, &snake) != nil {
		return CatalogEntry{}, false
	}
	w.WhenToSuggest, w.MinAppVersion = snake.WhenToSuggest, snake.MinAppVersion
	for _, p := range []*string{w.ID, w.Name, w.Category, w.Summary, w.WhenToSuggest, w.Logo, w.MinAppVersion} {
		if p == nil {
			return CatalogEntry{}, false
		}
	}
	switch *w.Category {
	case "email", "hosting", "analytics", "design":
	default:
		return CatalogEntry{}, false
	}
	if w.Skill == nil || w.Skill.URL == nil || w.Skill.Sha256 == nil {
		return CatalogEntry{}, false
	}
	e := CatalogEntry{ID: *w.ID, Name: *w.Name, Category: *w.Category, Summary: *w.Summary,
		WhenToSuggest: *w.WhenToSuggest, Logo: *w.Logo, MinAppVersion: *w.MinAppVersion,
		Skill: SkillRef{*w.Skill.URL, *w.Skill.Sha256}}
	if w.Partner != nil {
		if w.Partner.Disclosure == nil {
			return CatalogEntry{}, false
		}
		e.Partner = &Partner{w.Partner.ReferralURL, *w.Partner.Disclosure}
	}
	if m := w.Mcp; m != nil {
		if m.Transport == nil || m.Env == nil {
			return CatalogEntry{}, false
		}
		spec := &McpSpec{Transport: *m.Transport, Env: []EnvVar{}}
		switch {
		case *m.Transport == "stdio" && m.Package != nil:
			spec.Package = m.Package
		case *m.Transport == "http" && m.URL != nil:
			spec.URL = m.URL
		default:
			return CatalogEntry{}, false
		}
		for _, v := range *m.Env {
			if v.Name == nil || v.Label == nil || v.Secret == nil {
				return CatalogEntry{}, false
			}
			spec.Env = append(spec.Env, EnvVar{*v.Name, *v.Label, *v.Secret})
		}
		e.Mcp = spec
	}
	return e, true
}

type semver struct {
	nums [3]uint64
	pre  []string
}

// parseSemver accepts MAJOR.MINOR.PATCH[-pre][+build] like the semver crate (no leading zeros).
func parseSemver(s string) (semver, bool) {
	var v semver
	s, _, _ = strings.Cut(s, "+")
	core, pre, hasPre := strings.Cut(s, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		if !numeric(p) {
			return v, false
		}
		v.nums[i], _ = strconv.ParseUint(p, 10, 64)
	}
	if hasPre {
		v.pre = strings.Split(pre, ".")
		for _, id := range v.pre {
			if id == "" {
				return v, false
			}
		}
	}
	return v, true
}

func numeric(p string) bool {
	if p == "" || (len(p) > 1 && p[0] == '0') {
		return false
	}
	_, err := strconv.ParseUint(p, 10, 64)
	return err == nil
}

func compareSemver(a, b semver) int {
	for i := range a.nums {
		if a.nums[i] != b.nums[i] {
			if a.nums[i] < b.nums[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case len(a.pre) == 0 && len(b.pre) == 0:
		return 0
	case len(a.pre) == 0:
		return 1
	case len(b.pre) == 0:
		return -1
	}
	for i := 0; i < len(a.pre) && i < len(b.pre); i++ {
		x, y := a.pre[i], b.pre[i]
		xn, yn := numeric(x), numeric(y)
		switch {
		case x == y:
			continue
		case xn && yn:
			xi, _ := strconv.ParseUint(x, 10, 64)
			yi, _ := strconv.ParseUint(y, 10, 64)
			if xi < yi {
				return -1
			}
			return 1
		case xn:
			return -1
		case yn:
			return 1
		case x < y:
			return -1
		default:
			return 1
		}
	}
	return len(a.pre) - len(b.pre)
}
