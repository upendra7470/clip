// Package structured extracts deterministic fields and tables from Clip's
// locally extracted document text.
package structured

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	clipoutput "github.com/upendra7470/clip/internal/output"
)

const Version = "1.0"

var spaces = regexp.MustCompile(`\s{2,}`)

type Field struct {
	Name       string  `json:"name"`
	Value      string  `json:"value"`
	Confidence float64 `json:"confidence"`
	SourceLine int     `json:"source_line,omitempty"`
}

type Table struct {
	Rows [][]string `json:"rows"`
}

type Document struct {
	Source string  `json:"source"`
	Schema string  `json:"schema"`
	Fields []Field `json:"fields,omitempty"`
	Tables []Table `json:"tables,omitempty"`
}

type Payload struct {
	Version   string     `json:"version"`
	Documents []Document `json:"documents"`
}

func ValidateSchema(schema string) error {
	switch strings.ToLower(schema) {
	case "invoice", "receipt", "form", "table", "exam":
		return nil
	default:
		return fmt.Errorf("unsupported schema %q (use invoice, receipt, form, table or exam)", schema)
	}
}

func Extract(schema string, documents []clipoutput.Document) (Payload, error) {
	schema = strings.ToLower(schema)
	if err := ValidateSchema(schema); err != nil {
		return Payload{}, err
	}
	if len(documents) == 0 {
		return Payload{}, fmt.Errorf("no documents to extract")
	}
	payload := Payload{Version: Version, Documents: make([]Document, 0, len(documents))}
	for _, input := range documents {
		lines := meaningfulLines(input.Text)
		result := Document{Source: input.Source, Schema: schema}
		switch schema {
		case "exam":
			result.Fields = examFields(lines)
		case "invoice":
			result.Fields = invoiceFields(lines)
		case "receipt":
			result.Fields = receiptFields(lines)
		case "form":
			result.Fields = formFields(lines)
		case "table":
			if rows := tableRows(lines); len(rows) > 0 {
				result.Tables = []Table{{Rows: rows}}
			}
		}
		payload.Documents = append(payload.Documents, result)
	}
	return payload, nil
}

func Render(payload Payload, format string) (string, error) {
	switch strings.ToLower(format) {
	case "json":
		data, err := json.MarshalIndent(payload, "", "  ")
		return string(data), err
	case "jsonl":
		var output strings.Builder
		encoder := json.NewEncoder(&output)
		for _, document := range payload.Documents {
			if err := encoder.Encode(document); err != nil {
				return "", err
			}
		}
		return strings.TrimSuffix(output.String(), "\n"), nil
	case "csv":
		return renderCSV(payload)
	case "text", "markdown":
		return renderText(payload), nil
	default:
		return "", fmt.Errorf("structured extraction supports text, markdown, json, jsonl, or csv")
	}
}

func examFields(lines []line) []Field {
	var fields []Field
	appendLabeled(&fields, lines, "subject_code", 0.98, "subject code", "course code", "paper code")
	appendLabeled(&fields, lines, "subject", 0.95, "subject name", "course name", "subject:")
	appendLabeled(&fields, lines, "exam_date", 0.94, "exam date", "date:")
	appendLabeled(&fields, lines, "duration", 0.94, "duration", "time allowed", "time:")
	appendLabeled(&fields, lines, "max_marks", 0.98, "maximum marks", "max marks", "max. marks")
	appendLabeled(&fields, lines, "regulation", 0.96, "regulation")
	return uniqueFields(fields)
}

func invoiceFields(lines []line) []Field {
	fields := []Field{}
	appendLabeled(&fields, lines, "invoice_number", 0.98, "invoice number", "invoice no", "invoice #")
	appendLabeled(&fields, lines, "invoice_date", 0.94, "invoice date", "date")
	appendLabeled(&fields, lines, "due_date", 0.94, "due date", "payment due")
	appendLabeled(&fields, lines, "purchase_order", 0.94, "purchase order", "po number", "po #")
	appendLabeled(&fields, lines, "subtotal", 0.96, "subtotal", "sub total")
	appendLabeled(&fields, lines, "tax", 0.95, "tax", "vat", "gst")
	appendLabeled(&fields, lines, "total", 0.99, "amount due", "balance due", "grand total", "total")
	if len(lines) > 0 && !looksLabeled(lines[0].text) {
		fields = append(fields, Field{Name: "vendor", Value: lines[0].text, Confidence: 0.70, SourceLine: lines[0].number})
	}
	return uniqueFields(fields)
}

func receiptFields(lines []line) []Field {
	fields := []Field{}
	if len(lines) > 0 {
		fields = append(fields, Field{Name: "merchant", Value: lines[0].text, Confidence: 0.80, SourceLine: lines[0].number})
	}
	appendLabeled(&fields, lines, "date", 0.92, "date", "transaction date")
	appendLabeled(&fields, lines, "receipt_number", 0.94, "receipt number", "receipt no", "transaction id")
	appendLabeled(&fields, lines, "subtotal", 0.95, "subtotal", "sub total")
	appendLabeled(&fields, lines, "tax", 0.94, "tax", "vat", "gst")
	appendLabeled(&fields, lines, "total", 0.99, "amount paid", "grand total", "total")
	appendLabeled(&fields, lines, "payment_method", 0.90, "payment method", "paid by", "card")
	return uniqueFields(fields)
}

