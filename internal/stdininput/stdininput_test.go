package stdininput

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMaterializeDetectsTextAndCleansUp(t *testing.T) {
	input, err := Materialize(strings.NewReader("piped text"), "")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Ext(input.Path) != ".txt" || input.Source != "stdin:stdin.txt" {
		t.Fatalf("input = %#v", input)
	}
	content, err := os.ReadFile(input.Path)
	if err != nil || string(content) != "piped text" {
		t.Fatalf("content = %q, err = %v", content, err)
	}
	root := filepath.Dir(input.Path)
	input.Cleanup()
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("temporary root still exists: %v", err)
	}
}

func TestMaterializeDetectsPDF(t *testing.T) {
	input, err := Materialize(bytes.NewReader([]byte("%PDF-1.7\nbody")), "")
	if err != nil {
		t.Fatal(err)
	}
	defer input.Cleanup()
	if filepath.Ext(input.Path) != ".pdf" {
		t.Fatalf("path = %q", input.Path)
	}
}

func TestMaterializeRequiresNameForZIPFormats(t *testing.T) {
	_, err := Materialize(bytes.NewReader([]byte{'P', 'K', 0x03, 0x04, 1, 2, 3}), "")
	if err == nil || !strings.Contains(err.Error(), "requires --stdin-name") {
		t.Fatalf("err = %v", err)
	}
}

func TestMaterializeRejectsUnsafeName(t *testing.T) {
	for _, name := range []string{"../input.txt", `..\input.txt`, "report:stream.txt", "CON.txt"} {
		if _, err := Materialize(strings.NewReader("text"), name); err == nil {
			t.Fatalf("Materialize accepted unsafe name %q", name)
		}
	}
}
