// Package intelligence provides deterministic, offline document analysis.
package intelligence

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode"

	clipoutput "github.com/upendra7470/clip/internal/output"
)

const Version = "3.0"

type Citation struct {
	Source string  `json:"source"`
	Line   int     `json:"line"`
	Text   string  `json:"text"`
	Score  float64 `json:"score,omitempty"`
}

type Comparison struct {
	LeftSource      string   `json:"left_source"`
	RightSource     string   `json:"right_source"`
	Similarity      float64  `json:"similarity"`
	SharedTerms     []string `json:"shared_terms,omitempty"`
	OnlyInLeft      []string `json:"only_in_left,omitempty"`
	OnlyInRight     []string `json:"only_in_right,omitempty"`
	LeftCharacters  int      `json:"left_characters"`
	RightCharacters int      `json:"right_characters"`
}

type Result struct {
	Version    string      `json:"version"`
	Mode       string      `json:"mode"`
	Query      string      `json:"query,omitempty"`
	Citations  []Citation  `json:"citations,omitempty"`
	Comparison *Comparison `json:"comparison,omitempty"`
}

type sentence struct {
	Citation
	document int
	order    int
	tokens   []string
}

func Summarize(documents []clipoutput.Document, limit int) (Result, error) {
	if limit < 1 || limit > 50 {
		return Result{}, fmt.Errorf("summary sentence count must be between 1 and 50")
	}
	sentences := collectSentences(documents)
	if len(sentences) == 0 {
		return Result{}, fmt.Errorf("documents contain no readable sentences")
	}
	frequencies := termFrequencies(sentences)
	for index := range sentences {
		var total float64
		for _, token := range sentences[index].tokens {
			total += frequencies[token]
		}
		if len(sentences[index].tokens) > 0 {
			sentences[index].Score = total / math.Sqrt(float64(len(sentences[index].tokens)))
		}
	}
	sort.SliceStable(sentences, func(i, j int) bool { return sentences[i].Score > sentences[j].Score })
	if limit > len(sentences) {
		limit = len(sentences)
	}
	selected := append([]sentence(nil), sentences[:limit]...)
	sort.Slice(selected, func(i, j int) bool {
		if selected[i].document != selected[j].document {
			return selected[i].document < selected[j].document
		}
		return selected[i].order < selected[j].order
	})
	return Result{Version: Version, Mode: "summary", Citations: citations(selected)}, nil
}

func Ask(documents []clipoutput.Document, query string, limit int) (Result, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return Result{}, fmt.Errorf("question cannot be empty")
	}
	if limit < 1 || limit > 50 {
		return Result{}, fmt.Errorf("evidence limit must be between 1 and 50")
	}
	queryTokens := uniqueTokens(tokenize(query))
	if len(queryTokens) == 0 {
		return Result{}, fmt.Errorf("question contains no searchable words")
	}
	sentences := collectSentences(documents)
	queryLower := strings.ToLower(query)
	for index := range sentences {
		set := tokenSet(sentences[index].tokens)
		matches := 0
		for _, token := range queryTokens {
			if set[token] {
				matches++
			}
		}
		if matches == 0 {
			continue
		}
		sentences[index].Score = float64(matches) / float64(len(queryTokens))
		if strings.Contains(strings.ToLower(sentences[index].Text), queryLower) {
			sentences[index].Score += 1
		}
		sentences[index].Score += float64(matches) / math.Sqrt(float64(len(sentences[index].tokens)+1))
	}
	sort.SliceStable(sentences, func(i, j int) bool { return sentences[i].Score > sentences[j].Score })
	selected := make([]sentence, 0, limit)
	for _, item := range sentences {
		if item.Score <= 0 {
			break
		}
		selected = append(selected, item)
		if len(selected) == limit {
			break
		}
	}
	if len(selected) == 0 {
		return Result{}, fmt.Errorf("no supporting evidence found for the question")
	}
	return Result{Version: Version, Mode: "question", Query: query, Citations: citations(selected)}, nil
}

