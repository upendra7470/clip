package parser

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/upendra7470/clip/internal/security"
)

func TestLegacyParseFileRejectsOversizedInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "large.txt")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	truncateErr := file.Truncate(security.MaxInputFileSize + 1)
	closeErr := file.Close()
	if err := errors.Join(truncateErr, closeErr); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseFile(path); !errors.Is(err, security.ErrFileTooLarge) {
		t.Fatalf("expected oversized input error, got %v", err)
	}
}
