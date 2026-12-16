package platform

// F7.1 (#365): with auth on but no token configured, every protected route is refused, so an
// empty `?t=`, `Bearer ` or session cookie can never match an empty token.

import "testing"

func TestAuthWithNoConfiguredTokenRefusesEvenAnEmptyToken(t *testing.T) {
	h := app(false, "", "")
	for _, c := range []struct{ uri, header, value string }{
		{"/api/nope?t=", "", ""},
		{"/api/nope", "Authorization", "Bearer "},
		{"/api/nope", "Cookie", SessionCookie + "="},
	} {
		w := serve(h, "localhost", c.uri, c.header, c.value)
		if w.Code != 401 || errCode(t, w) != "UNAUTH" {
			t.Errorf("%s %s=%q: %d %s; want 401 UNAUTH", c.uri, c.header, c.value, w.Code, w.Body)
		}
	}
}