func Compare(left, right clipoutput.Document) (Result, error) {
	leftTokens := tokenSet(tokenize(left.Text))
	rightTokens := tokenSet(tokenize(right.Text))
	if len(leftTokens) == 0 || len(rightTokens) == 0 {
		return Result{}, fmt.Errorf("both documents must contain readable text")
	}
	shared := intersection(leftTokens, rightTokens)
	leftOnly := difference(leftTokens, rightTokens)
	rightOnly := difference(rightTokens, leftTokens)
	unionSize := len(leftTokens) + len(rightTokens) - len(shared)
	comparison := &Comparison{
		LeftSource:      left.Source,
		RightSource:     right.Source,
		Similarity:      float64(len(shared)) / float64(unionSize),
		SharedTerms:     capStrings(shared, 20),
		OnlyInLeft:      capStrings(leftOnly, 20),
		OnlyInRight:     capStrings(rightOnly, 20),
		LeftCharacters:  len([]rune(left.Text)),
		RightCharacters: len([]rune(right.Text)),
	}
	return Result{Version: Version, Mode: "comparison", Comparison: comparison}, nil
}

func Render(result Result, format string) (string, error) {
	switch strings.ToLower(format) {
	case "json":
		encoded, err := json.MarshalIndent(result, "", "  ")
		return string(encoded), err
	case "jsonl":
		return renderJSONL(result)
	case "csv":
		return renderCSV(result)
	case "markdown":
		return renderMarkdown(result), nil
	case "text":
		return renderText(result), nil
	default:
		return "", fmt.Errorf("unsupported intelligence output format %q", format)
	}
}

func collectSentences(documents []clipoutput.Document) []sentence {
	var result []sentence
	order := 0
	for documentIndex, document := range documents {
		for lineIndex, line := range strings.Split(strings.ReplaceAll(document.Text, "\r\n", "\n"), "\n") {
			for _, part := range splitSentences(line) {
				tokens := tokenize(part)
				if len(tokens) == 0 {
					continue
				}
				result = append(result, sentence{Citation: Citation{Source: document.Source, Line: lineIndex + 1, Text: part}, document: documentIndex, order: order, tokens: tokens})
				order++
			}
		}
	}
	return result
}

func splitSentences(line string) []string {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil
	}
	var parts []string
	start := 0
	runes := []rune(line)
	for index, value := range runes {
		if value != '.' && value != '!' && value != '?' && value != ';' {
			continue
		}
		if index+1 < len(runes) && !unicode.IsSpace(runes[index+1]) {
			continue
		}
		part := strings.TrimSpace(string(runes[start : index+1]))
		if part != "" {
			parts = append(parts, part)
		}
		start = index + 1
	}
	if tail := strings.TrimSpace(string(runes[start:])); tail != "" {
		parts = append(parts, tail)
	}
	return parts
}

