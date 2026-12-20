package searchindex

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateReusesUnchangedDocumentsAndRemovesMissing(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "first.txt")
	second := filepath.Join(root, "second.txt")
	for path, text := range map[string]string{first: "payment terms are thirty days", second: "quarterly revenue"} {
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	indexPath := filepath.Join(t.TempDir(), "index.json")
	calls := 0
	extractor := func(_ context.Context, path string) (Extracted, error) {
		calls++
		data, err := os.ReadFile(path)
		return Extracted{Type: "txt", Text: string(data)}, err
	}
	stats, err := Update(context.Background(), indexPath, root, []string{first, second}, extractor)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Indexed != 2 || calls != 2 {
		t.Fatalf("first update stats=%+v calls=%d", stats, calls)
	}
	stats, err = Update(context.Background(), indexPath, root, []string{first}, extractor)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Reused != 1 || stats.Removed != 1 || calls != 2 {
		t.Fatalf("second update stats=%+v calls=%d", stats, calls)
	}
	index, err := Load(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(index.Documents) != 1 || index.Documents[0].Path != first {
		t.Fatalf("documents = %#v", index.Documents)
	}
}

func TestSearchRanksPhraseAndRendersJSON(t *testing.T) {
	index := Index{Version: Version, Documents: []Document{
		{Path: "/one.txt", Text: "The payment terms are thirty days. Payment is electronic."},
		{Path: "/two.txt", Text: "Terms for payment are negotiable."},
	}}
	results, err := Search(index, "payment terms", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || results[0].Path != "/one.txt" {
		t.Fatalf("results = %#v", results)
	}
	rendered, err := Render(results, "json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rendered, `"results"`) || !strings.Contains(rendered, `"/one.txt"`) {
		t.Fatalf("rendered = %s", rendered)
	}
}

func TestTruncateUTF8PreservesEncoding(t *testing.T) {
	value := truncateUTF8("hello 世界", 8)
	if value != "hello " {
		t.Fatalf("truncateUTF8 = %q", value)
	}
}

func TestQuotedPhraseAndIndicMarks(t *testing.T) {
	index := Index{Documents: []Document{
		{Path: "one.txt", Text: "Notes\nతెలుగు భాష"},
		{Path: "two.txt", Text: "భాష తెలుగు"},
	}}
	results, err := Search(index, `"తెలుగు భాష"`, 5)
	if err != nil || len(results) != 1 || results[0].Line != 2 || results[0].Path != "one.txt" {
		t.Fatalf("results = %#v, err = %v", results, err)
	}
	if terms := tokenize("తెలుగు"); len(terms) != 1 || terms[0] != "తెలుగు" {
		t.Fatalf("terms = %v", terms)
	}
}
