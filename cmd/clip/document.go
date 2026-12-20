package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/upendra7470/clip/internal/detect"
	"github.com/upendra7470/clip/internal/filetype"
	"github.com/upendra7470/clip/internal/parser"
	"github.com/upendra7470/clip/internal/searchablepdf"
	"github.com/upendra7470/clip/internal/security"
)

func (c *invocation) document() int {
	var err error
	if len(c.inputArgs) == 0 {
		showBriefUsage(c.stderr)
		return 1
	}

	// Get the file path and optional range argument
	filePath, rangeArg := getFilePathAndRangeFromArgs(c.inputArgs)
	if filePath == "" {
		fmt.Fprintf(c.stderr, "No file specified\n")
		showBriefUsage(c.stderr)
		return 1
	}
	isRemoteURL := strings.Contains(filePath, "://")
	if isRemoteURL && c.offline {
		fmt.Fprintln(c.stderr, "Offline mode blocks URL input. Choose a local file.")
		return 1
	}
	if isRemoteURL && c.cache {
		fmt.Fprintln(c.stderr, "URL inputs cannot be cached.")
		return 1
	}
	if isRemoteURL && c.manifestFlag != "" {
		fmt.Fprintln(c.stderr, "Error: --manifest is unavailable for temporary remote input")
		return 1
	}
	if (c.stdinFlag || isRemoteURL) && c.searchableFlag && c.outputPath == "" {
		fmt.Fprintln(c.stderr, "Error: temporary stdin or remote searchable PDF input requires --output")
		return 1
	}

	// Parse optional range argument
	var rangeObj *parser.Range
	if rangeArg != "" {
		parsedRange, err := parser.ParseRange(rangeArg)
		if err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			showBriefUsage(c.stderr)
			return 1
		}
		rangeObj = &parsedRange
	}
	if c.searchableFlag && rangeObj != nil {
		fmt.Fprintln(c.stderr, "Error: --make-searchable processes the complete PDF and does not accept a range")
		return 1
	}

	// Create context with timeout to prevent hanging
	ctx, cancel := context.WithTimeout(c.runContext, 5*time.Minute)
	defer cancel()

	// Resolve file path using the resolver
	var resolvedPath string
	if isRemoteURL {
		download, fetchErr := fetchRemoteInput(ctx, filePath)
		if fetchErr != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", fetchErr)
			return 1
		}
		defer download.Cleanup()
		resolvedPath = download.Path
		c.remoteSource = download.Source
	} else {
		if candidateInfo, statErr := os.Stat(filePath); statErr == nil && candidateInfo.IsDir() {
			resolvedPath, err = filepath.Abs(filePath)
			if err != nil {
				fmt.Fprintf(c.stderr, "Error: resolve directory: %v\n", err)
				return 1
			}
		} else {
			resolvedPath, err = c.fileResolver.Resolve(ctx, filePath)
			if err != nil {
				fmt.Fprintf(c.stderr, "Error: %v\n", err)
				return 1
			}
		}
	}
	info, err := os.Stat(resolvedPath)
	if err != nil {
		fmt.Fprintf(c.stderr, "Error: %v\n", err)
		return 1
	}
	if !info.IsDir() && info.Size() > security.MaxInputFileSize {
		fmt.Fprintf(c.stderr, "Error: file size %d bytes exceeds maximum allowed %d bytes\n", info.Size(), security.MaxInputFileSize)
		return 1
	}
	if c.stream && c.outputFormat == "text" {
		if info.IsDir() || !strings.EqualFold(filepath.Ext(resolvedPath), ".txt") || isRemoteURL || rangeObj != nil ||
			c.jobsFlag != 1 || c.chunkSize != 0 || c.cache || c.imageFlag || c.pdfFlag || c.enhanceFlag || c.recursiveFlag {
			fmt.Fprintln(c.stderr, "Use --stream --stdout with one local .txt file, or --format jsonl for a directory.")
			return 1
		}
		if err := streamText(ctx, resolvedPath, c.stdout); err != nil {
			fmt.Fprintln(c.stderr, err)
			return 1
		}
		return 0
	}
	if c.stream && !info.IsDir() {
		fmt.Fprintln(c.stderr, "JSONL streaming requires a directory.")
		return 1
	}
	if !info.IsDir() && c.jobsFlag != 1 {
		fmt.Fprintln(c.stderr, "Error: --jobs requires a directory input")
		return 1
	}
	if c.searchableFlag {
		if info.IsDir() {
			fmt.Fprintln(c.stderr, "Error: --make-searchable requires a PDF file")
			return 1
		}
		detectedType, err := detect.Type(resolvedPath)
		if err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		if detectedType != filetype.FileTypePDF {
			fmt.Fprintf(c.stderr, "Error: --make-searchable requires a PDF file, got %s\n", detectedType)
			return 1
		}
		destination := c.outputPath
		if destination == "" {
			destination = searchableOutputPath(resolvedPath)
		}
		pages, err := searchablepdf.Create(ctx, c.app, resolvedPath, destination, parser.Selection{
			Smart: true, Enhance: c.enhanceFlag, Language: c.languageFlag, Layout: c.layoutFlag,
		})
		if err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		if pages == 0 {
			fmt.Fprintf(c.stdout, "✓ PDF already had searchable text → %s\n", destination)
		} else {
			fmt.Fprintf(c.stdout, "✓ Added searchable text to %d page(s) → %s\n", pages, destination)
		}
		return 0
	}
	if c.imageFlag || c.pdfFlag {
		if info.IsDir() {
			fmt.Fprintln(c.stderr, "Error: --image and --pdf require a file")
			return 1
		}
		detectedType, err := detect.Type(resolvedPath)
		if err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		if c.imageFlag && detectedType != filetype.FileTypeImage {
			fmt.Fprintf(c.stderr, "Error: --image requires a supported image, got %s\n", detectedType)
			return 1
		}
		if c.pdfFlag && detectedType != filetype.FileTypePDF {
			fmt.Fprintf(c.stderr, "Error: --pdf requires a PDF file, got %s\n", detectedType)
			return 1
		}
	}
	needsRendering := c.qualityFlag || c.manifestFlag != "" || c.sensitiveFlag || c.redactFlag || c.intelligenceCommands > 0 || c.schemaValue != "" || c.autoFlag || c.smartFlag || c.enhanceFlag || c.imageFlag || c.pdfFlag || c.richFlag || c.layoutFlag != "auto" || c.formatFlag != "text" || c.chunkSize > 0 || c.outputPath != "" || c.stdoutFlag || c.recursiveFlag || c.languageFlag != "auto" || info.IsDir()
	if needsRendering {
		return c.render(ctx, resolvedPath, info, rangeObj)
	}

	// Detect file type to determine range unit for success message
	fileType, err := detect.Type(resolvedPath)
	if err != nil {
		fmt.Fprintf(c.stderr, "Error: %v\n", err)
		return 1
	}

	// Lookup parser to get range unit
	parserObj, err := c.reg.Lookup(fileType)
	if err != nil {
		fmt.Fprintf(c.stderr, "Error: %v\n", err)
		return 1
	}

	// Handle --list or --inspect flag: inspect document units
	if c.listFlag || c.inspectFlag {
		if err := listDocumentUnits(resolvedPath, parserObj, ctx, c.stdout); err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		return 0
	}

	result, extractErr := c.app.ExtractText(ctx, resolvedPath, rangeObj, parser.Selection{})
	if extractErr != nil {
		fmt.Fprintf(c.stderr, "Error: %v\n", extractErr)
		return 1
	}
	writeOCRWarnings(c.stderr, resolvedPath, result.Warnings)
	if err := c.clipboardAdapter.Copy(result.Text); err != nil {
		fmt.Fprintf(c.stderr, "Error: failed to copy to clipboard: %v\n", err)
		return 1
	}

	// Success
	fmt.Fprintf(c.stdout, "✓ Found: %s\n", resolvedPath)
	if rangeObj != nil {
		// Determine the correct range unit based on file type
		rangeUnit := parser.RangeUnit("blocks") // default
		if rangeParser, ok := parserObj.(parser.RangeParser); ok {
			rangeUnit = rangeParser.GetRangeUnit()
		}

		// Handle special range formats
		if rangeObj.Start == -1 {
			fmt.Fprintf(c.stdout, "✓ Extracted from start to %s %d successfully\n", rangeUnit, rangeObj.End)
		} else if rangeObj.End == -1 {
			fmt.Fprintf(c.stdout, "✓ Extracted from %s %d to end successfully\n", rangeUnit, rangeObj.Start)
		} else {
			fmt.Fprintf(c.stdout, "✓ Extracted %s %d-%d successfully\n", rangeUnit, rangeObj.Start, rangeObj.End)
		}
	} else {
		fmt.Fprintln(c.stdout, "✓ Extracted text successfully")
	}
	fmt.Fprintln(c.stdout, "✓ Copied to clipboard")

	return 0
}

func searchableOutputPath(inputPath string) string {
	extension := filepath.Ext(inputPath)
	return strings.TrimSuffix(inputPath, extension) + ".searchable.pdf"
}
