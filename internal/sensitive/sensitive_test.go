package sensitive

import (
	"strings"
	"testing"

	clipoutput "github.com/upendra7470/clip/internal/output"
)

func TestDetectValidatesAndNeverReportsRawValues(t *testing.T) {
	documents := []clipoutput.Document{{Source: "invoice.txt", Text: "Email alice@example.com\nCard 4111 1111 1111 1111\nHost 192.168.1.5\nNoise 1234 5678 9012 3456"}}
	types, err := ParseTypes("all")
	if err != nil {
		t.Fatal(err)
	}
	report := Detect(documents, types)
	if report.Count != 3 {
		t.Fatalf("report = %#v", report)
	}
	encoded, err := Render(report, "json")
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"alice@example.com", "4111 1111 1111 1111", "192.168.1.5"} {
		if strings.Contains(encoded, raw) {
			t.Fatalf("report leaked %q: %s", raw, encoded)
		}
	}
}

func TestRedactSelectedTypes(t *testing.T) {
	documents := []clipoutput.Document{{Source: "contact.txt", Text: "alice@example.com or 212-555-0199"}}
	types, err := ParseTypes("email")
	if err != nil {
		t.Fatal(err)
	}
	redacted, report := Redact(documents, types)
	if redacted[0].Text != "[REDACTED:EMAIL] or 212-555-0199" || report.Count != 1 {
		t.Fatalf("redacted = %#v, report = %#v", redacted, report)
	}
}

func TestParseTypesRejectsUnknown(t *testing.T) {
	if _, err := ParseTypes("password"); err == nil {
		t.Fatal("ParseTypes accepted an unsupported type")
	}
}

func TestPhoneDoesNotDuplicateCard(t *testing.T) {
	types, _ := ParseTypes("all")
	report := Detect([]clipoutput.Document{{Source: "x", Text: "4111 1111 1111 1111"}}, types)
	if report.Count != 1 || report.Findings[0].Type != "card" {
		t.Fatalf("findings = %#v", report.Findings)
	}
}
