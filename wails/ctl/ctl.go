// Package ctl is `orso ctl` (src/ctl.rs): app state for the agent in an orso chat. It posts the
// session's hook token to /api/ctl/* and prints the daemon's JSON answer. `guide` and `docs`
// are answered here, with text built into the app.
package ctl

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Blaise1030/orso/wails/assistant"
	"github.com/Blaise1030/orso/wails/preview"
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
	{"screenshot", "A PNG of a preview page (" + screenshotFlags + "): prints its path and size."},
	{"navigate", "Open a page of the site in the preview (--path /blog)."},
	{"click", "Click an element in the preview, with a pointer the person sees (--selector CSS)."},
	{"hover", "Move the pointer onto an element in the preview (--selector CSS)."},
	{"type", "Click a field in the preview and type into it (--selector CSS --text TEXT)."},
	{guideCmd, "How to do one kind of work in orso, as text (" + guideTopics + ")."},
	{docsCmd, "Where to read orso's help docs, as Markdown."},
}

const guideCmd = "guide"

const docsCmd = "docs"

const docsText = `Orso's help docs are on its website, as Markdown:
- https://projectorso.cc/llms.txt lists every article, with what it covers.
- https://projectorso.cc/help/<article>.md is one article, such as https://projectorso.cc/help/share-a-preview.md.
Give the person the page without .md: https://projectorso.cc/help/share-a-preview/`

var guideTopics = strings.Join(assistant.GuideTopics(), "|")

const screenshotFlags = "--path /about, default /; --device desktop|tablet|mobile, default desktop"

// usageError is a bad argument: exit 2, like the CLI's own usage errors.
type usageError struct{ error }

// IsCommand reports whether name is a ctl subcommand (its route is the same name; guide and docs have none).
func IsCommand(name string) bool {
	for _, c := range Commands {
		if c.Name == name {
			return true
		}
	}
	return false
}

// RequestFor is the endpoint URL and JSON body for cmd: {project, token} plus cmd's own fields.
func RequestFor(cmd, base, project, token string, fields map[string]string) (string, []byte) {
	all := map[string]string{"project": project, "token": token}
	for k, v := range fields {
		all[k] = v
	}
	body, _ := json.Marshal(all)
	return strings.TrimRight(base, "/") + "/api/ctl/" + cmd, body
}

// Run runs cmd with its arguments and the process environment, and returns the exit code.
func Run(cmd string, args []string) int {
	return RunWith(cmd, args, os.LookupEnv, os.Stdout, os.Stderr)
}

// RunWith reads ORSO_* through lookup: pretty JSON on stdout, errors on stderr.
func RunWith(cmd string, args []string, lookup func(string) (string, bool), stdout, stderr io.Writer) int {
	// An agent finding its way (`ctl --help`, `ctl help`, a mistyped name) gets every command.
	if !IsCommand(cmd) {
		w, code := stdout, 0
		if cmd != "--help" && cmd != "-h" && cmd != "help" {
			fmt.Fprintf(stderr, "orso ctl: unknown command %q\n\n", cmd)
			w, code = stderr, 2
		}
		fmt.Fprintln(w, "Usage: \"$ORSO_HOOK_EXE\" ctl <command> [OPTIONS]  (prints JSON)\n\nCommands:")
		for _, c := range Commands {
			fmt.Fprintf(w, "  %-16s %s\n", c.Name, c.Help)
		}
		return code
	}
	if cmd == guideCmd {
		return printGuide(args, stdout, stderr)
	}
	if cmd == docsCmd {
		if len(args) > 0 && args[0] != "--help" && args[0] != "-h" {
			fmt.Fprintln(stderr, "orso ctl: usage: orso ctl docs")
			return 2
		}
		fmt.Fprintln(stdout, docsText)
		return 0
	}
	out, err := call(cmd, args, lookup)
	if errors.Is(err, flag.ErrHelp) {
		flags := screenshotFlags
		if cmd == "navigate" {
			flags = "--path /a/page"
		} else if cmd != "screenshot" {
			flags = "--selector CSS (one visible element)" + map[bool]string{true: "; --text TEXT", false: ""}[cmd == "type"]
		}
		fmt.Fprintf(stdout, "Usage: orso ctl %s [OPTIONS]\n\nOptions: %s\n", cmd, flags)
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "orso ctl: %v\n", err)
		if errors.As(err, new(usageError)) {
			return 2
		}
		return 1
	}
	fmt.Fprintln(stdout, out)
	return 0
}

