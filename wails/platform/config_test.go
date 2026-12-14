package platform

// Port of the #[cfg(test)] block in src/config.rs.

import (
	"strings"
	"testing"
)

func TestRandomTokenIsValid(t *testing.T) {
	tok := RandomToken()
	if _, err := ParseToken(tok); len(tok) != 64 || err != nil {
		t.Fatal(tok, err)
	}
}

func TestRejectsReservedAndUnsafeTokens(t *testing.T) {
	for _, bad := range []string{"", "a;b", "a b", "a&t=b", "a=b", "a%20b", "a\r\nb", "tokén", "a,b", `"x"`, "g", "secret",
		strings.Repeat("a", MaxTokenLen+1)} {
		if _, err := ParseToken(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if _, err := ParseToken("abc123DEF"); err != nil {
		t.Fatal(err)
	}
}

func TestValidateChecksConfiguredToken(t *testing.T) {
	c := AuthConfig{Token: "a;b"}
	if c.Validate() == nil {
		t.Fatal("accepted a;b")
	}
	c.Token = "ab12"
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
}
