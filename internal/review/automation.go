package review

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/upendra7470/clip/internal/parser"
)

const maxAutomationFiles = 1000

// AutomationResult summarizes the files produced by a completed template run.
type AutomationResult struct {
	Directory  string
	Accepted   int
	Exceptions int
	Reports    []string
}

type automationRun struct {
	result     AutomationResult
	plan       extractionTemplate
	pending    document
	records    *csv.Writer
	evidence   *csv.Writer
	exceptions *csv.Writer
}

// ApplyFolder processes one scan at a time. Accepted records go directly to
// CSV, while only exceptions are retained for the bounded review reports.
func ApplyFolder(ctx context.Context, input, destination, templatePath string, selection parser.Selection) (result AutomationResult, err error) {
	plan, err := loadTemplate(templatePath)
	if err != nil {
		return result, fmt.Errorf("loading template: %w", err)
	}
	paths, err := scanPaths(input)
	if err != nil {
		return result, err
	}
	if len(paths) < 1 || len(paths) > maxAutomationFiles {
		return result, fmt.Errorf("template automation requires 1 to %d supported files in a folder", maxAutomationFiles)
	}
	destination, err = filepath.Abs(destination)
	if err != nil {
		return result, err
	}
	if err := os.Mkdir(destination, 0700); err != nil {
		return result, fmt.Errorf("creating a new output directory: %w", err)
	}
	var outputs []*os.File
	var run automationRun
	defer func() {
		for _, file := range outputs {
			err = errors.Join(err, file.Close())
		}
		if err != nil {
			for _, file := range outputs {
				err = errors.Join(err, os.Remove(file.Name()))
			}
			for _, report := range run.result.Reports {
				err = errors.Join(err, os.Remove(report))
			}
			err = errors.Join(err, os.Remove(destination))
			result = AutomationResult{}
		}
	}()

	run = automationRun{
		result: AutomationResult{Directory: destination}, plan: plan,
		pending: document{Name: plan.Name + " exceptions", Batch: true},
	}
	for _, output := range []struct {
		name   string
		writer **csv.Writer
	}{
		{"records.csv", &run.records},
		{"evidence.csv", &run.evidence},
		{"exceptions.csv", &run.exceptions},
	} {
		file, err := os.OpenFile(filepath.Join(destination, output.name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return result, err
		}
		outputs = append(outputs, file)
		*output.writer = csv.NewWriter(file)
	}
	header := []string{"source", "page"}
	for _, field := range plan.Fields {
		header = append(header, "field:"+field.Name)
	}
	_ = run.records.Write(header)
	_ = run.evidence.Write([]string{"source", "page", "field", "scan", "word", "left", "top", "right", "bottom"})
	_ = run.exceptions.Write([]string{"source", "page", "reason"})

	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if err := run.processDocument(ctx, path, selection); err != nil {
			return result, err
		}
	}
	if err := run.flushReport(); err != nil {
		return result, err
	}
	for _, writer := range []*csv.Writer{run.records, run.evidence, run.exceptions} {
		writer.Flush()
		if err := writer.Error(); err != nil {
			return result, err
		}
	}
	return run.result, nil
}

func (run *automationRun) processDocument(ctx context.Context, path string, selection parser.Selection) error {
	doc, err := read(ctx, path, selection)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return run.addException(page{Source: filepath.Base(path), Number: 1, Warnings: []string{err.Error()}}, false, "")
	}
	pageScans := make([][][][]reviewWord, len(doc.Pages))
	marker := labelWords(run.plan.Marker)
	markerFound := len(marker) == 0
	for i, page := range doc.Pages {
		if err := json.Unmarshal([]byte(page.Evidence), &pageScans[i]); err != nil {
			return fmt.Errorf("reading OCR evidence: %w", err)
		}
		if !markerFound && pageContains(pageScans[i], marker) {
			markerFound = true
		}
	}
	for i, page := range doc.Pages {
		number := strconv.Itoa(page.Number)
		page.TemplateMatched = markerFound
		if !markerFound {
			page.Warnings = append(page.Warnings, "Document marker not found")
		} else {
			matches := make([]fieldMatch, len(run.plan.Fields))
			for j, field := range run.plan.Fields {
				matches[j] = findTemplateField(pageScans[i], field)
				if matches[j].issue != "" {
					page.Warnings = append(page.Warnings, field.Name+": "+matches[j].issue)
				}
			}
			if issue := totalIssue(run.plan.Fields, matches); issue != "" {
				page.Warnings = append(page.Warnings, issue)
			}
			if len(page.Warnings) == 0 {
				if err := run.accept(page, number, matches); err != nil {
					return err
				}
				continue
			}
		}
		if err := run.addException(page, doc.PDF, number); err != nil {
			return err
		}
	}
	return nil
}

func (run *automationRun) accept(page page, number string, matches []fieldMatch) error {
	source := safeCSVValue(page.Source)
	row := []string{source, number}
	for index, match := range matches {
		field := safeCSVValue(run.plan.Fields[index].Name)
		row = append(row, safeCSVValue(match.value))
		for word, box := range match.boxes {
			evidence := []string{source, number, field, strconv.Itoa(match.scan), strconv.Itoa(word + 1)}
			for _, coordinate := range box {
				evidence = append(evidence, strconv.FormatFloat(coordinate, 'f', 6, 64))
			}
			if err := run.evidence.Write(evidence); err != nil {
				return err
			}
		}
	}
	run.result.Accepted++
	return run.records.Write(row)
}

func (run *automationRun) addException(page page, pdf bool, number string) error {
	size := len(page.Evidence) + len(page.Text)
	for _, scan := range page.Scans {
		size += len(scan)
	}
	if len(run.pending.Pages) >= maxScans || run.pending.reportBytes+size > maxReportData {
		if err := run.flushReport(); err != nil {
			return err
		}
	}
	run.pending.Pages = append(run.pending.Pages, page)
	run.pending.reportBytes += size
	run.pending.PDF = run.pending.PDF || pdf
	run.result.Exceptions++
	return run.exceptions.Write([]string{safeCSVValue(page.Source), number, safeCSVValue(strings.Join(page.Warnings, "; "))})
}

func (run *automationRun) flushReport() error {
	if len(run.pending.Pages) == 0 {
		return nil
	}
	if len(run.result.Reports) == 0 {
		data, err := json.Marshal(run.plan)
		if err != nil {
			return err
		}
		run.pending.Template = string(data)
		run.pending.TemplateMarker = run.plan.Marker
	}
	filename := fmt.Sprintf("exceptions-%03d.html", len(run.result.Reports)+1)
	path := filepath.Join(run.result.Directory, filename)
	if err := writeReport(path, run.pending); err != nil {
		return err
	}
	run.result.Reports = append(run.result.Reports, path)
	run.pending.Pages = nil
	run.pending.reportBytes = 0
	run.pending.PDF = false
	return nil
}

func safeCSVValue(value string) string {
	trimmed := strings.TrimLeftFunc(value, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || r == '\ufeff'
	})
	if len(trimmed) > 0 && strings.ContainsRune("=+@-", rune(trimmed[0])) {
		return "'" + value
	}
	return value
}
