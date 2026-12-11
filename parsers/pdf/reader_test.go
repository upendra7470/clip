package pdf

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReaderRejectsInvalidPDF(t *testing.T) {
	if _, err := (&Parser{}).Parse(strings.NewReader("this is not a PDF")); err == nil {
		t.Fatal("invalid PDF was accepted")
	}
}

func TestDirectoryReportsInvalidPDF(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "invalid.PDF"), []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := (&Parser{}).ParseDirectory(root); err == nil || !strings.Contains(err.Error(), "invalid.PDF") {
		t.Fatalf("expected a filename in the parse error, got %v", err)
	}
}