func tokenize(value string) []string {
	words := strings.FieldsFunc(strings.ToLower(value), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	result := make([]string, 0, len(words))
	for _, word := range words {
		if len([]rune(word)) < 2 || stopwords[word] {
			continue
		}
		result = append(result, word)
	}
	return result
}

func termFrequencies(sentences []sentence) map[string]float64 {
	counts := make(map[string]int)
	maximum := 1
	for _, sentence := range sentences {
		for _, token := range sentence.tokens {
			counts[token]++
			if counts[token] > maximum {
				maximum = counts[token]
			}
		}
	}
	result := make(map[string]float64, len(counts))
	for token, count := range counts {
		result[token] = float64(count) / float64(maximum)
	}
	return result
}

func citations(sentences []sentence) []Citation {
	result := make([]Citation, len(sentences))
	for index := range sentences {
		result[index] = sentences[index].Citation
		result[index].Score = math.Round(result[index].Score*10000) / 10000
	}
	return result
}

func tokenSet(tokens []string) map[string]bool {
	result := make(map[string]bool, len(tokens))
	for _, token := range tokens {
		result[token] = true
	}
	return result
}

func uniqueTokens(tokens []string) []string {
	set := tokenSet(tokens)
	result := make([]string, 0, len(set))
	for token := range set {
		result = append(result, token)
	}
	sort.Strings(result)
	return result
}

func intersection(left, right map[string]bool) []string {
	var result []string
	for value := range left {
		if right[value] {
			result = append(result, value)
		}
	}
	sort.Strings(result)
	return result
}

func difference(left, right map[string]bool) []string {
	var result []string
	for value := range left {
		if !right[value] {
			result = append(result, value)
		}
	}
	sort.Strings(result)
	return result
}

func capStrings(values []string, limit int) []string {
	if len(values) > limit {
		return values[:limit]
	}
	return values
}

func renderText(result Result) string {
	if result.Comparison != nil {
		comparison := result.Comparison
		return fmt.Sprintf("Similarity: %.1f%%\nShared terms: %s\nOnly in %s: %s\nOnly in %s: %s",
			comparison.Similarity*100, strings.Join(comparison.SharedTerms, ", "), comparison.LeftSource,
			strings.Join(comparison.OnlyInLeft, ", "), comparison.RightSource, strings.Join(comparison.OnlyInRight, ", "))
	}
	var output strings.Builder
	if result.Query != "" {
		fmt.Fprintf(&output, "Question: %s\n\nSupporting evidence:\n", result.Query)
	}
	for index, citation := range result.Citations {
		if index > 0 {
			output.WriteByte('\n')
		}
		fmt.Fprintf(&output, "%s [%s:%d]", citation.Text, citation.Source, citation.Line)
	}
	return output.String()
}

func renderMarkdown(result Result) string {
	if result.Comparison != nil {
		comparison := result.Comparison
		return fmt.Sprintf("# Document comparison\n\n- **Similarity:** %.1f%%\n- **Shared terms:** %s\n- **Only in `%s`:** %s\n- **Only in `%s`:** %s",
			comparison.Similarity*100, strings.Join(comparison.SharedTerms, ", "), comparison.LeftSource,
			strings.Join(comparison.OnlyInLeft, ", "), comparison.RightSource, strings.Join(comparison.OnlyInRight, ", "))
	}
	var output strings.Builder
	if result.Query == "" {
		output.WriteString("# Cited summary\n\n")
	} else {
		fmt.Fprintf(&output, "# Evidence\n\n**Question:** %s\n\n", result.Query)
	}
	for _, citation := range result.Citations {
		fmt.Fprintf(&output, "- %s _[%s:%d]_\n", citation.Text, citation.Source, citation.Line)
	}
	return strings.TrimSpace(output.String())
}

func renderJSONL(result Result) (string, error) {
	if result.Comparison != nil {
		encoded, err := json.Marshal(result)
		return string(encoded), err
	}
	var lines []string
	for _, citation := range result.Citations {
		row := struct {
			Version  string   `json:"version"`
			Mode     string   `json:"mode"`
			Query    string   `json:"query,omitempty"`
			Citation Citation `json:"citation"`
		}{result.Version, result.Mode, result.Query, citation}
		encoded, err := json.Marshal(row)
		if err != nil {
			return "", err
		}
		lines = append(lines, string(encoded))
	}
	return strings.Join(lines, "\n"), nil
}

func renderCSV(result Result) (string, error) {
	var output bytes.Buffer
	writer := csv.NewWriter(&output)
	if result.Comparison != nil {
		if err := writer.Write([]string{"left_source", "right_source", "similarity", "shared_terms", "only_in_left", "only_in_right"}); err != nil {
			return "", err
		}
		comparison := result.Comparison
		if err := writer.Write([]string{comparison.LeftSource, comparison.RightSource, fmt.Sprintf("%.4f", comparison.Similarity), strings.Join(comparison.SharedTerms, "|"), strings.Join(comparison.OnlyInLeft, "|"), strings.Join(comparison.OnlyInRight, "|")}); err != nil {
			return "", err
		}
	} else {
		if err := writer.Write([]string{"mode", "query", "source", "line", "score", "text"}); err != nil {
			return "", err
		}
		for _, citation := range result.Citations {
			if err := writer.Write([]string{result.Mode, result.Query, citation.Source, fmt.Sprint(citation.Line), fmt.Sprintf("%.4f", citation.Score), citation.Text}); err != nil {
				return "", err
			}
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return "", err
	}
	return strings.TrimSuffix(output.String(), "\n"), nil
}

var stopwords = map[string]bool{
	"a": true, "an": true, "and": true, "are": true, "as": true, "at": true, "be": true, "been": true,
	"by": true, "for": true, "from": true, "has": true, "have": true, "he": true, "her": true, "his": true,
	"in": true, "is": true, "it": true, "its": true, "of": true, "on": true, "or": true, "our": true, "she": true,
	"that": true, "the": true, "their": true, "this": true, "to": true, "was": true, "were": true, "will": true,
	"what": true, "when": true, "where": true, "which": true, "who": true, "why": true, "how": true,
	"with": true, "you": true, "your": true,
}
