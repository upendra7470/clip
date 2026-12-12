package main

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"

	"github.com/upendra7470/clip/internal/application"
	clipoutput "github.com/upendra7470/clip/internal/output"
	"github.com/upendra7470/clip/internal/parser"
)

func listDocumentUnits(resolvedPath string, parserObj parser.Parser, ctx context.Context, stdout io.Writer) error {
	fmt.Fprintf(stdout, "Document: %s\n", resolvedPath)

	// Detect format from file extension
	ext := strings.ToLower(filepath.Ext(resolvedPath))
	ext = strings.TrimPrefix(ext, ".")
	fmt.Fprintf(stdout, "Format: %s\n", strings.ToUpper(ext))

	// Get range unit
	rangeUnit := parser.RangeUnit("blocks")
	if rangeParser, ok := parserObj.(parser.RangeParser); ok {
		rangeUnit = rangeParser.GetRangeUnit()
	}
	fmt.Fprintf(stdout, "Range unit: %s\n", rangeUnit)

	// Try to list units
	if lister, ok := parserObj.(parser.DocumentLister); ok {
		total, unitNames, err := lister.ListUnits(ctx, parser.ParseRequest{File: resolvedPath})
		if err != nil {
			return fmt.Errorf("listing document units: %w", err)
		}

		// Print unit names
		if len(unitNames) > 0 {
			fmt.Fprintf(stdout, "%s:\n", capitalizeUnit(rangeUnit))
			for i, name := range unitNames {
				if name != "" {
					fmt.Fprintf(stdout, "%d. %s\n", i+1, name)
				} else {
					fmt.Fprintf(stdout, "%d.\n", i+1)
				}
			}
		} else {
			fmt.Fprintf(stdout, "%s: %d\n", capitalizeUnit(rangeUnit), total)
		}
	} else {
		fmt.Fprintf(stdout, "%s: %d\n", capitalizeUnit(rangeUnit), 0)
	}
	return nil
}

// capitalizeUnit returns the plural form of the unit name for display.
func capitalizeUnit(unit parser.RangeUnit) string {
	switch unit {
	case parser.RangeUnitPages:
		return "Pages"
	case parser.RangeUnitSections:
		return "Sections"
	case parser.RangeUnitSlides:
		return "Slides"
	case parser.RangeUnitRows:
		return "Rows"
	case parser.RangeUnitLines:
		return "Lines"
	case parser.RangeUnitParagraphs:
		return "Paragraphs"
	case parser.RangeUnitEntries:
		return "Entries"
	case parser.RangeUnitValues:
		return "Values"
	default:
		return string(unit)
	}
}

func writeOCRWarnings(stderr io.Writer, source string, warnings []string) {
	for _, warning := range warnings {
		fmt.Fprintf(stderr, "Warning: %q: %s\n", source, warning)
	}
}

func extractDocuments(ctx context.Context, app *application.Application, paths []string, rangeObj *parser.Range, selection parser.Selection) ([]clipoutput.Document, error) {
	return extractDocumentsWithJobs(ctx, app, paths, rangeObj, selection, 1)
}

func extractDocumentsWithJobs(ctx context.Context, app *application.Application, paths []string, rangeObj *parser.Range, selection parser.Selection, jobs int) ([]clipoutput.Document, error) {
	if jobs < 1 {
		return nil, fmt.Errorf("parallel jobs must be at least one")
	}
	documents := make([]clipoutput.Document, 0, len(paths))
	if jobs == 1 || len(paths) < 2 {
		for _, path := range paths {
			result, err := app.ExtractText(ctx, path, rangeObj, selection)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			documents = append(documents, clipoutput.Document{
				Source:   path,
				Type:     strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), "."),
				Text:     result.Text,
				Warnings: result.Warnings,
			})
		}
		return documents, nil
	}
	if jobs > len(paths) {
		jobs = len(paths)
	}
	documents = make([]clipoutput.Document, len(paths))
	errorsByIndex := make([]error, len(paths))
	tasks := make(chan int)
	var workers sync.WaitGroup
	workers.Add(jobs)
	for worker := 0; worker < jobs; worker++ {
		go func() {
			defer workers.Done()
			for index := range tasks {
				path := paths[index]
				result, err := app.ExtractText(ctx, path, rangeObj, selection)
				if err != nil {
					errorsByIndex[index] = fmt.Errorf("%s: %w", path, err)
					continue
				}
				documents[index] = clipoutput.Document{
					Source:   path,
					Type:     strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), "."),
					Text:     result.Text,
					Warnings: result.Warnings,
				}
			}
		}()
	}
	for index := range paths {
		select {
		case tasks <- index:
		case <-ctx.Done():
			close(tasks)
			workers.Wait()
			return nil, ctx.Err()
		}
	}
	close(tasks)
	workers.Wait()
	for _, err := range errorsByIndex {
		if err != nil {
			return nil, err
		}
	}
	return documents, nil
}
