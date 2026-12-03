// Package sensitive detects and redacts common sensitive values locally.
package sensitive

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	clipoutput "github.com/upendra7470/clip/internal/output"
)

const Version = "3.1"

var supported = []string{"card", "email", "ip", "phone"}

type Finding struct {
	Type    string `json:"type"`
	Source  string `json:"source"`
	Line    int    `json:"line"`
	Preview string `json:"preview"`
	start   int
	end     int
}

type Report struct {
	Version  string         `json:"version"`
	Count    int            `json:"count"`
	ByType   map[string]int `json:"by_type"`
	Findings []Finding      `json:"findings"`
}

var detectors = []struct {
	typeName string
	pattern  *regexp.Regexp
	valid    func(string) bool
}{
	{"email", regexp.MustCompile(`(?i)\b[a-z0-9.!#$%&'*+/=?^_` + "`" + `{|}~-]+@[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+\b`), alwaysValid},
	{"card", regexp.MustCompile(`\b(?:[0-9][ -]?){13,19}\b`), validCard},
	{"ip", regexp.MustCompile(`\b(?:[0-9]{1,3}\.){3}[0-9]{1,3}\b`), validIPv4},
	{"phone", regexp.MustCompile(`(?:\+?[0-9]{1,3}[ .-]?)?(?:\(?[0-9]{2,4}\)?[ .-]?)?[0-9]{3,4}[ .-][0-9]{4}\b`), validPhone},
}

func ParseTypes(value string) (map[string]bool, error) {
	selected := make(map[string]bool)
	if strings.TrimSpace(value) == "" || strings.EqualFold(strings.TrimSpace(value), "all") {
		for _, name := range supported {
			selected[name] = true
		}
		return selected, nil
	}
	for _, raw := range strings.Split(value, ",") {
		name := strings.ToLower(strings.TrimSpace(raw))
		if !contains(supported, name) {
			return nil, fmt.Errorf("unsupported sensitive type %q (use card, email, ip, phone, or all)", name)
		}
		selected[name] = true
	}
	return selected, nil
}

func Detect(documents []clipoutput.Document, selected map[string]bool) Report {
	report := Report{Version: Version, ByType: make(map[string]int), Findings: []Finding{}}
	for _, document := range documents {
		for lineIndex, line := range strings.Split(strings.ReplaceAll(document.Text, "\r\n", "\n"), "\n") {
			for _, finding := range detectLine(line, selected) {
				finding.Source = document.Source
				finding.Line = lineIndex + 1
				report.Findings = append(report.Findings, finding)
				report.ByType[finding.Type]++
			}
		}
	}
	report.Count = len(report.Findings)
	return report
}

func Redact(documents []clipoutput.Document, selected map[string]bool) ([]clipoutput.Document, Report) {
	redacted := make([]clipoutput.Document, len(documents))
	copy(redacted, documents)
	report := Report{Version: Version, ByType: make(map[string]int), Findings: []Finding{}}
	for documentIndex, document := range documents {
		lines := strings.Split(strings.ReplaceAll(document.Text, "\r\n", "\n"), "\n")
		for lineIndex, line := range lines {
			findings := detectLine(line, selected)
			for index := range findings {
				findings[index].Source = document.Source
				findings[index].Line = lineIndex + 1
				report.Findings = append(report.Findings, findings[index])
				report.ByType[findings[index].Type]++
			}
			for index := len(findings) - 1; index >= 0; index-- {
				finding := findings[index]
				line = line[:finding.start] + "[REDACTED:" + strings.ToUpper(finding.Type) + "]" + line[finding.end:]
			}
			lines[lineIndex] = line
		}
		redacted[documentIndex].Text = strings.Join(lines, "\n")
	}
	report.Count = len(report.Findings)
	return redacted, report
}

