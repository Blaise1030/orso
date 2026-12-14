package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// rustRoutes is every route of src/http/mod.rs router(), with sample path values.
var rustRoutes = []struct{ method, path string }{
	{"GET", "/api/health"},
	{"GET", "/api/content/collections"},
	{"POST", "/api/content/preview-path"},
	{"GET", "/api/content/entries"},
	{"POST", "/api/content/entry/rename"},
	{"POST", "/api/content/entry/impact"},
	{"POST", "/api/content/entry/translation"},
	{"GET", "/api/design"},
	{"PUT", "/api/design"},
	{"GET", "/api/settings"},
	{"PUT", "/api/settings"},
	{"GET", "/api/content/history"},
	{"GET", "/api/content/history/abc"},
	{"GET", "/api/content/entry"},
	{"POST", "/api/content/entry"},
	{"PUT", "/api/content/entry"},
	{"DELETE", "/api/content/entry"},
	{"GET", "/api/projects"},
	{"POST", "/api/projects"},
	{"POST", "/api/github/clone"},
	{"GET", "/api/github/status"},
	{"POST", "/api/github/device"},
	{"POST", "/api/github/device/poll"},
	{"POST", "/api/github/signout"},
	{"GET", "/api/github/repos"},
	{"GET", "/api/plugins/catalog"},
	{"GET", "/api/projects/site/media/default"},
	{"POST", "/api/projects/site/media/default"},
	{"DELETE", "/api/projects/site/media/default"},
	{"GET", "/api/projects/site/plugins"},
	{"POST", "/api/projects/site/plugins/acme"},
	{"DELETE", "/api/projects/site/plugins/acme"},
	{"GET", "/api/setup/status"},
	{"POST", "/api/setup/dismiss"},
	{"POST", "/api/setup/terminal"},
	{"PUT", "/api/setup/assistant-order"},
	{"GET", "/api/setup/rail-order"},
	{"PUT", "/api/setup/rail-order"},
	{"GET", "/api/setup/keybindings"},
	{"PUT", "/api/setup/keybindings"},
	{"GET", "/api/setup/features"},
	{"PUT", "/api/setup/features"},
	{"GET", "/api/setup/tours"},
	{"POST", "/api/setup/tours"},
	{"GET", "/api/setup/runtimes"},
	{"POST", "/api/setup/runtimes/site/download"},
	{"POST", "/api/setup/runtimes/site/cancel"},
	{"POST", "/api/setup/runtimes/site/retry"},
	{"POST", "/api/setup/providers/site/verify"},
	{"GET", "/api/setup/providers/site/sign-in"},
	{"POST", "/api/setup/providers/site/sign-in"},
	{"POST", "/api/setup/providers/site/sign-in/code"},
	{"POST", "/api/setup/providers/site/cancel"},
	{"POST", "/api/setup/providers/site/sign-out"},
	{"GET", "/api/setup/acp-registry"},
	{"POST", "/api/setup/acp-registry/site/add"},
	{"POST", "/api/setup/agents/local"},
	{"DELETE", "/api/setup/agents/site"},
	{"DELETE", "/api/projects/site"},
	{"PATCH", "/api/projects/site"},
	{"POST", "/api/projects/site/protection-hint/dismiss"},
	{"POST", "/api/projects/site/init"},
	{"GET", "/api/projects/site/deploy"},
	{"GET", "/api/projects/site/deploy-url"},
	{"GET", "/api/projects/site/reviews"},
	{"GET", "/api/projects/site/reviews/assets"},
	{"GET", "/api/projects/site/reviews/1"},
	{"GET", "/api/projects/site/reviews/1/diff"},
	{"GET", "/api/projects/site/reviews/1/preview"},
	{"GET", "/api/projects/site/reviews/1/conversation"},
	{"POST", "/api/projects/site/reviews/1/comments"},
	{"POST", "/api/projects/site/reviews/1/decision"},
	{"POST", "/api/projects/site/reviews/1/review-with-shots"},
	{"POST", "/api/projects/site/devserver/restart"},
	{"GET", "/api/projects/site/preview"},
	{"POST", "/api/projects/site/screenshots/r1"},
	{"GET", "/api/projects/site/pins"},
	{"POST", "/api/projects/site/pins"},
	{"PATCH", "/api/projects/site/pins/1"},
	{"DELETE", "/api/projects/site/pins/1"},
	{"GET", "/preview/site"},
	{"GET", "/preview/site/"},
	{"GET", "/preview/site/x"},
	{"GET", "/api/chat/providers"},
	{"GET", "/api/chat/providers/claude/models"},
	{"GET", "/api/chat/site"},
	{"POST", "/api/chat/site"},
	{"GET", "/api/chat/site/c1"},
	{"DELETE", "/api/chat/site/c1"},
	{"POST", "/api/chat/site/c1/start"},
	{"GET", "/api/chat/site/c1/stream"},
	{"POST", "/api/chat/site/c1/message"},
	{"POST", "/api/chat/site/c1/stop"},
	{"POST", "/api/chat/site/c1/approve"},
	{"GET", "/api/chat/site/c1/models"},
	{"POST", "/api/chat/site/c1/model"},
	{"POST", "/api/chat/site/attachments"},
	{"GET", "/api/chat/site/attachments/a.png"},
	{"POST", "/api/ctl/preview-status"},
	{"POST", "/api/ctl/restart-preview"},
	{"POST", "/api/ctl/change-status"},
	{"POST", "/api/ctl/refresh-preview"},
	{"POST", "/api/ctl/refresh-content"},
	{"POST", "/api/ctl/screenshot"},
	{"GET", "/ws/events"},
	{"GET", "/ws/terminal"},
	{"GET", "/api/checkpoints"},
	{"GET", "/api/checkpoints/abc/diff"},
	{"POST", "/api/checkpoints/abc/restore"},
	{"GET", "/api/changes"},
	{"POST", "/api/changes"},
	{"GET", "/api/changes/active"},
	{"POST", "/api/changes/leave"},
	{"POST", "/api/changes/update"},
	{"GET", "/api/changes/conflicts"},
	{"GET", "/api/changes/conflicts/site"},
	{"GET", "/api/changes/conflicts/site/previews"},
	{"GET", "/api/changes/conflicts/site/previews/page"},
	{"POST", "/api/changes/conflicts/site/choice"},
	{"POST", "/api/changes/conflicts/site/finish"},
	{"POST", "/api/changes/conflicts/site/abandon"},
	{"GET", "/api/changes/conflicts/site/sync"},
	{"POST", "/api/changes/conflicts/site/sync"},
	{"POST", "/api/changes/conflicts/site/sync/c1/end"},
	{"DELETE", "/api/changes/content-x"},
	{"POST", "/api/changes/content-x/switch"},
	{"POST", "/api/changes/content-x/share"},
	{"GET", "/api/changes/content-x/status"},
	{"GET", "/api/changes/content-x/edits"},
	{"GET", "/api/branch-diff"},
	{"GET", "/api/changes/sync"},
	{"GET", "/api/changes/live"},
	{"GET", "/api/docs/branch-protection"},
	{"POST", "/api/changes/content-x/cleanup"},
	{"POST", "/api/changes/content-x/ready"},
	{"POST", "/api/changes/content-x/draft"},
	{"POST", "/api/changes/content-x/publish"},
	{"GET", "/api/tree"},
	{"GET", "/api/file"},
}

// Every Rust route reaches a handler: none falls through to the shell's 404 or the 405.
func TestEveryRustRouteIsServed(t *testing.T) {
	srv := httptest.NewServer(newDaemon(t, nil).Handler)
	defer srv.Close()
	client := srv.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	for _, r := range rustRoutes {
		req, _ := http.NewRequest(r.method, srv.URL+r.path, strings.NewReader("{}"))
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", r.method, r.path, err)
		}
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode == 405 || (res.StatusCode == 404 && strings.Contains(string(body), `"route not found"`)) {
			t.Errorf("%s %s: %d %s", r.method, r.path, res.StatusCode, body)
		}
	}
}
