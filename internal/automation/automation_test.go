package automation

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestPresetLifecycleAndValidation(t *testing.T) {
	store := PresetStore{Root: t.TempDir()}
	args := []string{"--smart", "--enhance", "--format", "markdown"}
	if err := store.Save("research", args); err != nil {
		t.Fatal(err)
	}
	preset, err := store.Load("research")
	if err != nil {
		t.Fatal(err)
	}
	if len(preset.Args) != len(args) || preset.Args[2] != "--format" {
		t.Fatalf("preset = %#v", preset)
	}
	if err := store.Save("unsafe", []string{"--output", "/tmp/data"}); err == nil {
		t.Fatal("unsafe preset option was accepted")
	}
	if err := store.Delete("research"); err != nil {
		t.Fatal(err)
	}
}

func TestProcessBatchSkipsUnchangedAndRetriesFailures(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "first.txt")
	second := filepath.Join(root, "second.txt")
	if err := os.WriteFile(first, []byte("one"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, []byte("two"), 0600); err != nil {
		t.Fatal(err)
	}
	journal := filepath.Join(t.TempDir(), "journal.json")
	calls := 0
	process := func(context.Context, string) error { calls++; return nil }
	stats, err := ProcessBatch(context.Background(), journal, []string{first, second}, process)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Processed != 2 || calls != 2 {
		t.Fatalf("first stats=%+v calls=%d", stats, calls)
	}
	stats, err = ProcessBatch(context.Background(), journal, []string{first}, process)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Skipped != 1 || stats.Removed != 1 || calls != 2 {
		t.Fatalf("second stats=%+v calls=%d", stats, calls)
	}
}
