package security

import (
	"fmt"
	"io"
	"os"
)

// MaxInputFileSize defines the maximum allowed size for input files.
// This is a safety limit to prevent memory exhaustion from pathological files.
const MaxInputFileSize = 50 * 1024 * 1024 // 50 MiB

// ErrFileTooLarge is returned when a file exceeds the maximum allowed size.
var ErrFileTooLarge = fmt.Errorf("file exceeds maximum allowed size of %d bytes", MaxInputFileSize)

// ReadFileBounded reads a file with a size limit.
// Symlinks to regular files are allowed. Devices, pipes, sockets and directories
// are rejected before opening, and the opened handle is checked again.
func ReadFileBounded(path string) ([]byte, error) {
	file, err := OpenBounded(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return ReadAllBounded(file, MaxInputFileSize)
}

// OpenBounded validates an opened regular file. Callers must still limit reads
// in case the input grows after validation, and close the returned handle.
func OpenBounded(path string) (*os.File, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("input is not a regular file: %s", path)
	}

	// #nosec G304 -- this bounded reader is specifically for user-selected local files.
	file, err := openInputFile(path)
	if err != nil {
		return nil, err
	}
	fileInfo, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}

	if !fileInfo.Mode().IsRegular() || !os.SameFile(info, fileInfo) {
		file.Close()
		return nil, fmt.Errorf("input changed while opening: %s", path)
	}

	if fileInfo.Size() > MaxInputFileSize {
		file.Close()
		return nil, fmt.Errorf("%w: %d bytes", ErrFileTooLarge, fileInfo.Size())
	}

	return file, nil
}

// ReadAllBounded reads from a reader with a hard size limit.
// Unlike io.LimitReader, this returns an error if the reader
// exceeds the limit rather than silently truncating.
func ReadAllBounded(r io.Reader, limit int64) ([]byte, error) {
	limited := io.LimitReader(r, limit+1)
	content, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if int64(len(content)) > limit {
		return nil, fmt.Errorf("%w (reader limit: %d bytes)", ErrFileTooLarge, limit)
	}
	return content, nil
}
