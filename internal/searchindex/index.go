// Package searchindex implements Clip's private, local document index.
package searchindex

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	Version          = 1
	MaxDocumentText  = 2 * 1024 * 1024
	MaxTotalText     = 100 * 1024 * 1024
	DefaultResultMax = 20
)

type Document struct {
	Path       string `json:"path"`
	Type       string `json:"type,omitempty"`
	ModifiedNS int64  `json:"modified_ns"`
	Size       int64  `json:"size"`
	Text       string `json:"text"`
}

type Index struct {
	Version   int        `json:"version"`
	Root      string     `json:"root"`
	UpdatedAt time.Time  `json:"updated_at"`
	Documents []Document `json:"documents"`
}

type Extracted struct {
	Type string
	Text string
}

type Extractor func(context.Context, string) (Extracted, error)

type Stats struct {
	Indexed int
	Reused  int
	Removed int
}

type Result struct {
	Path    string `json:"path"`
	Type    string `json:"type,omitempty"`
	Score   int    `json:"score"`
	Line    int    `json:"line"`
	Snippet string `json:"snippet"`
}

func DefaultPath() (string, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("find user configuration directory: %w", err)
	}
	return filepath.Join(config, "clip", "search-index.json"), nil
}

func Load(path string) (Index, error) {
	file, err := os.Open(path) // #nosec G304 -- the user-selected library path is intentional.
	if err != nil {
		return Index{}, err
	}
	defer file.Close()
	decoder := json.NewDecoder(io.LimitReader(file, MaxTotalText+16*1024*1024))
	var index Index
	if err := decoder.Decode(&index); err != nil {
		return Index{}, fmt.Errorf("decode search index: %w", err)
	}
	if index.Version != Version {
		return Index{}, fmt.Errorf("unsupported search index version %d", index.Version)
	}
	return index, nil
}

func Update(ctx context.Context, indexPath, root string, paths []string, extract Extractor) (Stats, error) {
	if extract == nil {
		return Stats{}, fmt.Errorf("search index extractor is required")
	}
	absoluteRoot, err := filepath.Abs(root)
	if err != nil {
		return Stats{}, fmt.Errorf("resolve index root: %w", err)
	}
	previous := Index{}
	if loaded, loadErr := Load(indexPath); loadErr == nil {
		previous = loaded
	} else if !errors.Is(loadErr, os.ErrNotExist) {
		return Stats{}, loadErr
	}
	existing := make(map[string]Document, len(previous.Documents))
	for _, document := range previous.Documents {
		existing[document.Path] = document
	}

	ordered := append([]string(nil), paths...)
	sort.Strings(ordered)
	documents := make([]Document, 0, len(ordered))
	stats := Stats{}
	totalText := 0
	current := make(map[string]bool, len(ordered))
	for _, path := range ordered {
		select {
		case <-ctx.Done():
			return Stats{}, ctx.Err()
		default:
		}
		absolutePath, err := filepath.Abs(path)
		if err != nil {
			return Stats{}, fmt.Errorf("resolve indexed path: %w", err)
		}
		info, err := os.Stat(absolutePath)
		if err != nil {
			return Stats{}, fmt.Errorf("inspect indexed document: %w", err)
		}
		if !info.Mode().IsRegular() {
			continue
		}
		current[absolutePath] = true
		if cached, ok := existing[absolutePath]; ok && cached.ModifiedNS == info.ModTime().UnixNano() && cached.Size == info.Size() {
			if totalText+len(cached.Text) > MaxTotalText {
				return Stats{}, fmt.Errorf("search index exceeds the %d-byte text limit", MaxTotalText)
			}
			documents = append(documents, cached)
			totalText += len(cached.Text)
			stats.Reused++
			continue
		}
		extracted, err := extract(ctx, absolutePath)
		if err != nil {
			return Stats{}, fmt.Errorf("index %s: %w", absolutePath, err)
		}
		text := truncateUTF8(strings.TrimSpace(extracted.Text), MaxDocumentText)
		if totalText+len(text) > MaxTotalText {
			return Stats{}, fmt.Errorf("search index exceeds the %d-byte text limit", MaxTotalText)
		}
		documents = append(documents, Document{
			Path: absolutePath, Type: extracted.Type, ModifiedNS: info.ModTime().UnixNano(), Size: info.Size(), Text: text,
		})
		totalText += len(text)
		stats.Indexed++
	}
	for path := range existing {
		if !current[path] {
			stats.Removed++
		}
	}
	index := Index{Version: Version, Root: absoluteRoot, UpdatedAt: time.Now().UTC(), Documents: documents}
	if err := save(indexPath, index); err != nil {
		return Stats{}, err
	}
	return stats, nil
}

