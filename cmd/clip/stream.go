package main

import (
	"context"
	"fmt"
	"io"

	"github.com/upendra7470/clip/internal/security"
)

// Stream plain text as-is. Parser options and transformations require the
// normal document path, which can validate its complete result before output.
func streamText(ctx context.Context, path string, out io.Writer) error {
	file, err := security.OpenBounded(path)
	if err != nil {
		return err
	}
	defer file.Close()

	buf := make([]byte, 32*1024)
	remaining := security.MaxInputFileSize
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := file.Read(buf)
		if n > remaining {
			return security.ErrFileTooLarge
		}
		if n > 0 {
			written, writeErr := out.Write(buf[:n])
			if writeErr != nil {
				return fmt.Errorf("stream output: %w", writeErr)
			}
			if written != n {
				return io.ErrShortWrite
			}
			remaining -= n
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
