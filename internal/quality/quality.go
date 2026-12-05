// Package quality provides deterministic extraction-quality diagnostics.
package quality

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	clipoutput "github.com/upendra7470/clip/internal/output"
)

const Version = "3.3"

type Document struct {
	Source            string   `json:"source"`
	Score             float64  `json:"score"`
	Characters        int      `json:"characters"`
	Words             int      `json:"words"`
	Lines             int      `json:"lines"`
	AlphanumericRatio float64  `json:"alphanumeric_ratio"`
	SingleTokenRatio  float64  `json:"single_token_ratio"`
	ReplacementRunes  int      `json:"replacement_runes"`
	ControlRunes      int      `json:"control_runes"`
	SuspiciousTokens  int      `json:"suspicious_tokens"`
	Warnings          []string `json:"warnings,omitempty"`
}

type Report struct {
	Version   string     `json:"version"`
	Overall   float64    `json:"overall_score"`
	Documents []Document `json:"documents"`
}

func Analyze(documents []clipoutput.Document) (Report, error) {
	if len(documents) == 0 {
		return Report{}, fmt.Errorf("quality analysis requires at least one document")
	}
	report := Report{Version: Version, Documents: make([]Document, 0, len(documents))}
	weightedScore := 0.0
	totalWeight := 0
	for _, input := range documents {
		document := analyzeDocument(input)
		report.Documents = append(report.Documents, document)
		weight := document.Characters
		if weight < 1 {
			weight = 1
		}
		weightedScore += document.Score * float64(weight)
		totalWeight += weight
	}
	report.Overall = round(weightedScore / float64(totalWeight))
	return report, nil
}

