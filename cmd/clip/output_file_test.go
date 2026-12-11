package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteNewOutput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "output.txt")
	ctx := context.Background()
	if err := writeNewOutput(ctx, path, "original"); err != nil {
		t.Fatal(err)
	}
	if err := writeNewOutput(ctx, path, "replacement"); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected existing file error, got %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "original" {
		t.Fatalf("output changed: %q, %v", data, err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := writeNewOutput(canceled, filepath.Join(dir, "canceled.txt"), "text"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("unexpected leftover files: %v, %v", entries, err)
	}
}
