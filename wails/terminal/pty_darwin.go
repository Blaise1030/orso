package terminal

import (
	"bytes"
	"os"
	"syscall"
	"unsafe"
)

const (
	tiocswinsz   = 0x80087467
	tiocptygrant = 0x20007454
	tiocptyunlk  = 0x20007452
	tiocptygname = 0x40807453
)

// openPty is posix_openpt + grantpt + unlockpt + ptsname without cgo.
func openPty() (*os.File, *os.File, error) {
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, err
	}
	var name [128]byte
	for _, op := range []struct{ req, arg uintptr }{
		{tiocptygrant, 0}, {tiocptyunlk, 0}, {tiocptygname, uintptr(unsafe.Pointer(&name[0]))},
	} {
		if err := ioctl(master, op.req, op.arg); err != nil {
			master.Close()
			return nil, nil, err
		}
	}
	slave, err := os.OpenFile(string(name[:bytes.IndexByte(name[:], 0)]), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		master.Close()
		return nil, nil, err
	}
	return master, slave, nil
}