func formFields(lines []line) []Field {
	var fields []Field
	counts := map[string]int{}
	for _, item := range lines {
		key, value, ok := splitKeyValue(item.text)
		if !ok {
			continue
		}
		name := normalizeName(key)
		if name == "" || value == "" {
			continue
		}
		counts[name]++
		if counts[name] > 1 {
			name += "_" + strconv.Itoa(counts[name])
		}
		fields = append(fields, Field{Name: name, Value: value, Confidence: 0.90, SourceLine: item.number})
	}
	return fields
}

func tableRows(lines []line) [][]string {
	var rows [][]string
	width := 0
	for _, item := range lines {
		cells := splitRow(item.text)
		if len(cells) < 2 || separatorRow(cells) {
			continue
		}
		if width == 0 {
			width = len(cells)
		}
		if len(cells) != width {
			continue
		}
		rows = append(rows, cells)
	}
	if len(rows) < 2 {
		return nil
	}
	return rows
}

type line struct {
	number int
	text   string
}

func meaningfulLines(text string) []line {
	var lines []line
	for index, value := range strings.Split(text, "\n") {
		value = strings.TrimSpace(value)
		if value != "" {
			lines = append(lines, line{number: index + 1, text: value})
		}
	}
	return lines
}

func appendLabeled(fields *[]Field, lines []line, name string, confidence float64, aliases ...string) {
	for _, item := range lines {
		lower := strings.ToLower(item.text)
		for _, alias := range aliases {
			alias = strings.ToLower(alias)
			if !strings.HasPrefix(lower, alias) {
				continue
			}
			remainder := strings.TrimSpace(item.text[len(alias):])
			remainder = strings.TrimLeft(remainder, ":#-–— ")
			if remainder != "" {
				*fields = append(*fields, Field{Name: name, Value: remainder, Confidence: confidence, SourceLine: item.number})
				return
			}
		}
	}
}

func uniqueFields(fields []Field) []Field {
	seen := map[string]bool{}
	result := make([]Field, 0, len(fields))
	for _, field := range fields {
		if !seen[field.Name] {
			seen[field.Name] = true
			result = append(result, field)
		}
	}
	return result
}

func splitKeyValue(value string) (string, string, bool) {
	if index := strings.Index(value, ":"); index > 0 {
		return strings.TrimSpace(value[:index]), strings.TrimSpace(value[index+1:]), true
	}
	parts := spaces.Split(value, 2)
	if len(parts) == 2 {
		return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), true
	}
	return "", "", false
}

func splitRow(value string) []string {
	var parts []string
	switch {
	case strings.Count(value, "|") >= 2:
		parts = strings.Split(strings.Trim(value, "| "), "|")
	case strings.Contains(value, "\t"):
		parts = strings.Split(value, "\t")
	default:
		parts = spaces.Split(value, -1)
	}
	for index := range parts {
		parts[index] = strings.TrimSpace(parts[index])
	}
	return parts
}

func separatorRow(cells []string) bool {
	for _, cell := range cells {
		if strings.Trim(cell, "-: ") != "" {
			return false
		}
	}
	return true
}

func normalizeName(value string) string {
	var output strings.Builder
	underscore := false
	for _, value := range strings.ToLower(strings.TrimSpace(value)) {
		if unicode.IsLetter(value) || unicode.IsDigit(value) {
			output.WriteRune(value)
			underscore = false
		} else if output.Len() > 0 && !underscore {
			output.WriteByte('_')
			underscore = true
		}
	}
	return strings.Trim(output.String(), "_")
}

func looksLabeled(value string) bool {
	_, _, ok := splitKeyValue(value)
	return ok
}

func renderText(payload Payload) string {
	var output strings.Builder
	for documentIndex, document := range payload.Documents {
		if documentIndex > 0 {
			output.WriteString("\n\n---\n\n")
		}
		fmt.Fprintf(&output, "# %s\n\n", document.Source)
		for _, field := range document.Fields {
			fmt.Fprintf(&output, "- **%s:** %s (%.0f%%)\n", field.Name, field.Value, field.Confidence*100)
		}
		for _, table := range document.Tables {
			for _, row := range table.Rows {
				output.WriteString("| " + strings.Join(row, " | ") + " |\n")
			}
		}
	}
	return strings.TrimSpace(output.String())
}

func renderCSV(payload Payload) (string, error) {
	var output bytes.Buffer
	writer := csv.NewWriter(&output)
	if err := writer.Write([]string{"source", "schema", "field", "value", "confidence", "row", "column"}); err != nil {
		return "", err
	}
	for _, document := range payload.Documents {
		for _, field := range document.Fields {
			if err := writer.Write([]string{document.Source, document.Schema, field.Name, field.Value, fmt.Sprintf("%.2f", field.Confidence), "", ""}); err != nil {
				return "", err
			}
		}
		for _, table := range document.Tables {
			for rowIndex, row := range table.Rows {
				for columnIndex, value := range row {
					if err := writer.Write([]string{document.Source, document.Schema, "", value, "", strconv.Itoa(rowIndex + 1), strconv.Itoa(columnIndex + 1)}); err != nil {
						return "", err
					}
				}
			}
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return "", err
	}
	return strings.TrimSuffix(output.String(), "\n"), nil
}

// StableFields returns a copy sorted by name for consumers that need a stable
// field order independent of schema presentation order.
func StableFields(fields []Field) []Field {
	result := append([]Field(nil), fields...)
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}