func Search(index Index, query string, limit int) ([]Result, error) {
	query = strings.TrimSpace(query)
	exact := len(query) >= 2 && query[0] == '"' && query[len(query)-1] == '"'
	if exact {
		query = strings.TrimSpace(query[1 : len(query)-1])
	}
	terms := tokenize(query)
	if len(terms) == 0 {
		return nil, fmt.Errorf("search query must contain a letter or number")
	}
	if limit <= 0 {
		limit = DefaultResultMax
	}
	phrase := strings.ToLower(strings.TrimSpace(query))
	results := make([]Result, 0)
	for _, document := range index.Documents {
		lower := strings.ToLower(document.Text)
		score := 0
		matched := true
		first := -1
		for _, term := range terms {
			count := strings.Count(lower, term)
			if count == 0 {
				matched = false
				break
			}
			score += count * 10
			if position := strings.Index(lower, term); first == -1 || (position >= 0 && position < first) {
				first = position
			}
		}
		if !matched {
			continue
		}
		if phrase != "" && strings.Contains(lower, phrase) {
			score += 50
			first = strings.Index(lower, phrase)
		} else if exact {
			continue
		}
		// Case folding may change byte lengths before the match.
		line := 1 + strings.Count(lower[:first], "\n")
		if len(lower) != len(document.Text) {
			count := utf8.RuneCountInString(lower[:first])
			for offset := range document.Text {
				if count == 0 {
					first = offset
					break
				}
				count--
			}
		}
		results = append(results, Result{Path: document.Path, Type: document.Type, Score: score, Line: line, Snippet: snippet(document.Text, first)})
	}
	sort.Slice(results, func(i, j int) bool {
		if results[i].Score != results[j].Score {
			return results[i].Score > results[j].Score
		}
		return results[i].Path < results[j].Path
	})
	if len(results) > limit {
		results = results[:limit]
	}
	return results, nil
}

func Render(results []Result, format string) (string, error) {
	switch strings.ToLower(format) {
	case "text", "markdown":
		if len(results) == 0 {
			return "No matching documents.", nil
		}
		var output strings.Builder
		for index, result := range results {
			fmt.Fprintf(&output, "%d. %s (line %d)\n   score: %d\n   %s\n", index+1, result.Path, result.Line, result.Score, result.Snippet)
		}
		return strings.TrimSpace(output.String()), nil
	case "json":
		encoded, err := json.MarshalIndent(struct {
			Version int      `json:"version"`
			Results []Result `json:"results"`
		}{Version: Version, Results: results}, "", "  ")
		return string(encoded), err
	case "jsonl":
		var output strings.Builder
		writer := bufio.NewWriter(&output)
		encoder := json.NewEncoder(writer)
		for _, result := range results {
			if err := encoder.Encode(result); err != nil {
				return "", err
			}
		}
		_ = writer.Flush()
		return strings.TrimSuffix(output.String(), "\n"), nil
	default:
		return "", fmt.Errorf("search supports text, markdown, json, or jsonl output")
	}
}

func save(path string, index Index) error {
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return fmt.Errorf("create search index directory: %w", err)
	}
	temporary, err := os.CreateTemp(directory, ".search-index-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary search index: %w", err)
	}
	temporaryPath := temporary.Name()
	cleanup := func() { _ = os.Remove(temporaryPath) }
	defer cleanup()
	if err := temporary.Chmod(0600); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("secure search index: %w", err)
	}
	encoder := json.NewEncoder(temporary)
	if err := encoder.Encode(index); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("encode search index: %w", err)
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("sync search index: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close search index: %w", err)
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return fmt.Errorf("publish search index: %w", err)
	}
	return nil
}

func tokenize(value string) []string {
	seen := map[string]bool{}
	var terms []string
	var word strings.Builder
	flush := func() {
		if word.Len() == 0 {
			return
		}
		term := word.String()
		if !seen[term] {
			seen[term] = true
			terms = append(terms, term)
		}
		word.Reset()
	}
	for _, value := range strings.ToLower(value) {
		if unicode.IsLetter(value) || unicode.IsDigit(value) || (word.Len() > 0 && unicode.IsMark(value)) {
			word.WriteRune(value)
		} else {
			flush()
		}
	}
	flush()
	return terms
}

func truncateUTF8(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	end := limit
	for end > 0 && !utf8.RuneStart(value[end]) {
		end--
	}
	return value[:end]
}

func snippet(text string, position int) string {
	const radius = 120
	if position < 0 {
		position = 0
	}
	start := max(0, position-radius)
	end := min(len(text), position+radius)
	for start > 0 && !utf8.RuneStart(text[start]) {
		start--
	}
	for end < len(text) && !utf8.RuneStart(text[end]) {
		end++
	}
	value := strings.Join(strings.Fields(text[start:end]), " ")
	if start > 0 {
		value = "…" + value
	}
	if end < len(text) {
		value += "…"
	}
	return value
}
