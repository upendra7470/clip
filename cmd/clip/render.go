package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/upendra7470/clip/internal/intelligence"
	clipoutput "github.com/upendra7470/clip/internal/output"
	"github.com/upendra7470/clip/internal/parser"
	"github.com/upendra7470/clip/internal/quality"
	"github.com/upendra7470/clip/internal/security"
	"github.com/upendra7470/clip/internal/sensitive"
	"github.com/upendra7470/clip/internal/structured"
)

func (c *invocation) render(ctx context.Context, resolvedPath string, info os.FileInfo, rangeObj *parser.Range) int {
	var err error
	paths := []string{resolvedPath}
	if info.IsDir() {
		paths, err = batchFiles(resolvedPath, c.recursiveFlag)
		if err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
	}
	selection := parser.Selection{Smart: c.smartFlag, Enhance: c.enhanceFlag, Language: c.languageFlag, Layout: c.layoutFlag}
	if c.stream {
		for start := 0; start < len(paths); start += c.jobsFlag {
			window := paths[start:min(start+c.jobsFlag, len(paths))]
			group, err := extractDocumentsWithJobs(ctx, c.app, window, rangeObj, selection, c.jobsFlag)
			if err != nil {
				fmt.Fprintln(c.stderr, err)
				return 1
			}
			for _, doc := range group {
				writeOCRWarnings(c.stderr, doc.Source, doc.Warnings)
			}
			lines, err := clipoutput.Render(group, clipoutput.JSONL, c.chunkSize)
			if err == nil && lines != "" {
				_, err = fmt.Fprintln(c.stdout, lines)
			}
			if err != nil {
				fmt.Fprintln(c.stderr, err)
				return 1
			}
		}
		return 0
	}
	documents, err := extractDocumentsWithJobs(ctx, c.app, paths, rangeObj, selection, c.jobsFlag)
	if err != nil {
		fmt.Fprintf(c.stderr, "Error: %v\n", err)
		return 1
	}
	if c.remoteSource != "" && len(documents) == 1 {
		documents[0].Source = c.remoteSource
	}
	for _, document := range documents {
		writeOCRWarnings(c.stderr, document.Source, document.Warnings)
	}
	manifestDocuments := append([]clipoutput.Document(nil), documents...)
	if c.qualityFlag {
		report, qualityErr := quality.Analyze(documents)
		if qualityErr != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", qualityErr)
			return 1
		}
		rendered, renderErr := quality.Render(report, string(c.outputFormat))
		if renderErr != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", renderErr)
			return 1
		}
		destination, deliverErr := deliverRaw(c.runContext, rendered, c.outputPath, c.stdoutFlag, c.clipboardAdapter, c.stdout)
		if deliverErr != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", deliverErr)
			return 1
		}
		statusWriter := c.stdout
		if c.stdoutFlag {
			statusWriter = c.stderr
		}
		if manifestErr := writeExtractionManifest(c.manifestFlag, manifestDocuments, rendered, destination, manifestOptions(c.outputFormat, c.layoutFlag, c.languageFlag, "quality", c.smartFlag, c.enhanceFlag, false)); manifestErr != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", manifestErr)
			return 1
		}
		if c.manifestFlag != "" {
			fmt.Fprintf(statusWriter, "✓ Manifest written → %s\n", c.manifestFlag)
		}
		if report.Overall < c.minQualityFlag {
			fmt.Fprintf(c.stderr, "✗ Quality %.1f is below required %.1f\n", report.Overall, c.minQualityFlag)
			return 1
		}
		fmt.Fprintf(statusWriter, "✓ Extraction quality %.1f/100 → %s\n", report.Overall, destination)
		return 0
	}
	redactionCount := 0
	if c.redactFlag {
		var report sensitive.Report
		documents, report = sensitive.Redact(documents, c.sensitiveTypes)
		redactionCount = report.Count
	}
	if c.sensitiveFlag {
		report := sensitive.Detect(documents, c.sensitiveTypes)
		rendered, renderErr := sensitive.Render(report, string(c.outputFormat))
		if renderErr != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", renderErr)
			return 1
		}
		destination, deliverErr := deliverRaw(c.runContext, rendered, c.outputPath, c.stdoutFlag, c.clipboardAdapter, c.stdout)
		if deliverErr != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", deliverErr)
			return 1
		}
		statusWriter := c.stdout
		if c.stdoutFlag {
			statusWriter = c.stderr
		}
		if manifestErr := writeExtractionManifest(c.manifestFlag, manifestDocuments, rendered, destination, manifestOptions(c.outputFormat, c.layoutFlag, c.languageFlag, "sensitive", c.smartFlag, c.enhanceFlag, c.redactFlag)); manifestErr != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", manifestErr)
			return 1
		}
		if c.manifestFlag != "" {
			fmt.Fprintf(statusWriter, "✓ Manifest written → %s\n", c.manifestFlag)
		}
		fmt.Fprintf(statusWriter, "✓ Sensitive-data scan found %d item(s) → %s\n", report.Count, destination)
		return 0
	}
	if c.intelligenceCommands > 0 {
		var result intelligence.Result
		switch {
		case c.summarizeFlag:
			result, err = intelligence.Summarize(documents, c.sentencesFlag)
		case strings.TrimSpace(c.askFlag) != "":
			result, err = intelligence.Ask(documents, c.askFlag, c.sentencesFlag)
		case strings.TrimSpace(c.compareFlag) != "":
			if info.IsDir() || len(documents) != 1 || rangeObj != nil {
				fmt.Fprintln(c.stderr, "Error: --compare requires two complete document files")
				return 1
			}
			otherPath, resolveErr := c.fileResolver.Resolve(ctx, c.compareFlag)
			if resolveErr != nil {
				fmt.Fprintf(c.stderr, "Error: resolve comparison document: %v\n", resolveErr)
				return 1
			}
			otherInfo, statErr := os.Stat(otherPath)
			if statErr != nil || otherInfo.IsDir() {
				fmt.Fprintln(c.stderr, "Error: --compare requires an accessible document file")
				return 1
			}
			if otherInfo.Size() > security.MaxInputFileSize {
				fmt.Fprintf(c.stderr, "Error: comparison file size %d bytes exceeds maximum allowed %d bytes\n", otherInfo.Size(), security.MaxInputFileSize)
				return 1
			}
			otherDocuments, extractErr := extractDocuments(ctx, c.app, []string{otherPath}, nil, selection)
			if extractErr != nil {
				fmt.Fprintf(c.stderr, "Error: %v\n", extractErr)
				return 1
			}
			if c.redactFlag {
				var otherReport sensitive.Report
				otherDocuments, otherReport = sensitive.Redact(otherDocuments, c.sensitiveTypes)
				redactionCount += otherReport.Count
			}
			manifestDocuments = append(manifestDocuments, otherDocuments...)
			result, err = intelligence.Compare(documents[0], otherDocuments[0])
		}
		if err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		rendered, renderErr := intelligence.Render(result, string(c.outputFormat))
		if renderErr != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", renderErr)
			return 1
		}
		destination, deliverErr := deliverRaw(c.runContext, rendered, c.outputPath, c.stdoutFlag, c.clipboardAdapter, c.stdout)
		if deliverErr != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", deliverErr)
			return 1
		}
		statusWriter := c.stdout
		if c.stdoutFlag {
			statusWriter = c.stderr
		}
		if manifestErr := writeExtractionManifest(c.manifestFlag, manifestDocuments, rendered, destination, manifestOptions(c.outputFormat, c.layoutFlag, c.languageFlag, result.Mode, c.smartFlag, c.enhanceFlag, c.redactFlag)); manifestErr != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", manifestErr)
			return 1
		}
		if c.manifestFlag != "" {
			fmt.Fprintf(statusWriter, "✓ Manifest written → %s\n", c.manifestFlag)
		}
		if c.redactFlag {
			fmt.Fprintf(statusWriter, "✓ Redacted %d sensitive item(s)\n", redactionCount)
		}
		fmt.Fprintf(statusWriter, "✓ Private %s analysis completed → %s\n", result.Mode, destination)
		return 0
	}
	if c.schemaValue != "" {
		payload, err := structured.Extract(c.schemaValue, documents)
		if err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		rendered, err := structured.Render(payload, string(c.outputFormat))
		if err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		destination, err := deliverRaw(c.runContext, rendered, c.outputPath, c.stdoutFlag, c.clipboardAdapter, c.stdout)
		if err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		statusWriter := c.stdout
		if c.stdoutFlag {
			statusWriter = c.stderr
		}
		if manifestErr := writeExtractionManifest(c.manifestFlag, manifestDocuments, rendered, destination, manifestOptions(c.outputFormat, c.layoutFlag, c.languageFlag, "schema:"+c.schemaValue, c.smartFlag, c.enhanceFlag, c.redactFlag)); manifestErr != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", manifestErr)
			return 1
		}
		if c.manifestFlag != "" {
			fmt.Fprintf(statusWriter, "✓ Manifest written → %s\n", c.manifestFlag)
		}
		if c.redactFlag {
			fmt.Fprintf(statusWriter, "✓ Redacted %d sensitive item(s)\n", redactionCount)
		}
		fmt.Fprintf(statusWriter, "✓ Extracted %s data from %d document(s) → %s\n", c.schemaValue, len(documents), destination)
		return 0
	}
	destination, err := deliverDocuments(c.runContext, documents, c.outputFormat, c.chunkSize, c.outputPath, c.stdoutFlag, c.richFlag, c.clipboardAdapter, c.stdout)
	if err != nil {
		fmt.Fprintf(c.stderr, "Error: %v\n", err)
		return 1
	}
	statusWriter := c.stdout
	if c.stdoutFlag {
		statusWriter = c.stderr
	}
	if c.manifestFlag != "" {
		rendered, renderErr := clipoutput.Render(documents, c.outputFormat, c.chunkSize)
		if renderErr != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", renderErr)
			return 1
		}
		if manifestErr := writeExtractionManifest(c.manifestFlag, manifestDocuments, rendered, destination, manifestOptions(c.outputFormat, c.layoutFlag, c.languageFlag, "extract", c.smartFlag, c.enhanceFlag, c.redactFlag)); manifestErr != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", manifestErr)
			return 1
		}
		fmt.Fprintf(statusWriter, "✓ Manifest written → %s\n", c.manifestFlag)
	}
	if c.redactFlag {
		fmt.Fprintf(statusWriter, "✓ Redacted %d sensitive item(s)\n", redactionCount)
	}
	fmt.Fprintf(statusWriter, "✓ Processed %d file(s) as %s → %s\n", len(documents), c.outputFormat, destination)
	return 0
}