func Render(report Report, format string) (string, error) {
	switch strings.ToLower(format) {
	case "json":
		encoded, err := json.MarshalIndent(report, "", "  ")
		return string(encoded), err
	case "jsonl":
		lines := make([]string, 0, len(report.Findings))
		for _, finding := range report.Findings {
			encoded, err := json.Marshal(finding)
			if err != nil {
				return "", err
			}
			lines = append(lines, string(encoded))
		}
		return strings.Join(lines, "\n"), nil
	case "csv":
		return renderCSV(report)
	case "markdown":
		var output strings.Builder
		fmt.Fprintf(&output, "# Sensitive-data report\n\n**Findings:** %d\n\n", report.Count)
		for _, finding := range report.Findings {
			fmt.Fprintf(&output, "- `%s` at `%s:%d` — `%s`\n", finding.Type, finding.Source, finding.Line, finding.Preview)
		}
		return strings.TrimSpace(output.String()), nil
	case "text":
		var output strings.Builder
		fmt.Fprintf(&output, "Sensitive findings: %d\n", report.Count)
		for _, finding := range report.Findings {
			fmt.Fprintf(&output, "%s  %s:%d  %s\n", finding.Type, finding.Source, finding.Line, finding.Preview)
		}
		return strings.TrimSpace(output.String()), nil
	default:
		return "", fmt.Errorf("unsupported sensitive-report format %q", format)
	}
}

func detectLine(line string, selected map[string]bool) []Finding {
	var candidates []Finding
	for _, detector := range detectors {
		if !selected[detector.typeName] {
			continue
		}
		for _, location := range detector.pattern.FindAllStringIndex(line, -1) {
			value := line[location[0]:location[1]]
			if detector.valid(value) && (detector.typeName != "phone" || isolatedNumber(line, location[0], location[1])) {
				candidates = append(candidates, Finding{Type: detector.typeName, Preview: mask(value), start: location[0], end: location[1]})
			}
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].start != candidates[j].start {
			return candidates[i].start < candidates[j].start
		}
		return candidates[i].end > candidates[j].end
	})
	result := make([]Finding, 0, len(candidates))
	for _, candidate := range candidates {
		if len(result) > 0 && candidate.start < result[len(result)-1].end {
			continue
		}
		result = append(result, candidate)
	}
	return result
}

func isolatedNumber(line string, start, end int) bool {
	if start > 0 {
		prefix := strings.TrimRight(line[:start], " .-()")
		if prefix != "" && prefix[len(prefix)-1] >= '0' && prefix[len(prefix)-1] <= '9' {
			return false
		}
	}
	if end < len(line) {
		suffix := strings.TrimLeft(line[end:], " .-()")
		if suffix != "" && suffix[0] >= '0' && suffix[0] <= '9' {
			return false
		}
	}
	return true
}

func mask(value string) string {
	runes := []rune(strings.TrimSpace(value))
	if len(runes) <= 4 {
		return strings.Repeat("•", len(runes))
	}
	return string(runes[:2]) + strings.Repeat("•", len(runes)-4) + string(runes[len(runes)-2:])
}

func validCard(value string) bool {
	digits := digitsOnly(value)
	if len(digits) < 13 || len(digits) > 19 || allSame(digits) {
		return false
	}
	sum := 0
	parity := len(digits) % 2
	for index, character := range digits {
		digit := int(character - '0')
		if index%2 == parity {
			digit *= 2
			if digit > 9 {
				digit -= 9
			}
		}
		sum += digit
	}
	return sum%10 == 0
}

func validIPv4(value string) bool {
	parts := strings.Split(value, ".")
	for _, part := range parts {
		number, err := strconv.Atoi(part)
		if err != nil || number > 255 || (len(part) > 1 && part[0] == '0') {
			return false
		}
	}
	return len(parts) == 4
}

func validPhone(value string) bool {
	digits := digitsOnly(value)
	return len(digits) >= 10 && len(digits) <= 15 && !allSame(digits)
}

func digitsOnly(value string) string {
	var result strings.Builder
	for _, character := range value {
		if character >= '0' && character <= '9' {
			result.WriteRune(character)
		}
	}
	return result.String()
}

func allSame(value string) bool {
	for index := 1; index < len(value); index++ {
		if value[index] != value[0] {
			return false
		}
	}
	return value != ""
}

func alwaysValid(string) bool { return true }

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func renderCSV(report Report) (string, error) {
	var output bytes.Buffer
	writer := csv.NewWriter(&output)
	if err := writer.Write([]string{"type", "source", "line", "preview"}); err != nil {
		return "", err
	}
	for _, finding := range report.Findings {
		if err := writer.Write([]string{finding.Type, finding.Source, strconv.Itoa(finding.Line), finding.Preview}); err != nil {
			return "", err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return "", err
	}
	return strings.TrimSuffix(output.String(), "\n"), nil
}
