package review

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/upendra7470/clip/internal/security"
)

type extractionTemplate struct {
	Version int             `json:"version"`
	Name    string          `json:"name"`
	Marker  string          `json:"marker,omitempty"`
	Fields  []templateField `json:"fields"`
}

type templateField struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Words int    `json:"words"`
}

type fieldMatch struct {
	value string
	issue string
	scan  int
	boxes [][4]float64
}

func loadTemplate(path string) (extractionTemplate, error) {
	var plan extractionTemplate
	file, err := os.Open(path)
	if err != nil {
		return plan, err
	}
	defer file.Close()
	data, err := security.ReadAllBounded(file, 65536)
	if err != nil {
		return plan, err
	}
	if err := json.Unmarshal(data, &plan); err != nil {
		return plan, err
	}
	if plan.Version != 1 || strings.TrimSpace(plan.Name) == "" || len(utf16.Encode([]rune(plan.Name))) > 100 ||
		len(plan.Fields) < 1 || len(plan.Fields) > 20 {
		return plan, errors.New("expected a named version 1 template with 1 to 20 fields")
	}
	if len(utf16.Encode([]rune(plan.Marker))) > 160 || (strings.TrimSpace(plan.Marker) != "" && len(labelWords(plan.Marker)) == 0) {
		return plan, errors.New("invalid document marker")
	}
	names := make(map[string]bool)
	for i := range plan.Fields {
		field := &plan.Fields[i]
		field.Name = strings.TrimSpace(field.Name)
		key := strings.ToLower(field.Name)
		if key == "" || len(utf16.Encode([]rune(field.Name))) > 100 || len(utf16.Encode([]rune(field.Label))) > 120 ||
			len(labelWords(field.Label)) == 0 || field.Words < 1 || field.Words > 12 {
			return plan, fmt.Errorf("invalid template field %d", i+1)
		}
		if names[key] {
			return plan, fmt.Errorf("duplicate field name %q", field.Name)
		}
		names[key] = true
	}
	return plan, nil
}

func labelWords(text string) []string {
	parts := strings.FieldsFunc(strings.ToLower(norm.NFKC.String(text)), func(r rune) bool {
		return unicode.IsSpace(r) || r == ':' || r == '：'
	})
	for index, word := range parts {
		parts[index] = strings.TrimFunc(word, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	}
	return slices.DeleteFunc(parts, func(word string) bool { return word == "" })
}

func pageContains(scans [][][]reviewWord, marker []string) bool {
	for _, rows := range scans {
		for _, row := range rows {
			var words []string
			for _, token := range row {
				words = append(words, labelWords(token.Text)...)
			}
			for index := 0; index+len(marker) <= len(words); index++ {
				if slices.Equal(marker, words[index:index+len(marker)]) {
					return true
				}
			}
		}
	}
	return false
}

func findTemplateField(scans [][][]reviewWord, field templateField) fieldMatch {
	label := labelWords(field.Label)
	var match fieldMatch
	for scanIndex, rows := range scans {
		for _, row := range rows {
			var words []string
			var positions []int
			for index, token := range row {
				for _, word := range labelWords(token.Text) {
					words = append(words, word)
					positions = append(positions, index)
				}
			}
			for index := 0; index+len(label) <= len(words); index++ {
				if !slices.Equal(label, words[index:index+len(label)]) {
					continue
				}
				last := positions[index+len(label)-1]
				values := valueWords(row, last, field.Words)
				if len(values) != field.Words {
					continue
				}
				if match.value != "" {
					return fieldMatch{issue: "Printed label matched more than once"}
				}
				text := make([]string, 0, len(values))
				for _, value := range values {
					text = append(text, value.Text)
					match.boxes = append(match.boxes, value.Box)
				}
				match.value = strings.Join(text, " ")
				match.scan = scanIndex + 1
			}
		}
	}
	if match.value == "" {
		match.issue = "Field not found"
	}
	return match
}

func valueWords(row []reviewWord, anchor, count int) []reviewWord {
	values := make([]reviewWord, 0, count)
	if index := strings.IndexAny(row[anchor].Text, ":："); index >= 0 {
		text := strings.TrimLeft(strings.TrimSpace(row[anchor].Text[index:]), ":：")
		if strings.TrimSpace(text) != "" {
			values = append(values, reviewWord{Text: strings.TrimSpace(text), Box: row[anchor].Box})
		}
	}
	for _, word := range row[anchor+1:] {
		if len(values) == count {
			break
		}
		if strings.Trim(word.Text, " \t\r\n:：") != "" {
			values = append(values, word)
		}
	}
	return values
}

var amountPattern = regexp.MustCompile(`^-?(?:[0-9]{1,3}(?:,[0-9]{3})+|[0-9]+)(?:\.[0-9]{1,2})?$`)

func cents(value string) (int64, bool) {
	text := strings.TrimSpace(value)
	if strings.HasPrefix(text, "$") || strings.HasPrefix(text, "€") || strings.HasPrefix(text, "£") || strings.HasPrefix(text, "₹") {
		_, width := utf8.DecodeRuneInString(text)
		text = strings.TrimSpace(text[width:])
	}
	if !amountPattern.MatchString(text) {
		return 0, false
	}
	whole, fraction, _ := strings.Cut(strings.ReplaceAll(text, ",", ""), ".")
	amount, err := strconv.ParseInt(whole+fraction+strings.Repeat("0", 2-len(fraction)), 10, 64)
	const maxSafeInteger = (1 << 53) - 1
	return amount, err == nil && amount >= -maxSafeInteger && amount <= maxSafeInteger
}

func totalIssue(fields []templateField, matches []fieldMatch) string {
	values := make(map[string]string)
	for index, field := range fields {
		values[strings.ToLower(field.Name)] = matches[index].value
	}
	subtotal, hasSubtotal := values["subtotal"]
	tax, hasTax := values["tax"]
	total, hasTotal := values["total"]
	if !hasSubtotal || !hasTax || !hasTotal {
		return ""
	}
	left, leftOK := cents(subtotal)
	middle, middleOK := cents(tax)
	right, rightOK := cents(total)
	if !leftOK || !middleOK || !rightOK {
		return "Could not verify subtotal plus tax against total"
	}
	if left+middle != right {
		return "Subtotal plus tax differs from total"
	}
	return ""
}