func Render(report Report, format string) (string, error) {
	switch strings.ToLower(format) {
	case "json":
		encoded, err := json.MarshalIndent(report, "", "  ")
		return string(encoded), err
	case "jsonl":
		lines := make([]string, 0, len(report.Documents))
		for _, document := range report.Documents {
			encoded, err := json.Marshal(document)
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
		fmt.Fprintf(&output, "# Extraction quality\n\n**Overall score:** %.1f / 100\n\n", report.Overall)
		for _, document := range report.Documents {
			fmt.Fprintf(&output, "## %s\n\n- Score: %.1f\n- Words: %d\n- Characters: %d\n- Alphanumeric ratio: %.3f\n", document.Source, document.Score, document.Words, document.Characters, document.AlphanumericRatio)
			for _, warning := range document.Warnings {
				fmt.Fprintf(&output, "- Warning: %s\n", warning)
			}
			output.WriteByte('\n')
		}
		return strings.TrimSpace(output.String()), nil
	case "text":
		var output strings.Builder
		fmt.Fprintf(&output, "Overall extraction quality: %.1f/100\n", report.Overall)
		for _, document := range report.Documents {
			fmt.Fprintf(&output, "%s  score=%.1f words=%d chars=%d", document.Source, document.Score, document.Words, document.Characters)
			if len(document.Warnings) > 0 {
				fmt.Fprintf(&output, " warnings=%s", strings.Join(document.Warnings, "; "))
			}
			output.WriteByte('\n')
		}
		return strings.TrimSpace(output.String()), nil
	default:
		return "", fmt.Errorf("unsupported quality-report format %q", format)
	}
}

func analyzeDocument(input clipoutput.Document) Document {
	document := Measure(input.Text)
	document.Source = input.Source
	return document
}

// Measure scores text using the same heuristics as a document quality report.
func Measure(text string) Document {
	document := Document{Characters: utf8.RuneCountInString(text), Lines: lineCount(text), Warnings: []string{}}
	words := strings.Fields(text)
	document.Words = len(words)
	if document.Characters == 0 || document.Words == 0 {
		document.Score = 0
		document.Warnings = append(document.Warnings, "no readable text")
		return document
	}

	alphanumeric := 0
	singleTokens := 0
	for _, value := range text {
		switch {
		case value == unicode.ReplacementChar:
			document.ReplacementRunes++
		case unicode.IsControl(value) && value != '\n' && value != '\r' && value != '\t':
			document.ControlRunes++
		}
		if unicode.IsLetter(value) || unicode.IsNumber(value) {
			alphanumeric++
		}
	}
	for _, word := range words {
		clean := strings.TrimFunc(word, func(value rune) bool { return !unicode.IsLetter(value) && !unicode.IsNumber(value) })
		if utf8.RuneCountInString(clean) == 1 {
			singleTokens++
		}
		if mixedOCRToken(clean) {
			document.SuspiciousTokens++
		}
	}
	document.AlphanumericRatio = roundRatio(float64(alphanumeric) / float64(document.Characters))
	document.SingleTokenRatio = roundRatio(float64(singleTokens) / float64(document.Words))

	penalty := 0.0
	if document.AlphanumericRatio < 0.55 {
		penalty += math.Min(30, (0.55-document.AlphanumericRatio)*80)
		document.Warnings = append(document.Warnings, "low letter-and-number density")
	}
	if document.SingleTokenRatio > 0.25 {
		penalty += math.Min(20, (document.SingleTokenRatio-0.25)*45)
		document.Warnings = append(document.Warnings, "many isolated one-character tokens")
	}
	if document.ReplacementRunes > 0 {
		penalty += math.Min(35, float64(document.ReplacementRunes)*8)
		document.Warnings = append(document.Warnings, "Unicode replacement characters detected")
	}
	if document.ControlRunes > 0 {
		penalty += math.Min(25, float64(document.ControlRunes)*8)
		document.Warnings = append(document.Warnings, "unexpected control characters detected")
	}
	if document.SuspiciousTokens > 0 {
		penalty += math.Min(25, float64(document.SuspiciousTokens)/float64(document.Words)*100)
		document.Warnings = append(document.Warnings, "possible letter-digit OCR substitutions")
	}
	if document.Words < 3 {
		penalty += 20
		document.Warnings = append(document.Warnings, "too little text for a reliable score")
	}
	document.Score = round(math.Max(0, 100-penalty))
	return document
}

func mixedOCRToken(value string) bool {
	if utf8.RuneCountInString(value) < 3 {
		return false
	}
	letters := 0
	digits := 0
	for _, character := range value {
		if unicode.IsLetter(character) {
			letters++
		}
		if unicode.IsDigit(character) {
			digits++
		}
	}
	return letters > 0 && digits > 0
}

func lineCount(text string) int {
	if text == "" {
		return 0
	}
	return strings.Count(strings.ReplaceAll(text, "\r\n", "\n"), "\n") + 1
}

func round(value float64) float64 { return math.Round(value*10) / 10 }

func roundRatio(value float64) float64 { return math.Round(value*10000) / 10000 }

func renderCSV(report Report) (string, error) {
	var output bytes.Buffer
	writer := csv.NewWriter(&output)
	if err := writer.Write([]string{"source", "score", "characters", "words", "lines", "alphanumeric_ratio", "single_token_ratio", "replacement_runes", "control_runes", "suspicious_tokens", "warnings"}); err != nil {
		return "", err
	}
	for _, document := range report.Documents {
		row := []string{document.Source, fmt.Sprintf("%.1f", document.Score), fmt.Sprint(document.Characters), fmt.Sprint(document.Words), fmt.Sprint(document.Lines), fmt.Sprintf("%.4f", document.AlphanumericRatio), fmt.Sprintf("%.4f", document.SingleTokenRatio), fmt.Sprint(document.ReplacementRunes), fmt.Sprint(document.ControlRunes), fmt.Sprint(document.SuspiciousTokens), strings.Join(document.Warnings, "|")}
		if err := writer.Write(row); err != nil {
			return "", err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return "", err
	}
	return strings.TrimSuffix(output.String(), "\n"), nil
}
