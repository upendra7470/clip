package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStreamAndCache(t *testing.T) {
	root := t.TempDir()
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("LOCALAPPDATA", cache)
	t.Setenv("HOME", cache)
	for _, name := range []string{"b.txt", "a.txt", "c.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	runBatch := func() string {
		t.Helper()
		var out, errors bytes.Buffer
		if Run([]string{"--cache", "--stream", "--format", "jsonl", "--stdout", "--jobs", "2", root}, &out, &errors) != 0 {
			t.Fatal(errors.String())
		}
		return out.String()
	}
	first := runBatch()
	if first != runBatch() || strings.Count(first, "\n") != 3 || strings.Index(first, "a.txt") > strings.Index(first, "b.txt") {
		t.Fatalf("unexpected stream %q", first)
	}
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(runBatch(), "other") {
		t.Fatal("stale cached result")
	}
}

func TestStreamTextPreservesBytesAndRejectsProcessingFlags(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.txt")
	text := strings.Repeat("తెలుగు notes\r\n", 5000) + "last line"
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	var out, errors bytes.Buffer
	if Run([]string{"--stream", "--stdout", path}, &out, &errors) != 0 || out.String() != text {
		t.Fatalf("unexpected output length %d: %s", out.Len(), errors.String())
	}
	out.Reset()
	if Run([]string{"--stream", "--stdout", "--redact", path}, &out, &errors) == 0 || out.Len() != 0 {
		t.Fatal("streaming bypassed redaction")
	}
}
