package platform

import (
	"bytes"
	"os"
	"syscall"
	"unsafe"
)

// fdPath is the real path of an open descriptor as the kernel sees it now (F_GETPATH).
func fdPath(f *os.File) (string, error) {
	var buf [1024]byte // PATH_MAX
	_, _, errno := syscall.Syscall(syscall.SYS_FCNTL, f.Fd(), syscall.F_GETPATH, uintptr(unsafe.Pointer(&buf[0])))
	if errno != 0 {
		return "", errno
	}
	n := bytes.IndexByte(buf[:], 0)
	if n < 0 {
		return "", os.ErrInvalid
	}
	return string(buf[:n]), nil
}
