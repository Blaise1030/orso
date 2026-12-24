// Command orso is the daemon's CLI (src/main.rs): serve, ctl, init and the hidden git-shim.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Blaise1030/orso/wails/ctl"
	"github.com/Blaise1030/orso/wails/github"
	"github.com/Blaise1030/orso/wails/gitshim"
	"github.com/Blaise1030/orso/wails/platform"
)

// Init is `orso init` (src/projects/init.rs run): refresh the bundled skills into dir and
// write a starter settings file. Wired by the integrator, e.g. to
// projects.Init(dir, force, assets, settings); msg is printed as is.
var Init func(dir string, force bool) (msg string, err error)

const usage = `Local Lovable-style site builder daemon

Usage: orso <COMMAND>

Commands:
  serve  Run the orso daemon.
  ctl    App state for the agent in a orso chat (prints JSON).
  init   Add the bundled agent skills to a site and write a starter orso.yml.
  help   Print this message

Options:
  -h, --help     Print help
  -V, --version  Print version
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

// usageErr is a clap-style usage error: exit 2.
type usageErr string

func (e usageErr) Error() string { return string(e) }

func run(args []string, stdout, stderr io.Writer) int {
	code, err := dispatch(args, stdout, stderr)
	var ue usageErr
	switch {
	case errors.As(err, &ue):
		fmt.Fprintf(stderr, "error: %s\n\nFor more information, try '--help'.\n", ue)
		return 2
	case errors.Is(err, flag.ErrHelp):
		return 0
	case err != nil:
		fmt.Fprintf(stderr, "orso: %v\n", err)
		return 1
	}
	return code
}

func dispatch(args []string, stdout, stderr io.Writer) (int, error) {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2, nil
	}
	switch cmd, rest := args[0], args[1:]; cmd {
	case "-h", "--help", "help":
		fmt.Fprint(stdout, usage)
		return 0, nil
	case "-V", "--version":
		fmt.Fprintf(stdout, "orso %s\n", platform.Version)
		return 0, nil
	case "serve":
		cfg, err := parseServe(rest, stdout)
		if err != nil {
			return 0, err
		}
		return 0, serve(cfg, stdout, stderr)
	case "ctl":
		return runCtl(rest, stdout)
	case "init":
		return runInit(rest, stdout)
	case "git-shim":
		// The launcher always passes `--`; clap drops that one separator.
		if len(rest) > 0 && rest[0] == "--" {
			rest = rest[1:]
		}
		return gitshim.Run(rest), nil
	default:
		return 0, usageErr(fmt.Sprintf("unrecognized subcommand '%s'", cmd))
	}
}

func runCtl(args []string, stdout io.Writer) (int, error) {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		fmt.Fprintln(stdout, "App state for the agent in a orso chat (prints JSON).\n\nUsage: orso ctl <COMMAND>\n\nCommands:")
		for _, c := range ctl.Commands {
			fmt.Fprintf(stdout, "  %-16s %s\n", c.Name, c.Help)
		}
		return 0, nil
	}
	if len(args) == 0 {
		return 0, usageErr("'orso ctl' requires a subcommand but one was not provided")
	}
	if !ctl.IsCommand(args[0]) {
		return 0, usageErr(fmt.Sprintf("unrecognized subcommand '%s'", args[0]))
	}
	return ctl.Run(args[0], args[1:]), nil
}

func runInit(args []string, stdout io.Writer) (int, error) {
	fs, help := newFlagSet("init", stdout, "Add the bundled agent skills to a site and write a starter orso.yml.\n\nUsage: orso init [OPTIONS] [DIR]")
	force := fs.Bool("force", false, "Replace an existing settings file (orso.yml or orso.json).")
	pos, err := parseInterleaved(fs, help, args)
	if err != nil {
		return 0, err
	}
	if len(pos) > 1 {
		return 0, usageErr(fmt.Sprintf("unexpected argument '%s' found", pos[1]))
	}
	dir := "."
	if len(pos) == 1 {
		dir = pos[0]
	}
	if Init == nil {
		return 0, errors.New("init is not wired into this build")
	}
	msg, err := Init(dir, *force)
	if err != nil {
		return 0, err
	}
	fmt.Fprint(stdout, msg)
	return 0, nil
}

// newFlagSet is a silent flag set; help is printed by parseInterleaved on -h/--help only.
func newFlagSet(name string, stdout io.Writer, help string) (*flag.FlagSet, func()) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	return fs, func() {
		fmt.Fprintln(stdout, help+"\n\nOptions:")
		fs.SetOutput(stdout)
		fs.PrintDefaults()
	}
}

// parseInterleaved parses flags anywhere among positionals, like clap; `--` ends flags.
func parseInterleaved(fs *flag.FlagSet, help func(), args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				help()
				return nil, err
			}
			return nil, usageErr(err.Error())
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		// flag stops at the first positional, or after `--`. shortcut: in `-- dir --force` the
		// --force is still read as a flag (clap: positional); no caller passes that.
		if !strings.HasPrefix(args[0], "-") {
			pos = append(pos, args[0])
			args = args[1:]
			continue
		}
		return append(pos, args...), nil
	}
}

// envFlags are the serve flags clap also reads from the environment (an empty value is unset).
var envFlags = map[string]string{
	"github-client-id":    "ORSO_GITHUB_CLIENT_ID",
	"github-api-url":      "ORSO_GITHUB_API_URL",
	"github-web-url":      "ORSO_GITHUB_WEB_URL",
	"github-git-url":      "ORSO_GITHUB_GIT_URL",
	"github-app-slug":     "ORSO_GITHUB_APP_SLUG",
	"github-cache-ttl-ms": "ORSO_GITHUB_CACHE_TTL_MS",
	"ui-url":              "ORSO_UI_URL",
	"runtime-dir":         "ORSO_RUNTIME_DIR",
	"plugins-catalog-url": "ORSO_PLUGINS_CATALOG_URL",
	"plugins-public-key":  "ORSO_PLUGINS_PUBLIC_KEY",
}

// parseServe is the `serve` arguments of src/main.rs turned into a Config.
func parseServe(args []string, stdout io.Writer) (Config, error) {
	fs, help := newFlagSet("serve", stdout, "Run the orso daemon.\n\nUsage: orso serve [OPTIONS]")
	port := fs.Uint("port", 7800, "Port to bind on 127.0.0.1.")
	origin := fs.String("origin", "", "Hosted PWA origin allowed via CORS and the Host allowlist.")
	projectsDir := fs.String("projects-dir", "", "Directory holding projects.")
	noAuth := fs.Bool("no-auth", false, "Disable auth (localhost-only use).")
	var token string
	fs.Func("token", "Auth token, hex only (default: random 32-byte hex).", func(s string) error {
		t, err := platform.ParseToken(s)
		token = t
		return err
	})
	agents := fs.String("agents-config", "", "Path to agents.json (default: ~/.config/orso/agents.json).")
	clientID := fs.String("github-client-id", "", "GitHub App (or OAuth App) client id for \"Sign in with GitHub\" (defaults to orso's own app unless --github-api-url is set) [env: ORSO_GITHUB_CLIENT_ID].")
	apiURL := fs.String("github-api-url", "", "GitHub REST API base (tests/e2e: stub server) [env: ORSO_GITHUB_API_URL].")
	webURL := fs.String("github-web-url", "", "GitHub web base for OAuth device flow (defaults to --github-api-url when set) [env: ORSO_GITHUB_WEB_URL].")
	gitURL := fs.String("github-git-url", "", "Base for clone URLs: {git_url}/{owner}/{repo}.git [env: ORSO_GITHUB_GIT_URL].")
	appSlug := fs.String("github-app-slug", "", "GitHub App URL name, for the links to choose which repositories orso can use (defaults to orso's own app's along with its client id) [env: ORSO_GITHUB_APP_SLUG].")
	var ttl *time.Duration
	fs.Func("github-cache-ttl-ms", "Milliseconds a GitHub GET is reused before revalidating [env: ORSO_GITHUB_CACHE_TTL_MS].", func(s string) error {
		ms, err := strconv.ParseUint(s, 10, 32)
		if err != nil {
			return errors.New("invalid digit found in string")
		}
		d := time.Duration(ms) * time.Millisecond
		ttl = &d
		return nil
	})
	uiURL := fs.String("ui-url", "", "Base URL to print in the ready link (e.g. the Vite dev server) [env: ORSO_UI_URL].")
	runtimeDir := fs.String("runtime-dir", "", "Directory for managed Node and assistant builds [env: ORSO_RUNTIME_DIR].")
	catalogURL := fs.String("plugins-catalog-url", "", "Full URL of the signed partner-plugin catalog [env: ORSO_PLUGINS_CATALOG_URL].")
	publicKey := fs.String("plugins-public-key", "", "Base64 ed25519 public key that verifies the plugin catalog [env: ORSO_PLUGINS_PUBLIC_KEY].")
	open := fs.Bool("open", false, "Open the ready URL in the system browser after the daemon binds.")
	hostname := fs.String("hostname", DefaultHostname, "Hostname in the ready URL. Still binds 127.0.0.1.")

	pos, err := parseInterleaved(fs, help, args)
	if err != nil {
		return Config{}, err
	}
	if len(pos) > 0 {
		return Config{}, usageErr(fmt.Sprintf("unexpected argument '%s' found", pos[0]))
	}
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	for name, env := range envFlags {
		if v := os.Getenv(env); v != "" && !given[name] {
			if err := fs.Set(name, v); err != nil {
				return Config{}, usageErr(fmt.Sprintf("invalid value '%s' for '--%s': %v", v, name, err))
			}
			given[name] = true
		}
	}
	if *port > 65535 {
		return Config{}, usageErr(fmt.Sprintf("invalid value '%d' for '--port <PORT>': %d is not in 0..=65535", *port, *port))
	}

	gh := DefaultGithub()
	if given["github-api-url"] {
		gh.APIURL = *apiURL
		gh.WebURL = *apiURL
	}
	if given["github-web-url"] {
		gh.WebURL = *webURL
	}
	if given["github-git-url"] {
		gh.GitURL = *gitURL
	}
	if *clientID != "" {
		gh.ClientID = *clientID
	} else if !given["github-api-url"] {
		gh.ClientID, gh.AppSlug = github.DefaultClientID, github.DefaultAppSlug // orso's app only exists on github.com
	}
	if *appSlug != "" {
		gh.AppSlug = *appSlug
	}
	gh.GhPath = platform.ResolveGh("gh")
	if ttl != nil {
		gh.GetCacheTTL = *ttl
	}
	cfg := Config{
		Port:              int(*port),
		Origin:            *origin,
		ProjectsDir:       *projectsDir,
		NoAuth:            *noAuth,
		Token:             platform.ResolveToken(*noAuth, token),
		AgentsConfig:      *agents,
		Github:            gh,
		UIURL:             *uiURL,
		RuntimeDir:        *runtimeDir,
		OpenBrowser:       *open,
		Hostname:          *hostname,
		PluginsCatalogURL: *catalogURL,
		PluginsPublicKey:  *publicKey,
	}
	if cfg.ProjectsDir == "" {
		cfg.ProjectsDir = defaultProjectsDir()
	}
	if cfg.AgentsConfig == "" {
		cfg.AgentsConfig = defaultAgentsConfig()
	}
	if cfg.RuntimeDir == "" {
		cfg.RuntimeDir = platform.DefaultRuntimeDir()
	}
	if v, ok := os.LookupEnv("ORSO_RUNTIME_BASE"); ok {
		cfg.RuntimeBaseURL = &v
	}
	// Test seam: a runtime lock and managed-runtime target to use instead of the built-in
	// ones, so tests on any OS can serve fake runtimes (docs/plans/2026-12-13-managed-git.md).
	cfg.RuntimeLock = os.Getenv("ORSO_RUNTIME_LOCK")
	cfg.RuntimeTarget = runtimeTargetFromEnv()
	if cfg.PluginsCatalogURL == "" {
		cfg.PluginsCatalogURL = defaultPluginsCatalogURL
	}
	return cfg, nil
}

// runtimeTargetFromEnv is ORSO_RUNTIME_TARGET (darwin-arm64 or darwin-x64), when set.
func runtimeTargetFromEnv() string {
	value, ok := os.LookupEnv("ORSO_RUNTIME_TARGET")
	if !ok {
		return ""
	}
	if value != "darwin-arm64" && value != "darwin-x64" {
		fmt.Fprintf(os.Stderr, "orso: ignoring ORSO_RUNTIME_TARGET=%q: expected darwin-arm64 or darwin-x64\n", value)
		return ""
	}
	return value
}
