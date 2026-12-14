package platform

// Port of the parts of src/config.rs other modules need at runtime: the auth token rules, the
// runtime dir and resolving gh. The full serve Config belongs to the daemon's entry point.

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// MaxTokenLen is the longest accepted explicit token.
const MaxTokenLen = 128

// ParseToken accepts non-empty hex of at most MaxTokenLen chars: the random default's alphabet,
// so it is safe in URLs and cookies.
func ParseToken(s string) (string, error) {
	ok := s != "" && len(s) <= MaxTokenLen
	for i := 0; ok && i < len(s); i++ {
		c := s[i]
		ok = '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
	}
	if !ok {
		return "", fmt.Errorf("token must be 1-%d hex characters (0-9, a-f), so it is safe in URLs and cookies", MaxTokenLen)
	}
	return s, nil
}

// RandomToken is 32 random bytes, hex-encoded.
func RandomToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// ResolveToken fills in the token: an explicit one, else a random one. With noAuth no token is
// generated ("" = none).
func ResolveToken(noAuth bool, token string) string {
	if noAuth || token != "" {
		return token
	}
	return RandomToken()
}

// AuthConfig is what the Host and token middleware read from the serve config.
type AuthConfig struct {
	Origin string // hosted PWA origin allowed via the Host allowlist; "" = none
	NoAuth bool
	Token  string // "" only when NoAuth
}

// Validate rejects a configured token that is not URL/cookie safe.
func (c AuthConfig) Validate() error {
	if c.Token == "" {
		return nil
	}
	_, err := ParseToken(c.Token)
	return err
}

// DefaultRuntimeDir is where managed runtimes live: ORSO_RUNTIME_DIR, else the per-user data
// dir (~/Library/Application Support/orso/runtimes on macOS).
func DefaultRuntimeDir() string {
	if d := os.Getenv("ORSO_RUNTIME_DIR"); d != "" {
		return d
	}
	home := os.Getenv("HOME")
	if home == "" {
		home = "."
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library/Application Support/orso/runtimes")
	}
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "orso/runtimes")
	}
	return filepath.Join(home, ".local/share/orso/runtimes")
}

// ResolveGh resolves gh against PATH so git's credential helper gets an absolute path. A path
// with a "/" is kept; an unresolvable name is returned unchanged.
func ResolveGh(gh string) string {
	if gh == "" || strings.Contains(gh, "/") {
		return gh
	}
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		c := filepath.Join(d, gh)
		if fi, err := os.Stat(c); err == nil && fi.Mode().IsRegular() {
			return c
		}
	}
	return gh
}

// HookExePath is the executable chat agents run as `$ORSO_HOOK_EXE ctl …`: hookExe, else the
// running binary.
func HookExePath(hookExe string) string {
	if hookExe != "" {
		return hookExe
	}
	if exe, err := os.Executable(); err == nil {
		return exe
	}
	return "orso"
}
