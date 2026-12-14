//go:build unix && !darwin && !linux

package platform

import (
	"errors"
	"os"
)

func fdPath(*os.File) (string, error) {
	return "", errors.New("cannot resolve fd path on this platform")
}
