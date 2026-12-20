package converter

import (
	"os"
	"testing"
)

func TestInstallRepairsDamageAndKeepsPreviousRuntime(t *testing.T) {
	root := t.TempDir()
	first, err := install(root, "first")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(first, []byte("wrong"), 0700); err != nil {
		t.Fatal(err)
	}
	if path, err := install(root, "first"); err != nil || path != first {
		t.Fatalf("repair: %q %v", path, err)
	}
	if path, err := install(root, "second"); err != nil || path == first {
		t.Fatalf("update: %q %v", path, err)
	}
	if data, err := os.ReadFile(first); err != nil || string(data) != "first" {
		t.Fatalf("previous engine: %q %v", data, err)
	}
}
