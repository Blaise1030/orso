package preview

// Ports of tests/ctl.rs preview_status_value cases and the ctl case of tests/preview/devserver.rs.

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

// Port of tests/ctl.rs::preview_status_reports_devserver_port_and_path.
func TestPreviewStatusReportsDevserverPortAndPath(t *testing.T) {
	e := newCtlEnv(t)
	p, _ := e.reg.Get(e.project)
	body := must(json.Marshal(map[string]string{"project": e.project, "token": "hook-secret"}))
	s, v := e.send("POST", "/api/ctl/preview-status", body, nil)
	want := map[string]any{"devserver": "starting", "port": float64(p.Port), "previewPath": "/"}
	if s != 200 || !reflect.DeepEqual(v, want) {
		t.Fatal(s, v)
	}
}

// Port of tests/ctl.rs::preview_status_of_unknown_project_is_enoent.
func TestPreviewStatusOfAnUnknownProjectIsEnoent(t *testing.T) {
	e := newCtlEnv(t)
	_, err := (&Service{Projects: e.reg}).PreviewStatus("nope")
	if pe, ok := err.(*platform.Error); !ok || pe.Status != 404 {
		t.Fatal(err)
	}
}

// Port of tests/preview/devserver.rs::ctl_preview_status_carries_the_crash_output_until_a_restart.
func TestCtlPreviewStatusMessageCarriesTheCrashOutputUntilARestart(t *testing.T) {
	e := newDevEnv(t, script(scriptFlaky))
	svc := &Service{Projects: e.reg, DevServers: e.d}
	w := e.watch()
	e.create("site")
	w.status("site", "crashed")
	v := must(svc.PreviewStatus("site"))
	if m, _ := v["message"].(string); v["devserver"] != "crashed" || !strings.Contains(m, "not yet") {
		t.Fatal(v)
	}
	writeFile(t, e.file("site", "ok"), "")
	must(0, e.d.Start("site"))
	w.status("site", "ready")
	v = must(svc.PreviewStatus("site"))
	if _, ok := v["message"]; v["devserver"] != "ready" || ok {
		t.Fatal(v)
	}
}
