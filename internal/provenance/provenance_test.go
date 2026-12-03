package provenance

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCreateWriteAndVerify(t *testing.T) {
	root := t.TempDir()
	input := filepath.Join(root, "input.txt")
	output := filepath.Join(root, "output.txt")
	manifestPath := filepath.Join(root, "receipt.json")
	if err := os.WriteFile(input, []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, []byte("rendered"), 0600); err != nil {
		t.Fatal(err)
	}
	manifest, err := Create([]string{input}, "rendered", output, "test", map[string]string{"format": "text"})
	if err != nil {
		t.Fatal(err)
	}
	if err := Write(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	result, err := Verify(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Valid || result.Checked != 2 {
		t.Fatalf("result = %#v", result)
	}
	info, err := os.Stat(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		t.Fatalf("manifest permissions = %v", info.Mode().Perm())
	}
}

func TestVerifyDetectsChangedInputAndOutput(t *testing.T) {
	root := t.TempDir()
	input := filepath.Join(root, "input.txt")
	output := filepath.Join(root, "output.txt")
	manifestPath := filepath.Join(root, "receipt.json")
	_ = os.WriteFile(input, []byte("source"), 0600)
	_ = os.WriteFile(output, []byte("rendered"), 0600)
	manifest, _ := Create([]string{input}, "rendered", output, "test", nil)
	if err := Write(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(input, []byte("changed"), 0600)
	_ = os.WriteFile(output, []byte("changed"), 0600)
	result, err := Verify(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if result.Valid || len(result.Problems) != 2 {
		t.Fatalf("result = %#v", result)
	}
}

func TestWriteRefusesInputOverwrite(t *testing.T) {
	input := filepath.Join(t.TempDir(), "input.txt")
	_ = os.WriteFile(input, []byte("source"), 0600)
	manifest, err := Create([]string{input}, "rendered", "stdout", "test", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := Write(input, manifest); err == nil || !strings.Contains(err.Error(), "cannot overwrite an input") {
		t.Fatalf("err = %v", err)
	}
}

func TestVerifyRejectsUnknownFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(path, []byte(`{"schema_version":"3.2","unknown":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(path); err == nil {
		t.Fatal("Verify accepted unknown fields")
	}
}
