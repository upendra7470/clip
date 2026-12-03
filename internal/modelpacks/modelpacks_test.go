package modelpacks

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestInstallActivateResolveAndRemove(t *testing.T) {
	source := t.TempDir()
	detection := []byte("detection model")
	recognition := []byte("recognition model")
	write := func(name string, data []byte) string {
		t.Helper()
		if err := os.WriteFile(filepath.Join(source, name), data, 0600); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		return hex.EncodeToString(sum[:])
	}
	manifest := Manifest{
		Name: "devanagari", Version: "1.0.0", Scripts: []string{"Devanagari"}, Languages: []string{"hi", "mr"},
		Detection:   Asset{File: "detect.rten", SHA256: write("detect.rten", detection)},
		Recognition: Asset{File: "recognize.rten", SHA256: write("recognize.rten", recognition)},
	}
	data, _ := json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(source, manifestName), data, 0600); err != nil {
		t.Fatal(err)
	}
	manager := Manager{Root: filepath.Join(t.TempDir(), "packs")}
	if _, err := manager.Install(context.Background(), source); err != nil {
		t.Fatal(err)
	}
	if err := manager.Activate("devanagari"); err != nil {
		t.Fatal(err)
	}
	paths, err := manager.Resolve("hi", "builtin-d", "builtin-r")
	if err != nil {
		t.Fatal(err)
	}
	if paths.Pack != "devanagari" || filepath.Base(paths.RecognitionModel) != "recognize.rten" {
		t.Fatalf("paths = %+v", paths)
	}
	if err := manager.Remove("devanagari"); err != nil {
		t.Fatal(err)
	}
	paths, err = manager.Resolve("auto", "builtin-d", "builtin-r")
	if err != nil || paths.Pack != "builtin-latin" {
		t.Fatalf("builtin fallback = %+v, %v", paths, err)
	}
}

func TestInstallRejectsChecksumMismatchAndTraversal(t *testing.T) {
	manager := Manager{Root: t.TempDir()}
	for _, manifest := range []Manifest{
		{Name: "bad", Version: "1", Scripts: []string{"X"}, Languages: []string{"x"}, Detection: Asset{File: "../bad", SHA256: string(make([]byte, 64))}, Recognition: Asset{File: "r", SHA256: string(make([]byte, 64))}},
		{Name: "bad", Version: "1", Scripts: []string{"X"}, Languages: []string{"x"}, Detection: Asset{File: "d", SHA256: string(make([]byte, 64))}, Recognition: Asset{File: "r", SHA256: string(make([]byte, 64))}},
	} {
		if err := validateManifest(manifest); err == nil {
			t.Fatalf("validateManifest(%+v) succeeded", manifest)
		}
	}
	_ = manager
}

func TestManagementRejectsTraversalNames(t *testing.T) {
	manager := Manager{Root: t.TempDir()}
	for _, name := range []string{"../pack", "a/b", `a\\b`} {
		if err := manager.Activate(name); err == nil {
			t.Fatalf("Activate(%q) succeeded", name)
		}
		if err := manager.Remove(name); err == nil {
			t.Fatalf("Remove(%q) succeeded", name)
		}
	}
}
