package platform

import (
	"fmt"
	"os"
)

// fdPath is the real path of an open descriptor as the kernel sees it now.
func fdPath(f *os.File) (string, error) {
	return os.Readlink(fmt.Sprintf("/proc/self/fd/%d", f.Fd()))
}
