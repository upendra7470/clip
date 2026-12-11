package main

import (
	"context"
	"os"
	"path/filepath"
)

// writeNewOutput publishes a complete file without replacing any existing path.
func writeNewOutput(ctx context.Context, path, text string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".clip-output-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if _, err := file.WriteString(text); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// A link creates the destination atomically and fails if it already exists.
	return os.Link(file.Name(), path)
}
