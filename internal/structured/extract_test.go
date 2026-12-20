package structured

import (
	"strings"
	"testing"

	clipoutput "github.com/upendra7470/clip/internal/output"
)

func TestExtractInvoiceFields(t *testing.T) {
	payload, err := Extract("invoice", []clipoutput.Document{{Source: "invoice.pdf", Text: `Acme Supplies
Invoice Number: INV-1042
Invoice Date: 2026-11-01
Due Date: 2026-12-01
Subtotal: $100.00
Tax: $8.00
Amount Due: $108.00`}})
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]string{}
	for _, field := range payload.Documents[0].Fields {
		fields[field.Name] = field.Value
	}
	if fields["invoice_number"] != "INV-1042" || fields["total"] != "$108.00" || fields["vendor"] != "Acme Supplies" {
		t.Fatalf("fields = %#v", fields)
	}
}

func TestExtractFormAndDuplicateKeys(t *testing.T) {
	payload, err := Extract("form", []clipoutput.Document{{Source: "form.txt", Text: "Name: Ada\nPhone: 123\nPhone: 456"}})
	if err != nil {
		t.Fatal(err)
	}
	fields := payload.Documents[0].Fields
	if len(fields) != 3 || fields[2].Name != "phone_2" || fields[2].Value != "456" {
		t.Fatalf("fields = %#v", fields)
	}
}

func TestExtractTableAndRenderCSV(t *testing.T) {
	payload, err := Extract("table", []clipoutput.Document{{Source: "table.pdf", Text: "| Item | Qty | Price |\n|---|---|---|\n| Pen | 2 | 3.00 |\n| Book | 1 | 9.00 |"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(payload.Documents[0].Tables) != 1 || len(payload.Documents[0].Tables[0].Rows) != 3 {
		t.Fatalf("payload = %#v", payload)
	}
	rendered, err := Render(payload, "csv")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rendered, "Pen") || !strings.Contains(rendered, "table.pdf") {
		t.Fatalf("CSV = %q", rendered)
	}
}

func TestExamFields(t *testing.T) {
	result, err := Extract("exam", []clipoutput.Document{{Text: "Subject Code: EC201\nSubject: Circuits\nMax. Marks: 70"}})
	if err != nil {
		t.Fatal(err)
	}
	fields := result.Documents[0].Fields
	if len(fields) != 3 || fields[1].Value != "Circuits" || fields[2].SourceLine != 3 {
		t.Fatalf("fields = %#v", fields)
	}
}
