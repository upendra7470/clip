//go:build linux || darwin

package security

import (
	"os"

	"syscall"
)

// Open nonblocking so a regular file swapped for a FIFO cannot hang the open.
func openInputFile(path string) (*os.File, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(fd), path), nil
}
