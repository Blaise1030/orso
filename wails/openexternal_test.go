package main

import "testing"

func TestExternalURLAddsTheDaemonTokenOnlyToDaemonPages(t *testing.T) {
	daemonOrigin, daemonToken = "http://127.0.0.1:7800", "tok"
	t.Cleanup(func() { daemonOrigin, daemonToken = "", "" })
	cases := map[string]string{
		"http://127.0.0.1:7800/projects/x":    "http://127.0.0.1:7800/projects/x?t=tok",
		"http://127.0.0.1:7800/p?t=other":     "http://127.0.0.1:7800/p?t=other",
		"http://127.0.0.1:51234/?preview=abc": "http://127.0.0.1:51234/?preview=abc",
		"https://github.com/acme/site/pull/1": "https://github.com/acme/site/pull/1",
		"mailto:hi@example.com":               "mailto:hi@example.com",
		"file:///etc/passwd":                  "",
		"javascript:alert(1)":                 "",
	}
	for in, want := range cases {
		if got := externalURL(in); got != want {
			t.Errorf("externalURL(%q) = %q, want %q", in, got, want)
		}
	}
}
