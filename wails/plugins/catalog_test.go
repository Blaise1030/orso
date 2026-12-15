package plugins

// Ports of the src/plugins/catalog.rs unit tests.

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

const testPublicKey = "bdi1Neu2lTdkBWrx92oOtsu0tg/nrFvla+lY3HANQ68=" // services/plugins-api/test/fixtures

func signingKey(seed byte) ed25519.PrivateKey {
	return ed25519.NewKeyFromSeed(bytes.Repeat([]byte{seed}, 32))
}

func sign(k ed25519.PrivateKey, body []byte) string {
	return base64.StdEncoding.EncodeToString(ed25519.Sign(k, body))
}

func entry(id string) map[string]any {
	return map[string]any{
		"id": id, "name": "N", "category": "email", "summary": "s",
		"when_to_suggest": "w", "logo": "l.svg",
		"partner":         map[string]any{"referral_url": "https://x.test", "disclosure": "d"},
		"skill":           map[string]any{"url": "https://x.test/s.md", "sha256": "ab"},
		"mcp":             map[string]any{"transport": "stdio", "package": "pkg", "env": []any{}},
		"min_app_version": "0.1.0",
	}
}

func doc(entries ...map[string]any) string {
	b, _ := json.Marshal(map[string]any{"schema": 1, "generated_at": "now", "entries": entries})
	return string(b)
}

func ids(t *testing.T, body string) []string {
	entries, err := ParseEntries(body, "0.1.20")
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, e := range entries {
		out = append(out, e.ID)
	}
	return out
}

func TestDecodePublicKeyCases(t *testing.T) {
	if DecodePublicKey("REPLACE_WITH_PRODUCTION_PUBLIC_KEY") != nil || DecodePublicKey("") != nil ||
		DecodePublicKey(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 31))) != nil ||
		DecodePublicKey(testPublicKey) == nil {
		t.Fatal()
	}
}

func TestCompiledKeyIsStillThePlaceholder(t *testing.T) {
	if CompiledPublicKey() != nil {
		t.Fatal()
	}
}

func TestVerifyCases(t *testing.T) {
	k := signingKey(7)
	vk := k.Public().(ed25519.PublicKey)
	body := []byte(`{"schema":1}`)
	sig := sign(k, body)
	flipped := append([]byte{}, body...)
	flipped[0] ^= 1
	if !Verify(body, sig, vk) || Verify(flipped, sig, vk) || Verify(body, "!!", vk) || Verify(body, sign(signingKey(8), body), vk) {
		t.Fatal()
	}
}

func TestValidIDCases(t *testing.T) {
	if !ValidID("resend") || !ValidID("a-1") || ValidID("Bad!") || ValidID("") ||
		ValidID(strings.Repeat("a", 41)) || !ValidID(strings.Repeat("a", 40)) {
		t.Fatal()
	}
}

func TestParsesTwoEntriesInOrder(t *testing.T) {
	if got := ids(t, doc(entry("one"), entry("two"))); strings.Join(got, ",") != "one,two" {
		t.Fatal(got)
	}
}

func TestRejectsBadDocuments(t *testing.T) {
	for _, body := range []string{`{"schema": 2, "entries": []}`, `{"schema": 1, "entries": {}}`, "not json"} {
		if _, err := ParseEntries(body, "0.1.20"); err == nil {
			t.Error(body)
		}
	}
}

func TestUnknownCategorySkipsOnlyThatEntry(t *testing.T) {
	bad := entry("two")
	bad["category"] = "payments"
	if got := ids(t, doc(entry("one"), bad, entry("three"))); strings.Join(got, ",") != "one,three" {
		t.Fatal(got)
	}
}

func TestSkipsMissingFieldTransportAndBadID(t *testing.T) {
	noSummary := entry("a")
	delete(noSummary, "summary")
	sse := entry("b")
	sse["mcp"].(map[string]any)["transport"] = "sse"
	if got := ids(t, doc(noSummary, sse, entry("Bad!"))); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestMinAppVersionGatesEntries(t *testing.T) {
	with := func(v string) []string {
		e := entry("x")
		e["min_app_version"] = v
		return ids(t, doc(e))
	}
	if len(with("99.0.0")) != 0 || strings.Join(with("0.1.20"), ",") != "x" || len(with("1.2")) != 0 {
		t.Fatal()
	}
}

// Go-only: an unflagged build reports platform.Version "dev"; its catalog keeps every entry.
func TestDevBuildSkipsTheAppVersionFilter(t *testing.T) {
	e := entry("x")
	e["min_app_version"] = "99.0.0"
	got, err := ParseEntries(doc(e), "dev")
	if err != nil || len(got) != 1 || got[0].ID != "x" {
		t.Fatal(got, err)
	}
}

func TestPartnerMayBeNullOrEmpty(t *testing.T) {
	none := entry("a")
	none["partner"] = nil
	empty := entry("b")
	empty["partner"] = map[string]any{"referral_url": nil, "disclosure": ""}
	got, err := ParseEntries(doc(none, empty), "0.1.20")
	if err != nil || len(got) != 2 || got[0].Partner != nil {
		t.Fatal(got, err)
	}
}

// Go-only: the wire shape matches serde's (null partner/mcp, tagged mcp).
func TestEntrySerialisesLikeSerde(t *testing.T) {
	got, _ := ParseEntries(doc(entry("a")), "0.1.20")
	b, _ := json.Marshal(got[0])
	want := `{"id":"a","name":"N","category":"email","summary":"s","when_to_suggest":"w","logo":"l.svg","partner":{"referral_url":"https://x.test","disclosure":"d"},"skill":{"url":"https://x.test/s.md","sha256":"ab"},"mcp":{"transport":"stdio","package":"pkg","env":[]},"min_app_version":"0.1.0"}`
	if string(b) != want {
		t.Fatal(string(b))
	}
}
