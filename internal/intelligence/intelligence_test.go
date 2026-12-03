package intelligence

import (
	"encoding/json"
	"strings"
	"testing"

	clipoutput "github.com/upendra7470/clip/internal/output"
)

func TestSummarizeReturnsSourceCitationsInReadingOrder(t *testing.T) {
	documents := []clipoutput.Document{{Source: "report.txt", Text: "Revenue increased sharply this year.\nThe office has blue chairs.\nRevenue growth came from subscriptions and renewals."}}
	result, err := Summarize(documents, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Citations) != 2 {
		t.Fatalf("citations = %#v", result.Citations)
	}
	if result.Citations[0].Line >= result.Citations[1].Line {
		t.Fatalf("citations are not in reading order: %#v", result.Citations)
	}
	if result.Citations[0].Source != "report.txt" {
		t.Fatalf("citation source = %q", result.Citations[0].Source)
	}
}

func TestAskRanksSupportingEvidence(t *testing.T) {
	documents := []clipoutput.Document{{Source: "contract.txt", Text: "Payment is due within thirty days.\nSupport is available on weekdays."}}
	result, err := Ask(documents, "When is payment due?", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Citations) != 1 || !strings.Contains(result.Citations[0].Text, "thirty days") {
		t.Fatalf("unexpected evidence: %#v", result.Citations)
	}
}

func TestAskRefusesUnsupportedAnswer(t *testing.T) {
	_, err := Ask([]clipoutput.Document{{Source: "a.txt", Text: "Apples are red."}}, "What is the renewal date?", 3)
	if err == nil || !strings.Contains(err.Error(), "no supporting evidence") {
		t.Fatalf("err = %v", err)
	}
}

func TestCompareAndJSONRender(t *testing.T) {
	result, err := Compare(clipoutput.Document{Source: "old", Text: "alpha beta gamma"}, clipoutput.Document{Source: "new", Text: "alpha beta delta"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Comparison.Similarity != 0.5 {
		t.Fatalf("similarity = %v", result.Comparison.Similarity)
	}
	rendered, err := Render(result, "json")
	if err != nil {
		t.Fatal(err)
	}
	var decoded Result
	if err := json.Unmarshal([]byte(rendered), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Version != Version || decoded.Comparison == nil {
		t.Fatalf("decoded = %#v", decoded)
	}
}

func TestRenderCSVQuotesEvidence(t *testing.T) {
	result, err := Ask([]clipoutput.Document{{Source: "a.txt", Text: "Payment, including tax, is due today."}}, "payment tax", 1)
	if err != nil {
		t.Fatal(err)
	}
	rendered, err := Render(result, "csv")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rendered, `"Payment, including tax, is due today."`) {
		t.Fatalf("csv = %q", rendered)
	}
}
