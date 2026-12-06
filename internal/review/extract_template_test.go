package review

import "testing"

func TestTemplateFieldCarriesEvidenceAndRejectsAmbiguity(t *testing.T) {
	box := [4]float64{0.3, 0.4, 0.5, 0.6}
	scans := [][][]reviewWord{
		{{{Text: "Subtotal"}, {Text: "12.00", Box: box}}},
		{{{Text: "Ｔｏｔａｌ：13.50", Box: box}}},
	}
	field := templateField{Name: "Total", Label: "Total", Words: 1}
	got := findTemplateField(scans, field)
	if got.value != "13.50" || got.issue != "" || got.scan != 2 || len(got.boxes) != 1 || got.boxes[0] != box {
		t.Fatalf("expected second scan's total with original evidence, got %#v", got)
	}
	scans = append(scans, scans[1])
	got = findTemplateField(scans, field)
	if got.value != "" || got.issue != "Printed label matched more than once" {
		t.Fatalf("ambiguous result = %#v", got)
	}
}

func TestTemplateAmountAndSpreadsheetSafety(t *testing.T) {
	fields := []templateField{{Name: "Subtotal"}, {Name: "Tax"}, {Name: "Total"}}
	matches := []fieldMatch{{value: "$1,234.50"}, {value: "₹0.50"}, {value: "1235"}}
	if issue := totalIssue(fields, matches); issue != "" {
		t.Fatalf("balanced amount: %s", issue)
	}
	matches[2].value = "1235.01"
	if issue := totalIssue(fields, matches); issue != "Subtotal plus tax differs from total" {
		t.Fatalf("unbalanced amount: %q", issue)
	}
	if got, ok := cents("-0.25"); !ok || got != -25 {
		t.Fatalf("negative amount = %d, valid = %v", got, ok)
	}
	if value := safeCSVValue("\ufeff  =A1"); value != "'\ufeff  =A1" {
		t.Fatalf("spreadsheet formula was not escaped: %q", value)
	}
}
