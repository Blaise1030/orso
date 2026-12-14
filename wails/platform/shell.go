package platform

// Port of src/shell.rs: login-shell helpers. Model listing and setup checks must see the PATH a
// Finder-launched daemon inherits from the user's login shell, with the git shim leading it.

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"os/user"
	"runtime"
	"strings"
	"time"
)

// LoginCommand runs argv through the user's login shell (for its PATH) in cwd. shimDir, when
// set, is prepended to that PATH so agents find the daemon's git launcher first.
func LoginCommand(ctx context.Context, argv []string, cwd, shimDir string) *exec.Cmd {
	line := execLine(argv)
	if shimDir != "" {
		line = ExecLineWithShim(argv, shimDir)
	}
	cmd := exec.CommandContext(ctx, userShell(), "-lc", line)
	cmd.Dir = cwd
	return cmd
}

// LoginPath is the PATH the login shell reports; ok=false when the shell fails or takes over 5 s.
func LoginPath() (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := LoginCommand(ctx, []string{"/usr/bin/printenv", "PATH"}, "/", "")
	cmd.WaitDelay = time.Second // a shell child holding stdout open must not outlive the timeout
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	return strings.TrimRight(string(out), " \t\r\n\f\v"), true
}

// execLine is "exec" followed by each argument single-quoted for sh.
func execLine(argv []string) string {
	var b strings.Builder
	b.WriteString("exec")
	for _, a := range argv {
		b.WriteString(" " + shQuote(a))
	}
	return b.String()
}

// ExecLineWithShim is `exec <argv>` with shimDir first on PATH. The login shell sets PATH
// itself, so the prepend must be part of the -c command, not an env var.
func ExecLineWithShim(argv []string, shimDir string) string {
	return WithPathFirst(shimDir, execLine(argv))
}

// WithPathFirst is line with dir first on PATH, for a login shell's -c: its startup (macOS's
// path_helper among it) rebuilds PATH before the command runs, so an env var set from outside
// would land behind /usr/bin.
func WithPathFirst(dir, line string) string {
	return "export PATH=" + shQuote(dir) + `:"$PATH"; ` + line
}

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// userShell is $SHELL, else the account's login shell (a launchd service has no $SHELL), else /bin/sh.
func userShell() string {
	if s := os.Getenv("SHELL"); s != "" {
		return s
	}
	if s := loginShell(); s != "" {
		return s
	}
	return "/bin/sh"
}

// loginShell reads the account's shell: Directory Services on macOS, /etc/passwd elsewhere
// (Rust calls getpwuid_r, which Go's standard library does not expose).
func loginShell() string {
	u, err := user.Current()
	if err != nil {
		return ""
	}
	if runtime.GOOS == "darwin" {
		out, err := exec.Command("/usr/bin/dscl", ".", "-read", "/Users/"+u.Username, "UserShell").Output()
		if err == nil {
			if _, s, ok := strings.Cut(strings.TrimSpace(string(out)), "UserShell:"); ok {
				return strings.TrimSpace(s)
			}
		}
		return ""
	}
	f, err := os.Open("/etc/passwd")
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Split(sc.Text(), ":")
		if len(fields) == 7 && fields[2] == u.Uid {
			return fields[6]
		}
	}
	return ""
}
