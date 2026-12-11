package security

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadAllBoundedRejectsExtraByte(t *testing.T) {
	input := strings.NewReader("abcdef")
	result, err := ReadAllBounded(input, 3)
	if result != nil || !errors.Is(err, ErrFileTooLarge) || input.Len() != 2 {
		t.Fatalf("result %q, error %v, unread bytes %d", result, err, input.Len())
	}
}

func TestReadFileBoundedRejectsDirectories(t *testing.T) {
	if _, err := ReadFileBounded(filepath.Clean(t.TempDir())); err == nil {
		t.Fatal("expected a non-regular file error")
	}
}
