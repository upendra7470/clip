//go:build !linux && !darwin

package security

import "os"

func openInputFile(path string) (*os.File, error) {
	return os.Open(path)
}
