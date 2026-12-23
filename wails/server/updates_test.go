package server

import (
	"net/http"
	"testing"

	"github.com/Blaise1030/orso/wails/updates"
)

// F4.4: restarting to update needs the daemon's token.
func TestUpdateRestartNeedsTheToken(t *testing.T) {
	d := newDaemon(t, func(c *Config) {
		c.Updates = &updates.Deps{Version: "0.1.0", Arch: "aarch64", Quit: func() { t.Error("Orso quit") }}
	})
	for name, header := range map[string]map[string]string{"no token": nil, "a wrong token": {"Authorization": "Bearer nope"}} {
		if res := do(d, "POST", "/api/updates/restart", header); res.StatusCode != http.StatusUnauthorized || errorCode(t, res) != "UNAUTH" {
			t.Fatalf("with %s: %d, want 401 UNAUTH", name, res.StatusCode)
		}
	}
	// With it the request reaches the updater, which has nothing to install.
	auth := map[string]string{"Authorization": "Bearer " + token}
	if res := do(d, "POST", "/api/updates/restart", auth); res.StatusCode != http.StatusConflict {
		t.Fatalf("with the token: %d, want 409", res.StatusCode)
	}
	if res := do(d, "GET", "/api/updates", auth); res.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/updates: %d, want 200", res.StatusCode)
	}
}