// printGuide prints one topic of the assistant's guide. It needs no session and sends nothing.
func printGuide(args []string, stdout, stderr io.Writer) int {
	usage := "usage: orso ctl guide " + guideTopics
	if len(args) == 1 {
		if text, ok := assistant.GuideTopic(args[0]); ok {
			fmt.Fprintln(stdout, text)
			return 0
		}
		if args[0] == "--help" || args[0] == "-h" {
			fmt.Fprintln(stdout, usage)
			return 0
		}
	}
	fmt.Fprintln(stderr, "orso ctl: "+usage)
	return 2
}

// call is what cmd prints on success (pretty JSON), or the one sentence to print on failure.
// Nothing is sent without the session's ORSO_* variables.
func call(cmd string, args []string, lookup func(string) (string, bool)) (string, error) {
	fields, err := parseArgs(cmd, args)
	if err != nil {
		return "", err
	}
	base, ok1 := lookup("ORSO_URL")
	project, ok2 := lookup("ORSO_PROJECT")
	token, ok3 := lookup("ORSO_HOOK_TOKEN")
	if !ok1 || !ok2 || !ok3 {
		return "", errors.New(NotInSession)
	}
	url, body := RequestFor(cmd, base, project, token, fields)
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

// parseArgs checks cmd's arguments before anything is sent: only screenshot takes any, and its
// page and size are checked by the daemon's own rule.
func parseArgs(cmd string, args []string) (map[string]string, error) {
	unexpected := func(arg string) error { return usageError{fmt.Errorf("unexpected argument '%s' found", arg)} }
	if slices.Contains(preview.ActKinds, cmd) {
		return parseActArgs(cmd, args)
	}
	if cmd == "navigate" {
		fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		path := fs.String("path", "", "")
		if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
			return nil, err
		} else if err != nil {
			return nil, usageError{err}
		}
		if fs.NArg() > 0 || *path == "" {
			return nil, usageError{errors.New("usage: orso ctl navigate --path /blog")}
		}
		p, _, err := preview.ShotTarget(*path, "")
		if err != nil {
			return nil, usageError{err}
		}
		return map[string]string{"path": p}, nil
	}
	if cmd != "screenshot" {
		if len(args) > 0 {
			return nil, unexpected(args[0])
		}
		return nil, nil
	}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	path := fs.String("path", "/", "")
	device := fs.String("device", "desktop", "")
	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		return nil, err
	} else if err != nil {
		return nil, usageError{err}
	}
	if fs.NArg() > 0 {
		return nil, unexpected(fs.Arg(0))
	}
	p, d, err := preview.ShotTarget(*path, *device)
	if err != nil {
		return nil, usageError{err}
	}
	return map[string]string{"path": p, "device": d}, nil
}

// parseActArgs: click and hover take --selector, type also --text; checked by the daemon's rule.
func parseActArgs(cmd string, args []string) (map[string]string, error) {
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	selector := fs.String("selector", "", "")
	text := fs.String("text", "", "")
	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		return nil, err
	} else if err != nil {
		return nil, usageError{err}
	}
	if fs.NArg() > 0 {
		return nil, usageError{fmt.Errorf("unexpected argument '%s' found", fs.Arg(0))}
	}
	if err := preview.ActTarget(cmd, *selector, *text); err != nil {
		return nil, usageError{err}
	}
	fields := map[string]string{"selector": *selector}
	if cmd == "type" {
		fields["text"] = *text
	}
	return fields, nil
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
