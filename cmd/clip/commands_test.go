package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOfflineAndShortCommands(t *testing.T) {
	for _, args := range [][]string{{"update"}, {"rollback"}, {"--stdout", "https://example.org/input.txt"}} {
		var stdout, stderr bytes.Buffer
		if Run(append([]string{"--offline"}, args...), &stdout, &stderr) == 0 || !strings.Contains(stderr.String(), "Offline") {
			t.Fatalf("offline %v: %s", args, stderr.String())
		}
	}
	root := t.TempDir()
	input := filepath.Join(root, "private file.txt")
	if err := os.WriteFile(input, []byte("Contact a@example.org"), 0600); err != nil {
		t.Fatal(err)
	}
	var out, errors bytes.Buffer
	if Run([]string{"redact", input}, &out, &errors) != 0 {
		t.Fatal(errors.String())
	}
	data, err := os.ReadFile(filepath.Join(root, "private file.redacted.txt"))
	if err != nil || strings.Contains(string(data), "a@example.org") {
		t.Fatalf("redacted copy: %s %v", data, err)
	}
	if Run([]string{"redact", input}, &out, &errors) == 0 {
		t.Fatal("overwrote existing copy")
	}
}
