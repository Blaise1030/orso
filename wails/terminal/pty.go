package terminal

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"unsafe"

	"github.com/Blaise1030/orso/wails/platform"
)

// Session is one setup command in a pseudo-terminal. The session is that command: there is no
// shell prompt to fall back to. Close kills it.
type Session struct {
	master *os.File
	cmd    *exec.Cmd
	// Output, in chunks; closed once the command and everything it started closed the terminal.
	Output <-chan []byte
	// Exit gets the command's exit code once (nil when a signal ended it).
	Exit <-chan *int
	stop chan struct{}
	once sync.Once
}

func clamp(v, lo, hi uint16) uint16 { return max(lo, min(v, hi)) }

type winsize struct{ rows, cols, x, y uint16 }

func setSize(f *os.File, cols, rows uint16) error {
	ws := winsize{rows: clamp(rows, 5, 200), cols: clamp(cols, 20, 400)}
	return ioctl(f, tiocswinsz, uintptr(unsafe.Pointer(&ws)))
}

func ioctl(f *os.File, req, arg uintptr) error {
	raw, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var errno syscall.Errno
	if err := raw.Control(func(fd uintptr) {
		_, _, errno = syscall.Syscall(syscall.SYS_IOCTL, fd, req, arg)
	}); err != nil {
		return err
	}
	if errno != 0 {
		return errno
	}
	return nil
}

// command: the login shell runs the line, so installers' PATH changes and the user's own PATH
// apply (a Finder-launched daemon has launchd's minimal PATH). Managed git's launcher folder goes
// first, inside the shell line, so the command finds it before /usr/bin; while managed git is
// still downloading, the folder it will be installed in goes first.
func command(line string, git platform.GitBin) *exec.Cmd {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/zsh"
	}
	if git.Launcher != "" {
		line = platform.WithPathFirst(filepath.Dir(git.Launcher), line)
	}
	cmd := exec.Command(shell, "-lic", line)
	cmd.Dir = os.Getenv("HOME")
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor")
	return cmd
}

// Start runs line, which must be in Allowed.
func Start(line string, cols, rows uint16) (*Session, error) {
	if !IsAllowed(line) {
		return nil, platform.BadReq("orso can't run that command for you")
	}
	return spawn(command(line, platform.CurrentGitBin()), cols, rows)
}

func fail(err error) error { return platform.IOErr("couldn't start the terminal: " + err.Error()) }

func spawn(cmd *exec.Cmd, cols, rows uint16) (*Session, error) {
	master, slave, err := openPty()
	if err != nil {
		return nil, fail(err)
	}
	if err := setSize(master, cols, rows); err != nil {
		master.Close()
		slave.Close()
		return nil, fail(err)
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	err = cmd.Start()
	// Only the child holds the terminal's other end now, so reading ends when it exits.
	slave.Close()
	if err != nil {
		master.Close()
		return nil, fail(err)
	}
	output := make(chan []byte, 64)
	exit := make(chan *int, 1)
	s := &Session{master: master, cmd: cmd, Output: output, Exit: exit, stop: make(chan struct{})}
	go func() {
		defer close(output)
		for {
			buf := make([]byte, 8192)
			n, err := master.Read(buf)
			if n > 0 {
				select {
				case output <- buf[:n]:
				case <-s.stop:
					return
				}
			}
			if err != nil {
				return // EOF, or EIO once every holder of the other end has gone
			}
		}
	}()
	go func() {
		err := cmd.Wait()
		var code *int
		var ee *exec.ExitError
		if err == nil || errors.As(err, &ee) {
			if c := cmd.ProcessState.ExitCode(); c >= 0 {
				code = &c
			}
		}
		exit <- code
	}()
	return s, nil
}

// Input is what the user typed (or the terminal's replies to the program's queries).
func (s *Session) Input(data []byte) error {
	_, err := s.master.Write(data)
	return err
}

func (s *Session) Resize(cols, rows uint16) { _ = setSize(s.master, cols, rows) }

// Close hangs up the command (SIGHUP to its process group, as closing a terminal does) and
// releases the terminal.
func (s *Session) Close() {
	s.once.Do(func() {
		close(s.stop)
		_ = syscall.Kill(-s.cmd.Process.Pid, syscall.SIGHUP)
		_ = s.master.Close()
	})
}
