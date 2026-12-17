package preview

import (
	"strings"
	"testing"
)

func TestBridgeScriptIsWhatOrsoInjects(t *testing.T) {
	got := BridgeScript("capture()\nbridge()", []string{"http://127.0.0.1:7800"})
	want := "(() => {\nconst __orsoAppOrigins = [\"http://127.0.0.1:7800\"];\ncapture()\nbridge()\n})();"
	if got != want {
		t.Fatalf("%q", got)
	}
	if got := BridgeScript("", nil); !strings.Contains(got, "__orsoAppOrigins = [];") {
		t.Fatalf("no origins: %q", got)
	}
}

func TestBridgeGoesRightAfterTheHeadTag(t *testing.T) {
	cases := []struct{ in, want string }{
		{"<!doctype html><html><head><title>x</title></head></html>", "<!doctype html><html><head><script>B</script><title>x</title></head></html>"},
		{`<HEAD lang="en"><header>h</header>`, `<HEAD lang="en"><script>B</script><header>h</header>`},
		// <header> is not <head>; a page with the bridge already gets no second one.
		{"<body><header>h</header></body>", ""},
		{"<html><head><script>post('orso:preview')</script></head></html>", ""},
	}
	for _, c := range cases {
		got, ok := withBridge([]byte(c.in), "B")
		if c.want == "" {
			if ok {
				t.Errorf("%q: added %q", c.in, got)
			}
		} else if !ok || string(got) != c.want {
			t.Errorf("%q: got %q", c.in, got)
		}
	}
}

func TestAPageGetsExactlyOneBridge(t *testing.T) {
	script := BridgeScript(`post("orso:preview")`, []string{"http://127.0.0.1:7800"})
	once, ok := withBridge([]byte("<html><head></head><body></body></html>"), script)
	if !ok || strings.Count(string(once), "orso:preview") != 1 {
		t.Fatalf("%q", once)
	}
	if again, ok := withBridge(once, script); ok {
		t.Fatalf("a second bridge: %q", again)
	}
}
