package quality

import (
	"strings"
	"testing"

	clipoutput "github.com/upendra7470/clip/internal/output"
)

func TestAnalyzeScoresCleanTextAboveCorruptedText(t *testing.T) {
	clean, err := Analyze([]clipoutput.Document{{Source: "clean", Text: "Quarterly revenue increased because subscriptions renewed across all customer segments."}})
	if err != nil {
		t.Fatal(err)
	}
	corrupted, err := Analyze([]clipoutput.Document{{Source: "bad", Text: "Q4\ufffd \x00 r3v3nu3 ! ! x x x x x x"}})
	if err != nil {
		t.Fatal(err)
	}
	if clean.Overall <= corrupted.Overall || clean.Overall < 90 || corrupted.Overall >= 70 {
		t.Fatalf("clean = %.1f, corrupted = %.1f", clean.Overall, corrupted.Overall)
	}
}

func TestAnalyzeUsesCharacterWeightedOverallScore(t *testing.T) {
	report, err := Analyze([]clipoutput.Document{
		{Source: "long", Text: strings.Repeat("clear readable sentence with useful words. ", 20)},
		{Source: "empty", Text: ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	if report.Overall < 90 {
		t.Fatalf("overall = %.1f", report.Overall)
	}
}

func TestRenderFormats(t *testing.T) {
	report, _ := Analyze([]clipoutput.Document{{Source: "a.txt", Text: "A complete readable sentence for quality analysis."}})
	for _, format := range []string{"text", "markdown", "json", "jsonl", "csv"} {
		rendered, err := Render(report, format)
		if err != nil || rendered == "" {
			t.Fatalf("Render(%s) = %q, %v", format, rendered, err)
		}
	}
}

func TestEmptyTextScoresZero(t *testing.T) {
	report, err := Analyze([]clipoutput.Document{{Source: "empty", Text: ""}})
	if err != nil {
		t.Fatal(err)
	}
	if report.Overall != 0 || report.Documents[0].Score != 0 {
		t.Fatalf("report = %#v", report)
	}
}
