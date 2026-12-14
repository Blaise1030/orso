// Package ctl is `orso ctl` (src/ctl.rs): app state for the agent in an orso chat. It posts the
// session's hook token to /api/ctl/* and prints the daemon's JSON answer.
package ctl

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// NotInSession is the one sentence printed when the ORSO_* session variables are missing.
const NotInSession = "run this inside a orso agent session"

// ScreenshotNote is printed with every screenshot: the capture redraws the page, it is not a
// browser screenshot.
const ScreenshotNote = "approximate: backgrounds, fonts and pseudo-elements may be missing"

// Commands are the `orso ctl` subcommands, in help order, with their one-line help.
var Commands = []struct{ Name, Help string }{
	{"preview-status", "Preview state: devserver starting / ready / crashed, port, preview path."},
	{"restart-preview", "Restart the preview's dev server (after a crash), then print its state."},
	{"change-status", "The active change, unsaved edits, and other open changes."},
	{"refresh-preview", "Remount the preview iframe in the app UI."},
	{"refresh-content", "Reload Content collections, entry lists, and the open entry in the app UI."},
	{"screenshot", "A PNG of the preview's home page at desktop size: prints its path and size."},
}

// IsCommand reports whether name is a ctl subcommand (its route is the same name).
func IsCommand(name string) bool {
	for _, c := range Commands {
		if c.Name == name {
			return true
		}
	}
	return false
}

// RequestFor is the endpoint URL and JSON body for cmd.
func RequestFor(cmd, base, project, token string) (string, []byte) {
	body, _ := json.Marshal(struct {
		Project string `json:"project"`
		Token   string `json:"token"`
	}{project, token})
	return strings.TrimRight(base, "/") + "/api/ctl/" + cmd, body
}

// Run runs cmd with the process environment and returns the exit code.
func Run(cmd string) int {
	return RunWith(cmd, os.LookupEnv, os.Stdout, os.Stderr)
}

// RunWith reads ORSO_* through lookup: pretty JSON on stdout, errors on stderr.
func RunWith(cmd string, lookup func(string) (string, bool), stdout, stderr io.Writer) int {
	out, err := call(cmd, lookup)
	if err != nil {
		fmt.Fprintf(stderr, "orso ctl: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, out)
	return 0
}

// call is what cmd prints on success (pretty JSON), or the one sentence to print on failure.
// Nothing is sent without the session's ORSO_* variables.
func call(cmd string, lookup func(string) (string, bool)) (string, error) {
	base, ok1 := lookup("ORSO_URL")
	project, ok2 := lookup("ORSO_PROJECT")
	token, ok3 := lookup("ORSO_HOOK_TOKEN")
	if !ok1 || !ok2 || !ok3 {
		return "", errors.New(NotInSession)
	}
	url, body := RequestFor(cmd, base, project, token)
	answer, err := send(url, body)
	if err != nil {
		return "", err
	}
	if cmd == "screenshot" {
		answer = withNote(answer)
	}
	var out bytes.Buffer
	if json.Indent(&out, answer, "", "  ") != nil {
		return "null", nil
	}
	return out.String(), nil
}

func send(url string, body []byte) (json.RawMessage, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	res, err := client.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("cannot reach orso: %v", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if !json.Valid(raw) {
		raw = []byte("null")
	}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return raw, nil
	}
	var e struct {
		Error struct {
			Message *string `json:"message"`
		} `json:"error"`
	}
	msg := "request failed"
	if json.Unmarshal(raw, &e) == nil && e.Error.Message != nil {
		msg = *e.Error.Message
	}
	return nil, fmt.Errorf("%s (%d %s)", msg, res.StatusCode, http.StatusText(res.StatusCode))
}

// withNote sets "note" on a JSON object, keeping the daemon's key order (serde preserve_order:
// an existing key keeps its place). Anything else is returned unchanged.
func withNote(raw json.RawMessage) json.RawMessage {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return raw
	}
	var keys []string
	vals := map[string]json.RawMessage{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return raw
		}
		k := tok.(string)
		var v json.RawMessage
		if dec.Decode(&v) != nil {
			return raw
		}
		if _, seen := vals[k]; !seen {
			keys = append(keys, k)
		}
		vals[k] = v
	}
	note, _ := json.Marshal(ScreenshotNote)
	if _, seen := vals["note"]; !seen {
		keys = append(keys, "note")
	}
	vals["note"] = note
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		b.Write(kb)
		b.WriteByte(':')
		b.Write(vals[k])
	}
	b.WriteByte('}')
	return b.Bytes()
}
