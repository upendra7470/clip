package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/upendra7470/clip/internal/application"
	"github.com/upendra7470/clip/internal/autoinput"
	"github.com/upendra7470/clip/internal/automation"
	"github.com/upendra7470/clip/internal/clipboard"
	"github.com/upendra7470/clip/internal/clipboardocr"
	"github.com/upendra7470/clip/internal/detect"
	"github.com/upendra7470/clip/internal/filetype"
	"github.com/upendra7470/clip/internal/intelligence"
	clipLayout "github.com/upendra7470/clip/internal/layout"
	"github.com/upendra7470/clip/internal/modelpacks"
	clipoutput "github.com/upendra7470/clip/internal/output"
	"github.com/upendra7470/clip/internal/parser"
	"github.com/upendra7470/clip/internal/provenance"
	"github.com/upendra7470/clip/internal/quality"
	"github.com/upendra7470/clip/internal/registry"
	"github.com/upendra7470/clip/internal/remoteinput"
	"github.com/upendra7470/clip/internal/resolver"
	"github.com/upendra7470/clip/internal/screencapture"
	"github.com/upendra7470/clip/internal/searchablepdf"
	"github.com/upendra7470/clip/internal/searchindex"
	"github.com/upendra7470/clip/internal/security"
	"github.com/upendra7470/clip/internal/sensitive"
	"github.com/upendra7470/clip/internal/stdininput"
	"github.com/upendra7470/clip/internal/structured"
	"github.com/upendra7470/clip/parsers/csv"
	"github.com/upendra7470/clip/parsers/docx"
	"github.com/upendra7470/clip/parsers/html"
	"github.com/upendra7470/clip/parsers/json"
	"github.com/upendra7470/clip/parsers/markdown"
	"github.com/upendra7470/clip/parsers/ocr"
	"github.com/upendra7470/clip/parsers/ods"
	"github.com/upendra7470/clip/parsers/odt"
	"github.com/upendra7470/clip/parsers/pdf"
	"github.com/upendra7470/clip/parsers/ppt"
	"github.com/upendra7470/clip/parsers/pptx"
	"github.com/upendra7470/clip/parsers/rtf"
	"github.com/upendra7470/clip/parsers/txt"
	"github.com/upendra7470/clip/parsers/xlsx"
	"github.com/upendra7470/clip/parsers/xml"
	"github.com/upendra7470/clip/parsers/yaml"
)

// version is set at build time via -ldflags "-X main.version=<version>".
// Builds without injection (plain `go build`) report "dev".
var version = "dev"

var captureScreen = screencapture.Capture
var readClipboardSnapshot = clipboard.ReadSnapshot
var defaultPresetStore = automation.DefaultStore
var fetchRemoteInput = remoteinput.Fetch

func Run(args []string, stdout, stderr io.Writer) int {
	return run(args, os.Stdin, stdout, stderr)
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	// Create a new FlagSet to avoid flag redefinition
	flagSet := flag.NewFlagSet("clip", flag.ContinueOnError)

	// Parse command line flags
	helpFlag := flagSet.Bool("help", false, "Show help message")
	hFlag := flagSet.Bool("h", false, "Show help message")
	versionFlag := flagSet.Bool("version", false, "Show version information")
	listFlag := flagSet.Bool("list", false, "List document units (pages, sections, slides, etc.)")
	inspectFlag := flagSet.Bool("inspect", false, "Inspect document units (pages, sections, slides, etc.)")
	ocrStatus := flagSet.Bool("ocr-status", false, "Show OCR engine availability")
	formatFlag := flagSet.String("format", "text", "Output format: text, markdown, json, jsonl, or csv")
	chunkSize := flagSet.Int("chunks", 0, "Split output into AI-ready chunks of approximately N characters")
	outputPath := flagSet.String("output", "", "Write extracted content to a file instead of the clipboard")
	stdoutFlag := flagSet.Bool("stdout", false, "Write extracted content to standard output")
	smartFlag := flagSet.Bool("smart", false, "Enable OCR cleanup and structure-preserving Markdown output")
	enhanceFlag := flagSet.Bool("enhance", false, "Use multi-pass preprocessing for difficult OCR")
	recursiveFlag := flagSet.Bool("recursive", false, "Process supported files in subdirectories")
	languageFlag := flagSet.String("lang", "auto", "OCR language hint: auto, latin, en, fr, de, es, it, pt, or nl")
	completionFlag := flagSet.String("completion", "", "Print shell completion: bash, zsh, fish, or powershell")
	imageFlag := flagSet.Bool("image", false, "Extract an image with layout-aware OCR")
	pdfFlag := flagSet.Bool("pdf", false, "Extract a PDF while preserving its layout")
	layoutFlag := flagSet.String("layout", "auto", "Layout reconstruction: auto, plain, or exact")
	screenFlag := flagSet.Bool("screen", false, "Select a screen region and copy its text")
	richFlag := flagSet.Bool("rich", false, "Copy formatted HTML with a plain-text fallback")
	searchableFlag := flagSet.Bool("make-searchable", false, "Add an invisible OCR text layer to a scanned PDF")
	watchFlag := flagSet.Bool("watch", false, "Continuously OCR images copied to the clipboard")
	clipboardFlag := flagSet.Bool("clipboard", false, "OCR the image currently on the clipboard")
	autoFlag := flagSet.Bool("auto", false, "Automatically process the current clipboard content")
	indexFlag := flagSet.Bool("index", false, "Build or incrementally update the local document index")
	searchFlag := flagSet.String("search", "", "Search the local document index")
	libraryFlag := flagSet.String("library", "", "Use a specific local document index file")
	limitFlag := flagSet.Int("limit", searchindex.DefaultResultMax, "Maximum number of search results")
	schemaFlag := flagSet.String("schema", "", "Extract structured data: invoice, receipt, form, or table")
	tablesFlag := flagSet.Bool("tables", false, "Extract detected tabular rows as structured data")
	modelsFlag := flagSet.Bool("models", false, "List installed OCR model packs")
	modelInstallFlag := flagSet.String("model-install", "", "Install a verified OCR model pack directory")
	modelUseFlag := flagSet.String("model-use", "", "Activate an installed OCR model pack")
	modelRemoveFlag := flagSet.String("model-remove", "", "Remove an installed OCR model pack")
	presetsFlag := flagSet.Bool("presets", false, "List saved workflow presets")
	presetSaveFlag := flagSet.String("preset-save", "", "Save the current processing options as a preset")
	presetRunFlag := flagSet.String("preset-run", "", "Run a saved preset on the provided input")
	presetDeleteFlag := flagSet.String("preset-delete", "", "Delete a saved workflow preset")
	watchFolderFlag := flagSet.String("watch-folder", "", "Process new or changed documents in a folder")
	outputDirFlag := flagSet.String("output-dir", "", "Destination directory for folder automation")
	onceFlag := flagSet.Bool("once", false, "Run one folder automation pass and exit")
	intervalFlag := flagSet.Duration("interval", 2*time.Second, "Folder watch scan interval")
	summarizeFlag := flagSet.Bool("summarize", false, "Create a cited offline summary")
	askFlag := flagSet.String("ask", "", "Find cited evidence for a question")
	compareFlag := flagSet.String("compare", "", "Compare the input with another document")
	sentencesFlag := flagSet.Int("sentences", 5, "Maximum summary sentences or evidence results")
	sensitiveFlag := flagSet.Bool("sensitive", false, "Report common sensitive values without exposing them")
	redactFlag := flagSet.Bool("redact", false, "Redact common sensitive values from extracted text")
	sensitiveTypesFlag := flagSet.String("sensitive-types", "all", "Sensitive types: card,email,ip,phone, or all")
	manifestFlag := flagSet.String("manifest", "", "Write a verifiable extraction manifest")
	verifyManifestFlag := flagSet.String("verify-manifest", "", "Verify inputs and output recorded in a manifest")
	qualityFlag := flagSet.Bool("quality", false, "Report deterministic extraction and OCR quality")
	minQualityFlag := flagSet.Float64("min-quality", 0, "Fail when the overall quality score is below 0-100")
	stdinFlag := flagSet.Bool("stdin", false, "Read one document or text stream from standard input")
	stdinNameFlag := flagSet.String("stdin-name", "", "Filename hint for stdin, required for ZIP-based formats")
	jobsFlag := flagSet.Int("jobs", 1, "Parallel workers for directory extraction (1-16)")
	err := flagSet.Parse(args)
	if err != nil {
		fmt.Fprintf(stderr, "Error parsing flags: %v\n", err)
		return 1
	}
	schemaValue := strings.ToLower(strings.TrimSpace(*schemaFlag))

	// Show help if requested
	if *helpFlag || *hFlag {
		showHelp()
		return 0
	}

	// Show version if requested
	if *versionFlag {
		fmt.Fprintf(stdout, "clip v%s\n", version)
		return 0
	}
	if *verifyManifestFlag != "" {
		if flagSet.NFlag() != 1 || len(flagSet.Args()) != 0 {
			fmt.Fprintln(stderr, "Error: --verify-manifest must be used by itself")
			return 1
		}
		result, verifyErr := provenance.Verify(*verifyManifestFlag)
		if verifyErr != nil {
			fmt.Fprintf(stderr, "Error: %v\n", verifyErr)
			return 1
		}
		if !result.Valid {
			fmt.Fprintf(stderr, "✗ Manifest verification failed (%d item(s) checked)\n", result.Checked)
			for _, problem := range result.Problems {
				fmt.Fprintf(stderr, "  - %s\n", problem)
			}
			return 1
		}
		fmt.Fprintf(stdout, "✓ Manifest valid (%d item(s) checked)\n", result.Checked)
		return 0
	}

	if *completionFlag != "" {
		script, err := completionScript(*completionFlag)
		if err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		fmt.Fprint(stdout, script)
		return 0
	}
	if *jobsFlag < 1 || *jobsFlag > 16 {
		fmt.Fprintln(stderr, "Error: --jobs must be between 1 and 16")
		return 1
	}
	if *stdinNameFlag != "" && !*stdinFlag {
		fmt.Fprintln(stderr, "Error: --stdin-name requires --stdin")
		return 1
	}
	if *stdinFlag {
		if len(flagSet.Args()) != 0 {
			fmt.Fprintln(stderr, "Error: --stdin does not accept a separate filename or range")
			return 1
		}
		if *autoFlag || *clipboardFlag || *watchFlag || *screenFlag || *indexFlag || *searchFlag != "" || *watchFolderFlag != "" || *listFlag || *inspectFlag || *modelsFlag || *modelInstallFlag != "" || *modelUseFlag != "" || *modelRemoveFlag != "" || *presetsFlag || *presetSaveFlag != "" || *presetRunFlag != "" || *presetDeleteFlag != "" {
			fmt.Fprintln(stderr, "Error: --stdin cannot be combined with another input mode or inspection")
			return 1
		}
		if *manifestFlag != "" {
			fmt.Fprintln(stderr, "Error: --manifest is unavailable for temporary stdin input")
			return 1
		}
		if *jobsFlag != 1 {
			fmt.Fprintln(stderr, "Error: --jobs applies to directory extraction, not --stdin")
			return 1
		}
	}
	if *jobsFlag != 1 && (*autoFlag || *clipboardFlag || *watchFlag || *screenFlag || *indexFlag || *searchFlag != "" || *watchFolderFlag != "" || *searchableFlag || *listFlag || *inspectFlag) {
		fmt.Fprintln(stderr, "Error: --jobs applies only to directory extraction")
		return 1
	}
	if *jobsFlag != 1 && (*modelsFlag || *modelInstallFlag != "" || *modelUseFlag != "" || *modelRemoveFlag != "" || *presetsFlag || *presetSaveFlag != "" || *presetRunFlag != "" || *presetDeleteFlag != "") {
		fmt.Fprintln(stderr, "Error: --jobs cannot be combined with management commands")
		return 1
	}
	presetCommands := 0
	if *presetsFlag {
		presetCommands++
	}
	if *presetSaveFlag != "" {
		presetCommands++
	}
	if *presetRunFlag != "" {
		presetCommands++
	}
	if *presetDeleteFlag != "" {
		presetCommands++
	}
	if presetCommands > 1 {
		fmt.Fprintln(stderr, "Error: choose only one preset command")
		return 1
	}
	if presetCommands == 1 {
		store, err := defaultPresetStore()
		if err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		switch {
		case *presetsFlag:
			if len(flagSet.Args()) != 0 {
				fmt.Fprintln(stderr, "Error: --presets does not accept document inputs")
				return 1
			}
			presets, err := store.List()
			if err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			if len(presets) == 0 {
				fmt.Fprintln(stdout, "No saved presets.")
			} else {
				for _, preset := range presets {
					fmt.Fprintf(stdout, "%s  %s\n", preset.Name, strings.Join(preset.Args, " "))
				}
			}
		case *presetSaveFlag != "":
			if len(flagSet.Args()) != 0 {
				fmt.Fprintln(stderr, "Error: --preset-save stores options and does not accept an input")
				return 1
			}
			if schemaValue != "" {
				if err := structured.ValidateSchema(schemaValue); err != nil {
					fmt.Fprintf(stderr, "Error: %v\n", err)
					return 1
				}
			}
			if _, err := clipoutput.ParseFormat(*formatFlag); err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			if _, err := clipLayout.ParseMode(*layoutFlag); err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			if err := validateOCRLanguage(*languageFlag); err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			if *chunkSize < 0 {
				fmt.Fprintln(stderr, "Error: --chunks must be zero or greater")
				return 1
			}
			args := buildPresetArgs(*smartFlag, *enhanceFlag, *recursiveFlag, *stdoutFlag, *tablesFlag, *formatFlag, *chunkSize, *layoutFlag, *languageFlag, schemaValue)
			if err := store.Save(*presetSaveFlag, args); err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			fmt.Fprintf(stdout, "✓ Saved preset %s: %s\n", *presetSaveFlag, strings.Join(args, " "))
		case *presetRunFlag != "":
			preset, err := store.Load(*presetRunFlag)
			if err != nil {
				fmt.Fprintf(stderr, "Error: load preset: %v\n", err)
				return 1
			}
			return run(append(append([]string(nil), preset.Args...), flagSet.Args()...), stdin, stdout, stderr)
		case *presetDeleteFlag != "":
			if len(flagSet.Args()) != 0 {
				fmt.Fprintln(stderr, "Error: --preset-delete does not accept document inputs")
				return 1
			}
			if err := store.Delete(*presetDeleteFlag); err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			fmt.Fprintf(stdout, "✓ Deleted preset %s\n", *presetDeleteFlag)
		}
		return 0
	}
	modelCommands := 0
	if *modelsFlag {
		modelCommands++
	}
	if *modelInstallFlag != "" {
		modelCommands++
	}
	if *modelUseFlag != "" {
		modelCommands++
	}
	if *modelRemoveFlag != "" {
		modelCommands++
	}
	if modelCommands > 1 {
		fmt.Fprintln(stderr, "Error: choose only one model management command")
		return 1
	}
	if modelCommands == 1 {
		if len(flagSet.Args()) != 0 {
			fmt.Fprintln(stderr, "Error: model management commands do not accept document inputs")
			return 1
		}
		manager, err := modelpacks.DefaultManager()
		if err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		switch {
		case *modelsFlag:
			packs, err := manager.List()
			if err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			fmt.Fprintln(stdout, "OCR model packs:")
			for _, pack := range packs {
				marker := " "
				if pack.Active {
					marker = "*"
				}
				fmt.Fprintf(stdout, "%s %s %s  languages=%s  scripts=%s\n", marker, pack.Manifest.Name, pack.Manifest.Version, strings.Join(pack.Manifest.Languages, ","), strings.Join(pack.Manifest.Scripts, ","))
			}
		case *modelInstallFlag != "":
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			manifest, err := manager.Install(ctx, *modelInstallFlag)
			if err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			fmt.Fprintf(stdout, "✓ Installed OCR model pack %s %s\n", manifest.Name, manifest.Version)
		case *modelUseFlag != "":
			if err := manager.Activate(*modelUseFlag); err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			fmt.Fprintf(stdout, "✓ Active OCR model pack: %s\n", *modelUseFlag)
		case *modelRemoveFlag != "":
			if err := manager.Remove(*modelRemoveFlag); err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			fmt.Fprintf(stdout, "✓ Removed OCR model pack: %s\n", *modelRemoveFlag)
		}
		return 0
	}
	if *chunkSize < 0 {
		fmt.Fprintln(stderr, "Error: --chunks must be zero or greater")
		return 1
	}
	intelligenceCommands := 0
	if *summarizeFlag {
		intelligenceCommands++
	}
	if strings.TrimSpace(*askFlag) != "" {
		intelligenceCommands++
	}
	if strings.TrimSpace(*compareFlag) != "" {
		intelligenceCommands++
	}
	if intelligenceCommands > 1 {
		fmt.Fprintln(stderr, "Error: choose only one of --summarize, --ask, or --compare")
		return 1
	}
	if *sentencesFlag < 1 || *sentencesFlag > 50 {
		fmt.Fprintln(stderr, "Error: --sentences must be between 1 and 50")
		return 1
	}
	if intelligenceCommands == 0 && *sentencesFlag != 5 {
		fmt.Fprintln(stderr, "Error: --sentences requires --summarize or --ask")
		return 1
	}
	if intelligenceCommands > 0 {
		if schemaValue != "" || *tablesFlag || *autoFlag || *clipboardFlag || *watchFlag || *screenFlag || *searchableFlag || *listFlag || *inspectFlag || *indexFlag || *searchFlag != "" || *watchFolderFlag != "" {
			fmt.Fprintln(stderr, "Error: document intelligence requires file or directory input and cannot be combined with other analysis modes")
			return 1
		}
		if *richFlag || *chunkSize > 0 {
			fmt.Fprintln(stderr, "Error: document intelligence does not support --rich or --chunks")
			return 1
		}
		if *compareFlag != "" && *recursiveFlag {
			fmt.Fprintln(stderr, "Error: --compare accepts two files and does not support --recursive")
			return 1
		}
	}
	if *sensitiveFlag && *redactFlag {
		fmt.Fprintln(stderr, "Error: --sensitive and --redact cannot be used together")
		return 1
	}
	if !*sensitiveFlag && !*redactFlag && *sensitiveTypesFlag != "all" {
		fmt.Fprintln(stderr, "Error: --sensitive-types requires --sensitive or --redact")
		return 1
	}
	sensitiveTypes, err := sensitive.ParseTypes(*sensitiveTypesFlag)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	if *sensitiveFlag {
		if intelligenceCommands > 0 || schemaValue != "" || *tablesFlag || *autoFlag || *clipboardFlag || *watchFlag || *screenFlag || *searchableFlag || *listFlag || *inspectFlag || *indexFlag || *searchFlag != "" || *watchFolderFlag != "" {
			fmt.Fprintln(stderr, "Error: --sensitive requires file or directory input and cannot be combined with another analysis mode")
			return 1
		}
		if *richFlag || *chunkSize > 0 {
			fmt.Fprintln(stderr, "Error: --sensitive does not support --rich or --chunks")
			return 1
		}
	}
	if *redactFlag && (*autoFlag || *clipboardFlag || *watchFlag || *screenFlag || *searchableFlag || *listFlag || *inspectFlag || *indexFlag || *searchFlag != "" || *watchFolderFlag != "") {
		fmt.Fprintln(stderr, "Error: --redact currently requires file or directory input")
		return 1
	}
	if *manifestFlag != "" {
		if *autoFlag || *clipboardFlag || *watchFlag || *screenFlag || *searchableFlag || *listFlag || *inspectFlag || *indexFlag || *searchFlag != "" || *watchFolderFlag != "" {
			fmt.Fprintln(stderr, "Error: --manifest requires file or directory extraction")
			return 1
		}
		if *richFlag {
			fmt.Fprintln(stderr, "Error: --manifest does not support --rich output")
			return 1
		}
		if *outputPath != "" {
			manifestPath, manifestErr := filepath.Abs(*manifestFlag)
			outputFile, outputErr := filepath.Abs(*outputPath)
			if manifestErr == nil && outputErr == nil && filepath.Clean(manifestPath) == filepath.Clean(outputFile) {
				fmt.Fprintln(stderr, "Error: --manifest and --output must use different files")
				return 1
			}
		}
	}
	if *minQualityFlag < 0 || *minQualityFlag > 100 || math.IsNaN(*minQualityFlag) || math.IsInf(*minQualityFlag, 0) {
		fmt.Fprintln(stderr, "Error: --min-quality must be between 0 and 100")
		return 1
	}
	if !*qualityFlag && *minQualityFlag != 0 {
		fmt.Fprintln(stderr, "Error: --min-quality requires --quality")
		return 1
	}
	if *qualityFlag {
		if intelligenceCommands > 0 || *sensitiveFlag || *redactFlag || schemaValue != "" || *tablesFlag || *autoFlag || *clipboardFlag || *watchFlag || *screenFlag || *searchableFlag || *listFlag || *inspectFlag || *indexFlag || *searchFlag != "" || *watchFolderFlag != "" {
			fmt.Fprintln(stderr, "Error: --quality requires file or directory input and cannot be combined with another analysis mode")
			return 1
		}
		if *richFlag || *chunkSize > 0 {
			fmt.Fprintln(stderr, "Error: --quality does not support --rich or --chunks")
			return 1
		}
	}
	if *limitFlag <= 0 || *limitFlag > 1000 {
		fmt.Fprintln(stderr, "Error: --limit must be between 1 and 1000")
		return 1
	}
	if *indexFlag && *searchFlag != "" {
		fmt.Fprintln(stderr, "Error: --index and --search cannot be used together")
		return 1
	}
	if *tablesFlag {
		if schemaValue != "" && schemaValue != "table" {
			fmt.Fprintln(stderr, "Error: --tables cannot be combined with a non-table --schema")
			return 1
		}
		schemaValue = "table"
	}
	if schemaValue != "" {
		if err := structured.ValidateSchema(schemaValue); err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		if *autoFlag || *clipboardFlag || *watchFlag || *screenFlag || *searchableFlag || *listFlag || *inspectFlag || *indexFlag || *searchFlag != "" {
			fmt.Fprintln(stderr, "Error: structured extraction requires a file or directory input")
			return 1
		}
		if *richFlag {
			fmt.Fprintln(stderr, "Error: structured extraction does not support --rich")
			return 1
		}
		if *chunkSize > 0 {
			fmt.Fprintln(stderr, "Error: structured extraction does not support --chunks")
			return 1
		}
	}
	if *intervalFlag < time.Second || *intervalFlag > 24*time.Hour {
		fmt.Fprintln(stderr, "Error: --interval must be between 1s and 24h")
		return 1
	}
	if *watchFolderFlag == "" && (*onceFlag || *outputDirFlag != "") {
		fmt.Fprintln(stderr, "Error: --once and --output-dir require --watch-folder")
		return 1
	}
	if *watchFolderFlag != "" {
		if *autoFlag || *clipboardFlag || *watchFlag || *screenFlag || *imageFlag || *pdfFlag || *searchableFlag || *listFlag || *inspectFlag || *indexFlag || *searchFlag != "" {
			fmt.Fprintln(stderr, "Error: --watch-folder cannot be combined with other input modes")
			return 1
		}
		if *outputDirFlag == "" {
			fmt.Fprintln(stderr, "Error: --watch-folder requires --output-dir")
			return 1
		}
		if *richFlag || *stdoutFlag || *outputPath != "" {
			fmt.Fprintln(stderr, "Error: folder automation writes to --output-dir and cannot use rich, stdout, or --output")
			return 1
		}
	}
	if (*indexFlag || *searchFlag != "") && (*autoFlag || *clipboardFlag || *watchFlag || *screenFlag || *imageFlag || *pdfFlag || *searchableFlag || *listFlag || *inspectFlag) {
		fmt.Fprintln(stderr, "Error: local search commands cannot be combined with other input modes")
		return 1
	}
	if *indexFlag && (*richFlag || *stdoutFlag || *outputPath != "" || *chunkSize > 0) {
		fmt.Fprintln(stderr, "Error: --index accepts OCR, language, layout, and recursion options only")
		return 1
	}
	if *searchFlag != "" && (*richFlag || *chunkSize > 0 || *recursiveFlag) {
		fmt.Fprintln(stderr, "Error: --search does not support rich copy, chunks, or recursion")
		return 1
	}
	if *imageFlag && *pdfFlag {
		fmt.Fprintln(stderr, "Error: --image and --pdf cannot be used together")
		return 1
	}
	if *screenFlag && (*imageFlag || *pdfFlag || *listFlag || *inspectFlag || *recursiveFlag || *searchableFlag) {
		fmt.Fprintln(stderr, "Error: --screen cannot be combined with file input modes, inspection, or recursion")
		return 1
	}
	if *searchableFlag && (*imageFlag || *pdfFlag || *richFlag || *listFlag || *inspectFlag || *recursiveFlag || *stdoutFlag || *chunkSize > 0 || *formatFlag != "text") {
		fmt.Fprintln(stderr, "Error: --make-searchable only accepts OCR, layout, language, and --output options")
		return 1
	}
	if *watchFlag && (*autoFlag || *clipboardFlag || *screenFlag || *imageFlag || *pdfFlag || *searchableFlag || *listFlag || *inspectFlag || *recursiveFlag || *outputPath != "" || *chunkSize > 0) {
		fmt.Fprintln(stderr, "Error: --watch cannot be combined with file modes, inspection, recursion, chunks, or --output")
		return 1
	}
	if *clipboardFlag && (*autoFlag || *screenFlag || *imageFlag || *pdfFlag || *searchableFlag || *listFlag || *inspectFlag || *recursiveFlag || *outputPath != "" || *chunkSize > 0) {
		fmt.Fprintln(stderr, "Error: --clipboard cannot be combined with file modes, inspection, recursion, chunks, or --output")
		return 1
	}
	if *autoFlag && (*screenFlag || *imageFlag || *pdfFlag || *searchableFlag || *listFlag || *inspectFlag) {
		fmt.Fprintln(stderr, "Error: --auto cannot be combined with explicit input modes or inspection")
		return 1
	}
	if _, err := clipLayout.ParseMode(*layoutFlag); err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	if err := validateOCRLanguage(*languageFlag); err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	outputFormat, err := clipoutput.ParseFormat(*formatFlag)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	if *smartFlag && outputFormat == clipoutput.Text {
		outputFormat = clipoutput.Markdown
	}
	if *richFlag && (*stdoutFlag || *outputPath != "") {
		fmt.Fprintln(stderr, "Error: --rich writes to the clipboard and cannot be combined with --stdout or --output")
		return 1
	}
	if *richFlag && outputFormat != clipoutput.Text && outputFormat != clipoutput.Markdown {
		fmt.Fprintln(stderr, "Error: --rich supports text or markdown format, not JSON")
		return 1
	}

	if *ocrStatus {
		if path, ok := ocr.Available(); ok {
			fmt.Fprintf(stdout, "Built-in OCR ready: %s\n", path)
			fmt.Fprintln(stdout, "Scanned PDF OCR ready: built in")
			return 0
		}
		fmt.Fprintln(stderr, "OCR unavailable: this development build does not contain the bundled OCR assets")
		return 1
	}

	// Set up the parser registry
	reg := registry.New()

	// Register TXT parser
	txtParser := &txt.Parser{}
	if err := reg.Register(txtParser.FileType(), txtParser); err != nil {
		fmt.Fprintf(stderr, "Failed to register TXT parser: %v\n", err)
		return 1
	}

	// Register Markdown parser
	markdownParser := &markdown.Parser{}
	if err := reg.Register(markdownParser.FileType(), markdownParser); err != nil {
		fmt.Fprintf(stderr, "Failed to register Markdown parser: %v\n", err)
		return 1
	}

	// Register PDF parser
	pdfParser := pdf.NewParser()
	if err := reg.Register(pdfParser.FileType(), pdfParser); err != nil {
		fmt.Fprintf(stderr, "Failed to register PDF parser: %v\n", err)
		return 1
	}

	// Register DOCX parser
	docxParser := &docx.Parser{}
	if err := reg.Register(docxParser.FileType(), docxParser); err != nil {
		fmt.Fprintf(stderr, "Failed to register DOCX parser: %v\n", err)
		return 1
	}

	// Register PPT parser
	pptParser := &ppt.Parser{}
	if err := reg.Register(pptParser.FileType(), pptParser); err != nil {
		fmt.Fprintf(stderr, "Failed to register PPT parser: %v\n", err)
		return 1
	}

	// Register PPTX parser
	pptxParser := &pptx.Parser{}
	if err := reg.Register(pptxParser.FileType(), pptxParser); err != nil {
		fmt.Fprintf(stderr, "Failed to register PPTX parser: %v\n", err)
		return 1
	}

	// Register CSV parser
	csvParser := &csv.Parser{}
	if err := reg.Register(csvParser.FileType(), csvParser); err != nil {
		fmt.Fprintf(stderr, "Failed to register CSV parser: %v\n", err)
		return 1
	}

	// Register XLSX parser
	xlsxParser := &xlsx.Parser{}
	if err := reg.Register(xlsxParser.FileType(), xlsxParser); err != nil {
		fmt.Fprintf(stderr, "Failed to register XLSX parser: %v\n", err)
		return 1
	}

	// Register JSON parser
	jsonParser := &json.Parser{}
	if err := reg.Register(jsonParser.FileType(), jsonParser); err != nil {
		fmt.Fprintf(stderr, "Failed to register JSON parser: %v\n", err)
		return 1
	}

	// Register XML parser
	xmlParser := &xml.Parser{}
	if err := reg.Register(xmlParser.FileType(), xmlParser); err != nil {
		fmt.Fprintf(stderr, "Failed to register XML parser: %v\n", err)
		return 1
	}

	// Register HTML parser
	htmlParser := &html.Parser{}
	if err := reg.Register(htmlParser.FileType(), htmlParser); err != nil {
		fmt.Fprintf(stderr, "Failed to register HTML parser: %v\n", err)
		return 1
	}

	// Register YAML parser
	yamlParser := &yaml.Parser{}
	if err := reg.Register(yamlParser.FileType(), yamlParser); err != nil {
		fmt.Fprintf(stderr, "Failed to register YAML parser: %v\n", err)
		return 1
	}

	// Register ODT parser
	odtParser := &odt.Parser{}
	if err := reg.Register(odtParser.FileType(), odtParser); err != nil {
		fmt.Fprintf(stderr, "Failed to register ODT parser: %v\n", err)
		return 1
	}

	// Register ODS parser
	odsParser := &ods.Parser{}
	if err := reg.Register(odsParser.FileType(), odsParser); err != nil {
		fmt.Fprintf(stderr, "Failed to register ODS parser: %v\n", err)
		return 1
	}

	// Register RTF parser
	rtfParser := &rtf.Parser{}
	if err := reg.Register(rtfParser.FileType(), rtfParser); err != nil {
		fmt.Fprintf(stderr, "Failed to register RTF parser: %v\n", err)
		return 1
	}

	ocrParser := ocr.NewParser()
	if err := reg.Register(ocrParser.FileType(), ocrParser); err != nil {
		fmt.Fprintf(stderr, "Failed to register OCR parser: %v\n", err)
		return 1
	}

	// Create resolver
	fileResolver := resolver.New()

	// Create clipboard adapter
	clipboardAdapter := &realClipboard{}

	// Create application with registry and clipboard
	app := application.New(reg, clipboardAdapter)
	inputArgs := flagSet.Args()
	remoteSource := ""
	if *stdinFlag {
		input, stdinErr := stdininput.Materialize(stdin, *stdinNameFlag)
		if stdinErr != nil {
			fmt.Fprintf(stderr, "Error: %v\n", stdinErr)
			return 1
		}
		defer input.Cleanup()
		inputArgs = []string{input.Path}
		remoteSource = input.Source
	}
	if *watchFolderFlag != "" {
		if len(inputArgs) != 0 {
			fmt.Fprintln(stderr, "Error: --watch-folder does not accept a separate document input")
			return 1
		}
		root, err := filepath.Abs(*watchFolderFlag)
		if err != nil {
			fmt.Fprintf(stderr, "Error: resolve watched folder: %v\n", err)
			return 1
		}
		outputDirectory, err := filepath.Abs(*outputDirFlag)
		if err != nil {
			fmt.Fprintf(stderr, "Error: resolve automation output: %v\n", err)
			return 1
		}
		if pathWithin(root, outputDirectory) {
			fmt.Fprintln(stderr, "Error: --output-dir must be outside the watched folder")
			return 1
		}
		if err := os.MkdirAll(outputDirectory, 0700); err != nil {
			fmt.Fprintf(stderr, "Error: create automation output directory: %v\n", err)
			return 1
		}
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		journalPath := filepath.Join(outputDirectory, ".clip-journal.json")
		selection := parser.Selection{Smart: *smartFlag, Enhance: *enhanceFlag, Language: *languageFlag, Layout: *layoutFlag}
		runPass := func() error {
			paths, err := automationFiles(root)
			if err != nil {
				return err
			}
			stats, err := automation.ProcessBatch(ctx, journalPath, paths, func(ctx context.Context, path string) error {
				result, err := app.ExtractText(ctx, path, nil, selection)
				if err != nil {
					return err
				}
				documents := []clipoutput.Document{{Source: path, Type: strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), "."), Text: result.Text}}
				var rendered string
				if schemaValue != "" {
					payload, err := structured.Extract(schemaValue, documents)
					if err != nil {
						return err
					}
					rendered, err = structured.Render(payload, string(outputFormat))
					if err != nil {
						return err
					}
				} else {
					rendered, err = clipoutput.Render(documents, outputFormat, *chunkSize)
					if err != nil {
						return err
					}
				}
				destination, err := automationDestination(root, outputDirectory, path, string(outputFormat), schemaValue)
				if err != nil {
					return err
				}
				if err := writePrivateAtomic(destination, []byte(rendered)); err != nil {
					return err
				}
				fmt.Fprintf(stdout, "✓ Automated %s → %s\n", path, destination)
				return nil
			})
			if err != nil {
				return err
			}
			fmt.Fprintf(stdout, "✓ Folder pass: %d processed, %d unchanged, %d removed\n", stats.Processed, stats.Skipped, stats.Removed)
			return nil
		}
		if err := runPass(); err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		if *onceFlag {
			return 0
		}
		fmt.Fprintf(stdout, "Watching %s every %s… Press Ctrl+C to stop.\n", root, intervalFlag.String())
		ticker := time.NewTicker(*intervalFlag)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				fmt.Fprintln(stdout, "✓ Folder automation stopped")
				return 0
			case <-ticker.C:
				if err := runPass(); err != nil {
					fmt.Fprintf(stderr, "Folder automation warning: %v\n", err)
				}
			}
		}
	}
	if *indexFlag || *searchFlag != "" {
		libraryPath := *libraryFlag
		if libraryPath == "" {
			libraryPath, err = searchindex.DefaultPath()
			if err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
		}
		if *indexFlag {
			if len(inputArgs) != 1 {
				fmt.Fprintln(stderr, "Error: --index requires exactly one directory")
				return 1
			}
			root, err := filepath.Abs(inputArgs[0])
			if err != nil {
				fmt.Fprintf(stderr, "Error: resolve index directory: %v\n", err)
				return 1
			}
			info, err := os.Stat(root)
			if err != nil || !info.IsDir() {
				fmt.Fprintf(stderr, "Error: --index requires an accessible directory: %s\n", root)
				return 1
			}
			paths, err := batchFiles(root, true)
			if err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
			defer cancel()
			selection := parser.Selection{Smart: *smartFlag, Enhance: *enhanceFlag, Language: *languageFlag, Layout: *layoutFlag}
			stats, err := searchindex.Update(ctx, libraryPath, root, paths, func(ctx context.Context, path string) (searchindex.Extracted, error) {
				result, err := app.ExtractText(ctx, path, nil, selection)
				return searchindex.Extracted{Type: strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), "."), Text: result.Text}, err
			})
			if err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			fmt.Fprintf(stdout, "✓ Local index updated: %d extracted, %d unchanged, %d removed → %s\n", stats.Indexed, stats.Reused, stats.Removed, libraryPath)
			return 0
		}
		if len(inputArgs) != 0 {
			fmt.Fprintln(stderr, "Error: --search does not accept a filename")
			return 1
		}
		index, err := searchindex.Load(libraryPath)
		if err != nil {
			fmt.Fprintf(stderr, "Error: load local index: %v\n", err)
			return 1
		}
		results, err := searchindex.Search(index, *searchFlag, *limitFlag)
		if err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		rendered, err := searchindex.Render(results, string(outputFormat))
		if err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		if *outputPath != "" {
			if err := os.WriteFile(*outputPath, []byte(rendered), 0600); err != nil {
				fmt.Fprintf(stderr, "Error: write search results: %v\n", err)
				return 1
			}
			fmt.Fprintf(stdout, "✓ Found %d result(s) → %s\n", len(results), *outputPath)
		} else {
			fmt.Fprintln(stdout, rendered)
			fmt.Fprintf(stderr, "✓ Found %d result(s) in %s\n", len(results), libraryPath)
		}
		return 0
	}
	if *autoFlag {
		if len(inputArgs) != 0 {
			fmt.Fprintln(stderr, "Error: --auto reads from the clipboard and does not accept a filename")
			return 1
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		snapshot, err := readClipboardSnapshot(ctx)
		if err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		if snapshot.Sensitive {
			fmt.Fprintln(stderr, "Error: refusing to process sensitive clipboard content")
			return 1
		}
		selection := parser.Selection{Smart: *smartFlag, Enhance: *enhanceFlag, Language: *languageFlag, Layout: *layoutFlag}
		if len(snapshot.Image) > 0 {
			text, err := clipboardocr.RecognizeOnce(ctx, clipboard.ImageEvent{Bytes: snapshot.Image}, func(ctx context.Context, path string) (string, error) {
				return ocr.RecognizeEnhancedLanguageLayout(ctx, path, selection.Smart, selection.Enhance, selection.Layout, selection.Language)
			})
			if err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			documents := []clipoutput.Document{{Source: "clipboard.png", Type: "png", Text: text}}
			destination, err := deliverDocuments(documents, outputFormat, *chunkSize, *outputPath, *stdoutFlag, *richFlag, clipboardAdapter, stdout)
			if err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			statusWriter := stdout
			if *stdoutFlag {
				statusWriter = stderr
			}
			fmt.Fprintf(statusWriter, "✓ Auto-detected clipboard image: recognized %d words → %s\n", len(strings.Fields(text)), destination)
			return 0
		}
		if len(snapshot.Text) > security.MaxInputFileSize {
			fmt.Fprintf(stderr, "Error: clipboard text exceeds %d bytes\n", security.MaxInputFileSize)
			return 1
		}

		input, err := autoinput.Classify(snapshot.Text)
		if err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		switch input.Kind {
		case autoinput.Path:
			inputArgs = []string{input.Value}
		case autoinput.URL:
			download, err := fetchRemoteInput(ctx, input.Value)
			if err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			defer download.Cleanup()
			inputArgs = []string{download.Path}
			remoteSource = download.Source
		case autoinput.Text:
			documents := []clipoutput.Document{{Source: "clipboard.txt", Type: "txt", Text: input.Value}}
			destination, err := deliverDocuments(documents, outputFormat, *chunkSize, *outputPath, *stdoutFlag, *richFlag, clipboardAdapter, stdout)
			if err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			statusWriter := stdout
			if *stdoutFlag {
				statusWriter = stderr
			}
			fmt.Fprintf(statusWriter, "✓ Auto-detected clipboard text: %d characters → %s\n", len([]rune(input.Value)), destination)
			return 0
		}
	}
	if *clipboardFlag {
		if len(inputArgs) != 0 {
			fmt.Fprintln(stderr, "Error: --clipboard does not accept a filename")
			return 1
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		event, err := clipboard.ReadImage(ctx)
		if err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		err = clipboardocr.RunOnce(ctx, event, clipboardocr.Config{
			Format: outputFormat,
			Rich:   *richFlag,
			Stdout: *stdoutFlag,
		}, func(ctx context.Context, path string) (string, error) {
			return ocr.RecognizeEnhancedLanguageLayout(ctx, path, *smartFlag, *enhanceFlag, *layoutFlag, *languageFlag)
		}, clipboardAdapter, stdout, stderr)
		if err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		return 0
	}
	if *watchFlag {
		if len(inputArgs) != 0 {
			fmt.Fprintln(stderr, "Error: --watch does not accept a filename")
			return 1
		}
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		events, err := clipboard.WatchImages(ctx)
		if err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		statusWriter := stdout
		if *stdoutFlag {
			statusWriter = stderr
		}
		fmt.Fprintln(statusWriter, "Watching the clipboard for images… Press Ctrl+C to stop.")
		err = clipboardocr.Run(ctx, events, clipboardocr.Config{
			Format: outputFormat,
			Rich:   *richFlag,
			Stdout: *stdoutFlag,
		}, func(ctx context.Context, path string) (string, error) {
			return ocr.RecognizeEnhancedLanguageLayout(ctx, path, *smartFlag, *enhanceFlag, *layoutFlag, *languageFlag)
		}, clipboardAdapter, stdout, stderr)
		if err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		fmt.Fprintln(statusWriter, "✓ Clipboard OCR stopped")
		return 0
	}
	if *screenFlag {
		if len(inputArgs) != 0 {
			fmt.Fprintln(stderr, "Error: --screen does not accept a filename")
			return 1
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		return runScreenCapture(ctx, app, clipboardAdapter, outputFormat, *chunkSize, *outputPath, *stdoutFlag, *richFlag,
			parser.Selection{Smart: *smartFlag, Enhance: *enhanceFlag, Language: *languageFlag, Layout: *layoutFlag}, stdout, stderr)
	}

	// Handle file argument
	if len(inputArgs) == 0 {
		showHelp()
		return 1
	}

	// Get the file path and optional range argument
	filePath, rangeArg := getFilePathAndRangeFromArgs(inputArgs)
	if filePath == "" {
		fmt.Fprintf(stderr, "No file specified\n")
		showHelp()
		return 1
	}
	isRemoteURL := strings.Contains(filePath, "://")
	if isRemoteURL && *manifestFlag != "" {
		fmt.Fprintln(stderr, "Error: --manifest is unavailable for temporary remote input")
		return 1
	}
	if (*stdinFlag || isRemoteURL) && *searchableFlag && *outputPath == "" {
		fmt.Fprintln(stderr, "Error: temporary stdin or remote searchable PDF input requires --output")
		return 1
	}

	// Parse optional range argument
	var rangeObj *parser.Range
	if rangeArg != "" {
		parsedRange, err := parser.ParseRange(rangeArg)
		if err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			showHelp()
			return 1
		}
		rangeObj = &parsedRange
	}
	if *searchableFlag && rangeObj != nil {
		fmt.Fprintln(stderr, "Error: --make-searchable processes the complete PDF and does not accept a range")
		return 1
	}

	// Create context with timeout to prevent hanging
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// Resolve file path using the resolver
	var resolvedPath string
	if isRemoteURL {
		download, fetchErr := fetchRemoteInput(ctx, filePath)
		if fetchErr != nil {
			fmt.Fprintf(stderr, "Error: %v\n", fetchErr)
			return 1
		}
		defer download.Cleanup()
		resolvedPath = download.Path
		remoteSource = download.Source
	} else {
		if candidateInfo, statErr := os.Stat(filePath); statErr == nil && candidateInfo.IsDir() {
			resolvedPath, err = filepath.Abs(filePath)
			if err != nil {
				fmt.Fprintf(stderr, "Error: resolve directory: %v\n", err)
				return 1
			}
		} else {
			resolvedPath, err = fileResolver.Resolve(ctx, filePath)
			if err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
		}
	}
	info, err := os.Stat(resolvedPath)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	if !info.IsDir() && info.Size() > security.MaxInputFileSize {
		fmt.Fprintf(stderr, "Error: file size %d bytes exceeds maximum allowed %d bytes\n", info.Size(), security.MaxInputFileSize)
		return 1
	}
	if !info.IsDir() && *jobsFlag != 1 {
		fmt.Fprintln(stderr, "Error: --jobs requires a directory input")
		return 1
	}
	if *searchableFlag {
		if info.IsDir() {
			fmt.Fprintln(stderr, "Error: --make-searchable requires a PDF file")
			return 1
		}
		detectedType, err := detect.Type(resolvedPath)
		if err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		if detectedType != filetype.FileTypePDF {
			fmt.Fprintf(stderr, "Error: --make-searchable requires a PDF file, got %s\n", detectedType)
			return 1
		}
		destination := *outputPath
		if destination == "" {
			destination = searchableOutputPath(resolvedPath)
		}
		pages, err := searchablepdf.Create(ctx, app, resolvedPath, destination, parser.Selection{
			Smart: true, Enhance: *enhanceFlag, Language: *languageFlag, Layout: *layoutFlag,
		})
		if err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		if pages == 0 {
			fmt.Fprintf(stdout, "✓ PDF already had searchable text → %s\n", destination)
		} else {
			fmt.Fprintf(stdout, "✓ Added searchable text to %d page(s) → %s\n", pages, destination)
		}
		return 0
	}
	if *imageFlag || *pdfFlag {
		if info.IsDir() {
			fmt.Fprintln(stderr, "Error: --image and --pdf require a file")
			return 1
		}
		detectedType, err := detect.Type(resolvedPath)
		if err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		if *imageFlag && detectedType != filetype.FileTypeImage {
			fmt.Fprintf(stderr, "Error: --image requires a supported image, got %s\n", detectedType)
			return 1
		}
		if *pdfFlag && detectedType != filetype.FileTypePDF {
			fmt.Fprintf(stderr, "Error: --pdf requires a PDF file, got %s\n", detectedType)
			return 1
		}
	}
	v2Mode := *qualityFlag || *manifestFlag != "" || *sensitiveFlag || *redactFlag || intelligenceCommands > 0 || schemaValue != "" || *autoFlag || *smartFlag || *enhanceFlag || *imageFlag || *pdfFlag || *richFlag || *layoutFlag != "auto" || *formatFlag != "text" || *chunkSize > 0 || *outputPath != "" || *stdoutFlag || *recursiveFlag || *languageFlag != "auto" || info.IsDir()
	if v2Mode {
		paths := []string{resolvedPath}
		if info.IsDir() {
			paths, err = batchFiles(resolvedPath, *recursiveFlag)
			if err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
		}
		selection := parser.Selection{Smart: *smartFlag, Enhance: *enhanceFlag, Language: *languageFlag, Layout: *layoutFlag}
		documents, err := extractDocumentsWithJobs(ctx, app, paths, rangeObj, selection, *jobsFlag)
		if err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		if remoteSource != "" && len(documents) == 1 {
			documents[0].Source = remoteSource
		}
		manifestDocuments := append([]clipoutput.Document(nil), documents...)
		if *qualityFlag {
			report, qualityErr := quality.Analyze(documents)
			if qualityErr != nil {
				fmt.Fprintf(stderr, "Error: %v\n", qualityErr)
				return 1
			}
			rendered, renderErr := quality.Render(report, string(outputFormat))
			if renderErr != nil {
				fmt.Fprintf(stderr, "Error: %v\n", renderErr)
				return 1
			}
			destination, deliverErr := deliverRaw(rendered, *outputPath, *stdoutFlag, clipboardAdapter, stdout)
			if deliverErr != nil {
				fmt.Fprintf(stderr, "Error: %v\n", deliverErr)
				return 1
			}
			statusWriter := stdout
			if *stdoutFlag {
				statusWriter = stderr
			}
			if manifestErr := writeExtractionManifest(*manifestFlag, manifestDocuments, rendered, destination, manifestOptions(outputFormat, *layoutFlag, *languageFlag, "quality", *smartFlag, *enhanceFlag, false)); manifestErr != nil {
				fmt.Fprintf(stderr, "Error: %v\n", manifestErr)
				return 1
			}
			if *manifestFlag != "" {
				fmt.Fprintf(statusWriter, "✓ Manifest written → %s\n", *manifestFlag)
			}
			if report.Overall < *minQualityFlag {
				fmt.Fprintf(stderr, "✗ Quality %.1f is below required %.1f\n", report.Overall, *minQualityFlag)
				return 1
			}
			fmt.Fprintf(statusWriter, "✓ Extraction quality %.1f/100 → %s\n", report.Overall, destination)
			return 0
		}
		redactionCount := 0
		if *redactFlag {
			var report sensitive.Report
			documents, report = sensitive.Redact(documents, sensitiveTypes)
			redactionCount = report.Count
		}
		if *sensitiveFlag {
			report := sensitive.Detect(documents, sensitiveTypes)
			rendered, renderErr := sensitive.Render(report, string(outputFormat))
			if renderErr != nil {
				fmt.Fprintf(stderr, "Error: %v\n", renderErr)
				return 1
			}
			destination, deliverErr := deliverRaw(rendered, *outputPath, *stdoutFlag, clipboardAdapter, stdout)
			if deliverErr != nil {
				fmt.Fprintf(stderr, "Error: %v\n", deliverErr)
				return 1
			}
			statusWriter := stdout
			if *stdoutFlag {
				statusWriter = stderr
			}
			if manifestErr := writeExtractionManifest(*manifestFlag, manifestDocuments, rendered, destination, manifestOptions(outputFormat, *layoutFlag, *languageFlag, "sensitive", *smartFlag, *enhanceFlag, *redactFlag)); manifestErr != nil {
				fmt.Fprintf(stderr, "Error: %v\n", manifestErr)
				return 1
			}
			if *manifestFlag != "" {
				fmt.Fprintf(statusWriter, "✓ Manifest written → %s\n", *manifestFlag)
			}
			fmt.Fprintf(statusWriter, "✓ Sensitive-data scan found %d item(s) → %s\n", report.Count, destination)
			return 0
		}
		if intelligenceCommands > 0 {
			var result intelligence.Result
			switch {
			case *summarizeFlag:
				result, err = intelligence.Summarize(documents, *sentencesFlag)
			case strings.TrimSpace(*askFlag) != "":
				result, err = intelligence.Ask(documents, *askFlag, *sentencesFlag)
			case strings.TrimSpace(*compareFlag) != "":
				if info.IsDir() || len(documents) != 1 || rangeObj != nil {
					fmt.Fprintln(stderr, "Error: --compare requires two complete document files")
					return 1
				}
				otherPath, resolveErr := fileResolver.Resolve(ctx, *compareFlag)
				if resolveErr != nil {
					fmt.Fprintf(stderr, "Error: resolve comparison document: %v\n", resolveErr)
					return 1
				}
				otherInfo, statErr := os.Stat(otherPath)
				if statErr != nil || otherInfo.IsDir() {
					fmt.Fprintln(stderr, "Error: --compare requires an accessible document file")
					return 1
				}
				if otherInfo.Size() > security.MaxInputFileSize {
					fmt.Fprintf(stderr, "Error: comparison file size %d bytes exceeds maximum allowed %d bytes\n", otherInfo.Size(), security.MaxInputFileSize)
					return 1
				}
				otherDocuments, extractErr := extractDocuments(ctx, app, []string{otherPath}, nil, selection)
				if extractErr != nil {
					fmt.Fprintf(stderr, "Error: %v\n", extractErr)
					return 1
				}
				if *redactFlag {
					var otherReport sensitive.Report
					otherDocuments, otherReport = sensitive.Redact(otherDocuments, sensitiveTypes)
					redactionCount += otherReport.Count
				}
				manifestDocuments = append(manifestDocuments, otherDocuments...)
				result, err = intelligence.Compare(documents[0], otherDocuments[0])
			}
			if err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			rendered, renderErr := intelligence.Render(result, string(outputFormat))
			if renderErr != nil {
				fmt.Fprintf(stderr, "Error: %v\n", renderErr)
				return 1
			}
			destination, deliverErr := deliverRaw(rendered, *outputPath, *stdoutFlag, clipboardAdapter, stdout)
			if deliverErr != nil {
				fmt.Fprintf(stderr, "Error: %v\n", deliverErr)
				return 1
			}
			statusWriter := stdout
			if *stdoutFlag {
				statusWriter = stderr
			}
			if manifestErr := writeExtractionManifest(*manifestFlag, manifestDocuments, rendered, destination, manifestOptions(outputFormat, *layoutFlag, *languageFlag, result.Mode, *smartFlag, *enhanceFlag, *redactFlag)); manifestErr != nil {
				fmt.Fprintf(stderr, "Error: %v\n", manifestErr)
				return 1
			}
			if *manifestFlag != "" {
				fmt.Fprintf(statusWriter, "✓ Manifest written → %s\n", *manifestFlag)
			}
			if *redactFlag {
				fmt.Fprintf(statusWriter, "✓ Redacted %d sensitive item(s)\n", redactionCount)
			}
			fmt.Fprintf(statusWriter, "✓ Private %s analysis completed → %s\n", result.Mode, destination)
			return 0
		}
		if schemaValue != "" {
			payload, err := structured.Extract(schemaValue, documents)
			if err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			rendered, err := structured.Render(payload, string(outputFormat))
			if err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			destination, err := deliverRaw(rendered, *outputPath, *stdoutFlag, clipboardAdapter, stdout)
			if err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			statusWriter := stdout
			if *stdoutFlag {
				statusWriter = stderr
			}
			if manifestErr := writeExtractionManifest(*manifestFlag, manifestDocuments, rendered, destination, manifestOptions(outputFormat, *layoutFlag, *languageFlag, "schema:"+schemaValue, *smartFlag, *enhanceFlag, *redactFlag)); manifestErr != nil {
				fmt.Fprintf(stderr, "Error: %v\n", manifestErr)
				return 1
			}
			if *manifestFlag != "" {
				fmt.Fprintf(statusWriter, "✓ Manifest written → %s\n", *manifestFlag)
			}
			if *redactFlag {
				fmt.Fprintf(statusWriter, "✓ Redacted %d sensitive item(s)\n", redactionCount)
			}
			fmt.Fprintf(statusWriter, "✓ Extracted %s data from %d document(s) → %s\n", schemaValue, len(documents), destination)
			return 0
		}
		destination, err := deliverDocuments(documents, outputFormat, *chunkSize, *outputPath, *stdoutFlag, *richFlag, clipboardAdapter, stdout)
		if err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		statusWriter := stdout
		if *stdoutFlag {
			statusWriter = stderr
		}
		if *manifestFlag != "" {
			rendered, renderErr := clipoutput.Render(documents, outputFormat, *chunkSize)
			if renderErr != nil {
				fmt.Fprintf(stderr, "Error: %v\n", renderErr)
				return 1
			}
			if manifestErr := writeExtractionManifest(*manifestFlag, manifestDocuments, rendered, destination, manifestOptions(outputFormat, *layoutFlag, *languageFlag, "extract", *smartFlag, *enhanceFlag, *redactFlag)); manifestErr != nil {
				fmt.Fprintf(stderr, "Error: %v\n", manifestErr)
				return 1
			}
			fmt.Fprintf(statusWriter, "✓ Manifest written → %s\n", *manifestFlag)
		}
		if *redactFlag {
			fmt.Fprintf(statusWriter, "✓ Redacted %d sensitive item(s)\n", redactionCount)
		}
		fmt.Fprintf(statusWriter, "✓ Processed %d file(s) as %s → %s\n", len(documents), outputFormat, destination)
		return 0
	}

	// Detect file type to determine range unit for success message
	fileType, err := detect.Type(resolvedPath)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	// Lookup parser to get range unit
	parserObj, err := reg.Lookup(fileType)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	// Handle --list or --inspect flag: inspect document units
	if *listFlag || *inspectFlag {
		if err := listDocumentUnits(resolvedPath, parserObj, ctx); err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		return 0
	}

	// Run the extraction pipeline
	var extractErr error
	if rangeObj != nil {
		extractErr = app.ExtractWithRange(ctx, resolvedPath, rangeObj)
	} else {
		extractErr = app.Extract(ctx, resolvedPath)
	}
	if extractErr != nil {
		fmt.Fprintf(stderr, "Error: %v\n", extractErr)
		return 1
	}

	// Success
	fmt.Fprintf(stdout, "✓ Found: %s\n", resolvedPath)
	if rangeObj != nil {
		// Determine the correct range unit based on file type
		rangeUnit := parser.RangeUnit("blocks") // default
		if rangeParser, ok := parserObj.(parser.RangeParser); ok {
			rangeUnit = rangeParser.GetRangeUnit()
		}

		// Handle special range formats
		if rangeObj.Start == -1 {
			fmt.Fprintf(stdout, "✓ Extracted from start to %s %d successfully\n", rangeUnit, rangeObj.End)
		} else if rangeObj.End == -1 {
			fmt.Fprintf(stdout, "✓ Extracted from %s %d to end successfully\n", rangeUnit, rangeObj.Start)
		} else {
			fmt.Fprintf(stdout, "✓ Extracted %s %d-%d successfully\n", rangeUnit, rangeObj.Start, rangeObj.End)
		}
	} else {
		fmt.Fprintln(stdout, "✓ Extracted text successfully")
	}
	fmt.Fprintln(stdout, "✓ Copied to clipboard")

	return 0
}

func main() {
	// Run the application with os.Args and standard output/error streams
	os.Exit(Run(os.Args[1:], os.Stdout, os.Stderr))
}

// listDocumentUnits prints the available units in a document.
func listDocumentUnits(resolvedPath string, parserObj parser.Parser, ctx context.Context) error {
	fmt.Printf("Document: %s\n", resolvedPath)

	// Detect format from file extension
	ext := strings.ToLower(filepath.Ext(resolvedPath))
	ext = strings.TrimPrefix(ext, ".")
	fmt.Printf("Format: %s\n", strings.ToUpper(ext))

	// Get range unit
	rangeUnit := parser.RangeUnit("blocks")
	if rangeParser, ok := parserObj.(parser.RangeParser); ok {
		rangeUnit = rangeParser.GetRangeUnit()
	}
	fmt.Printf("Range unit: %s\n", rangeUnit)

	// Try to list units
	if lister, ok := parserObj.(parser.DocumentLister); ok {
		total, unitNames, err := lister.ListUnits(ctx, parser.ParseRequest{File: resolvedPath})
		if err != nil {
			return fmt.Errorf("listing document units: %w", err)
		}

		// Print unit names
		if len(unitNames) > 0 {
			fmt.Printf("%s:\n", capitalizeUnit(rangeUnit))
			for i, name := range unitNames {
				if name != "" {
					fmt.Printf("%d. %s\n", i+1, name)
				} else {
					fmt.Printf("%d.\n", i+1)
				}
			}
		} else {
			fmt.Printf("%s: %d\n", capitalizeUnit(rangeUnit), total)
		}
	} else {
		fmt.Printf("%s: %d\n", capitalizeUnit(rangeUnit), 0)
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

// realClipboard adapts the clipboard package to the application.Clipboard interface.
type realClipboard struct{}

func (r *realClipboard) Copy(text string) error {
	return clipboard.Copy(text)
}

func (r *realClipboard) CopyRich(plainText, html string) error {
	return clipboard.CopyRich(plainText, html)
}

func showHelp() {
	fmt.Println("Clip - Copy text from documents to your clipboard")
	fmt.Println()
	fmt.Println("Usage:")
	fmt.Println("    clip <filename>")
	fmt.Println("    clip <filename> <range>")
	fmt.Println()
	fmt.Println("Examples:")
	fmt.Println("    clip report.pdf")
	fmt.Println("    clip report.pdf 5-10")
	fmt.Println("    clip \"The Brain.docx\" 1-3")
	fmt.Println("    clip presentation.pptx 2-5")
	fmt.Println("    clip spreadsheet.xlsx 2-10")
	fmt.Println("    clip --smart scanned.pdf")
	fmt.Println("    clip --image receipt.png")
	fmt.Println("    clip --pdf --layout exact report.pdf")
	fmt.Println("    clip --screen")
	fmt.Println("    clip --screen --format markdown --stdout")
	fmt.Println("    clip --rich --pdf report.pdf")
	fmt.Println("    clip --make-searchable scanned.pdf")
	fmt.Println("    clip --make-searchable --output archive.pdf scanned.pdf")
	fmt.Println("    clip --watch")
	fmt.Println("    clip --watch --smart --rich")
	fmt.Println("    clip --clipboard")
	fmt.Println("    clip --clipboard --smart --stdout")
	fmt.Println("    clip --auto")
	fmt.Println("    clip --auto --smart --format json --stdout")
	fmt.Println("    clip --enhance difficult-scan.png")
	fmt.Println("    clip --screen --enhance --layout exact")
	fmt.Println("    clip --index ./documents")
	fmt.Println("    clip --search \"payment terms\"")
	fmt.Println("    clip --search \"quarterly revenue\" --format json --stdout")
	fmt.Println("    clip --schema invoice --format json invoice.pdf")
	fmt.Println("    clip --tables --format csv statement.pdf")
	fmt.Println("    clip --preset-save research --smart --enhance --format markdown")
	fmt.Println("    clip --preset-run research report.pdf")
	fmt.Println("    clip --watch-folder ./inbox --output-dir ./processed --once")
	fmt.Println("    clip --summarize --sentences 5 --stdout report.pdf")
	fmt.Println("    clip --ask \"When is payment due?\" --stdout contract.pdf")
	fmt.Println("    clip --compare revised.pdf --format markdown --stdout original.pdf")
	fmt.Println("    clip --sensitive --format json --stdout customer-list.xlsx")
	fmt.Println("    clip --redact --sensitive-types email,phone --output safe.txt notes.pdf")
	fmt.Println("    clip --output report.md --manifest report.clip.json report.pdf")
	fmt.Println("    clip --verify-manifest report.clip.json")
	fmt.Println("    clip --quality --min-quality 80 --format json --stdout scan.pdf")
	fmt.Println("    clip https://example.com/public-report.pdf --stdout")
	fmt.Println("    cat scan.png | clip --stdin --stdin-name scan.png --stdout")
	fmt.Println("    clip --recursive --jobs 4 --format jsonl --stdout ./documents")
	fmt.Println("    clip --format jsonl --chunks 1200 --stdout handbook.pdf")
	fmt.Println("    clip --recursive --output knowledge.md ./documents")
	fmt.Println()
	fmt.Println("Clip searches common locations when only a filename is provided.")
	fmt.Println()
	fmt.Println("Supported formats and their range units:")
	fmt.Println("  DOCX      -> sections")
	fmt.Println("  PPT/PPTX  -> slides")
	fmt.Println("  ODT       -> paragraphs")
	fmt.Println("  RTF       -> paragraphs")
	fmt.Println("  TXT       -> lines")
	fmt.Println("  Markdown  -> blocks")
	fmt.Println("  CSV       -> rows")
	fmt.Println("  XLSX      -> rows")
	fmt.Println("  ODS       -> rows")
	fmt.Println("  JSON      -> entries")
	fmt.Println("  XML       -> entries")
	fmt.Println("  HTML      -> blocks")
	fmt.Println("  YAML      -> values")
	fmt.Println("  Images    -> OCR (PNG, JPEG, GIF, BMP, TIFF, WebP)")
	fmt.Println()
	fmt.Println("Additional commands:")
	fmt.Println("  clip --version")
	fmt.Println("  clip --help")
	fmt.Println("  clip --ocr-status")
	fmt.Println("  clip --completion bash|zsh|fish|powershell")
	fmt.Println("  clip --models")
	fmt.Println("  clip --model-install <directory>")
	fmt.Println("  clip --model-use <name>")
	fmt.Println("  clip --model-remove <name>")
	fmt.Println()
	fmt.Println("Advanced OCR and workflow options:")
	fmt.Println("  --smart             Clean OCR and preserve structure as Markdown")
	fmt.Println("  --enhance           Run adaptive multi-pass OCR for difficult scans")
	fmt.Println("  --image             Run layout-aware OCR on an image")
	fmt.Println("  --pdf               Preserve the spatial layout of a PDF")
	fmt.Println("  --layout <mode>     auto, plain, or exact")
	fmt.Println("  --screen            Select a screen region, OCR it, and copy the text")
	fmt.Println("  --rich              Copy formatted text with a plain-text fallback")
	fmt.Println("  --make-searchable   Preserve a PDF and add an invisible OCR text layer")
	fmt.Println("  --watch             OCR each image copied to the clipboard until stopped")
	fmt.Println("  --clipboard         OCR the current clipboard image once and exit")
	fmt.Println("  --auto              Detect and process a clipboard image, path, URL, or text")
	fmt.Println("  --index             Build or update the private local document index")
	fmt.Println("  --search <query>    Search the local document index")
	fmt.Println("  --library <file>    Select a local index file")
	fmt.Println("  --limit <count>     Limit search results (default 20)")
	fmt.Println("  --schema <name>     Extract invoice, receipt, form, or table data")
	fmt.Println("  --tables            Extract tabular rows (alias for --schema table)")
	fmt.Println("  --format <format>   text, markdown, json, jsonl, or csv")
	fmt.Println("  --chunks <size>     Create AI-ready chunks")
	fmt.Println("  --output <file>     Write to a file instead of clipboard")
	fmt.Println("  --stdout            Print extracted content")
	fmt.Println("  --recursive         Process directories recursively")
	fmt.Println("  --lang <hint>       Select a language from the installed OCR model packs")
	fmt.Println("  --models            List built-in and installed OCR model packs")
	fmt.Println("  --model-install     Verify and install a local OCR model pack")
	fmt.Println("  --model-use         Activate an installed pack for --lang auto")
	fmt.Println("  --model-remove      Remove an optional installed model pack")
	fmt.Println("  --presets           List saved workflow presets")
	fmt.Println("  --preset-save       Save current processing options")
	fmt.Println("  --preset-run        Apply a saved preset to an input")
	fmt.Println("  --preset-delete     Delete a saved preset")
	fmt.Println("  --watch-folder      Process new and changed documents in a folder")
	fmt.Println("  --output-dir        Destination directory for folder automation")
	fmt.Println("  --once              Run one folder pass and exit")
	fmt.Println("  --interval          Folder scan interval (default 2s)")
	fmt.Println("  --summarize         Create a cited extractive summary fully offline")
	fmt.Println("  --ask <question>    Find and rank supporting evidence with citations")
	fmt.Println("  --compare <file>    Compare two documents by private local analysis")
	fmt.Println("  --sentences <count> Limit summary or evidence results (default 5)")
	fmt.Println("  --sensitive         Report sensitive values using masked previews")
	fmt.Println("  --redact            Replace sensitive values in extracted content")
	fmt.Println("  --sensitive-types   card,email,ip,phone, or all (default all)")
	fmt.Println("  --manifest <file>   Write hashes and extraction options to a receipt")
	fmt.Println("  --verify-manifest   Verify files recorded in an extraction receipt")
	fmt.Println("  --quality           Score extraction health and explain quality warnings")
	fmt.Println("  --min-quality <n>   Exit unsuccessfully below the required 0-100 score")
	fmt.Println("  --stdin             Read one bounded document or text stream from stdin")
	fmt.Println("  --stdin-name <name> Provide the type-bearing filename for piped input")
	fmt.Println("  --jobs <count>      Extract a directory with 1-16 ordered workers")
	fmt.Println()
	fmt.Println("OCR is built in and works offline; no external tools are required.")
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
				Source: path,
				Type:   strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), "."),
				Text:   result.Text,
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
					Source: path,
					Type:   strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), "."),
					Text:   result.Text,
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

func writeExtractionManifest(path string, documents []clipoutput.Document, rendered, destination string, options map[string]string) error {
	if path == "" {
		return nil
	}
	paths := make([]string, 0, len(documents))
	for _, document := range documents {
		paths = append(paths, document.Source)
	}
	manifest, err := provenance.Create(paths, rendered, destination, version, options)
	if err != nil {
		return err
	}
	return provenance.Write(path, manifest)
}

func manifestOptions(format clipoutput.Format, layout, language, mode string, smart, enhance, redact bool) map[string]string {
	return map[string]string{
		"enhance":  fmt.Sprint(enhance),
		"format":   string(format),
		"language": language,
		"layout":   layout,
		"mode":     mode,
		"redact":   fmt.Sprint(redact),
		"smart":    fmt.Sprint(smart),
	}
}

func deliverDocuments(
	documents []clipoutput.Document,
	format clipoutput.Format,
	chunkSize int,
	outputPath string,
	stdoutFlag, rich bool,
	clipboardAdapter *realClipboard,
	stdout io.Writer,
) (string, error) {
	rendered, err := clipoutput.Render(documents, format, chunkSize)
	if err != nil {
		return "", err
	}
	if outputPath != "" {
		if err := os.WriteFile(outputPath, []byte(rendered), 0600); err != nil {
			return "", fmt.Errorf("write output: %w", err)
		}
		return outputPath, nil
	}
	if stdoutFlag {
		fmt.Fprintln(stdout, rendered)
		return "stdout", nil
	}
	if rich {
		richHTML, err := clipoutput.RenderHTML(documents)
		if err != nil {
			return "", err
		}
		if err := clipboardAdapter.CopyRich(rendered, richHTML); err != nil {
			return "", fmt.Errorf("failed to copy rich text: %w", err)
		}
		return "clipboard", nil
	}
	if err := clipboardAdapter.Copy(rendered); err != nil {
		return "", fmt.Errorf("failed to copy to clipboard: %w", err)
	}
	return "clipboard", nil
}

func deliverRaw(rendered, outputPath string, stdoutFlag bool, clipboardAdapter *realClipboard, stdout io.Writer) (string, error) {
	if outputPath != "" {
		if err := os.WriteFile(outputPath, []byte(rendered), 0600); err != nil {
			return "", fmt.Errorf("write output: %w", err)
		}
		return outputPath, nil
	}
	if stdoutFlag {
		fmt.Fprintln(stdout, rendered)
		return "stdout", nil
	}
	if err := clipboardAdapter.Copy(rendered); err != nil {
		return "", fmt.Errorf("failed to copy to clipboard: %w", err)
	}
	return "clipboard", nil
}

func buildPresetArgs(smart, enhance, recursive, stdoutFlag, tables bool, format string, chunks int, layout, language, schema string) []string {
	var args []string
	if smart {
		args = append(args, "--smart")
	}
	if enhance {
		args = append(args, "--enhance")
	}
	if recursive {
		args = append(args, "--recursive")
	}
	if stdoutFlag {
		args = append(args, "--stdout")
	}
	if tables {
		args = append(args, "--tables")
	} else if schema != "" {
		args = append(args, "--schema", schema)
	}
	if format != "text" {
		args = append(args, "--format", format)
	}
	if chunks > 0 {
		args = append(args, "--chunks", fmt.Sprint(chunks))
	}
	if layout != "auto" {
		args = append(args, "--layout", layout)
	}
	if language != "auto" {
		args = append(args, "--lang", language)
	}
	return args
}

func pathWithin(root, candidate string) bool {
	relative, err := filepath.Rel(root, candidate)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func automationDestination(root, outputDirectory, source, format, schema string) (string, error) {
	relative, err := filepath.Rel(root, source)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("automation source escaped the watched folder")
	}
	base := strings.TrimSuffix(relative, filepath.Ext(relative))
	if schema != "" {
		base += "." + schema
	}
	extension := map[string]string{"text": ".txt", "markdown": ".md", "json": ".json", "jsonl": ".jsonl", "csv": ".csv"}[format]
	if extension == "" {
		return "", fmt.Errorf("unsupported automation output format %q", format)
	}
	return filepath.Join(outputDirectory, base+extension), nil
}

func writePrivateAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".clip-output-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary output: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0600); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return fmt.Errorf("publish automation output: %w", err)
	}
	return nil
}

func batchFiles(root string, recursive bool) ([]string, error) {
	const maxBatchFiles = 1000
	var paths []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != root && !recursive {
				return filepath.SkipDir
			}
			return nil
		}
		if !isSupportedBatchExtension(filepath.Ext(path)) {
			return nil
		}
		if _, err := detect.Type(path); err != nil {
			return nil
		}
		paths = append(paths, path)
		if len(paths) > maxBatchFiles {
			return fmt.Errorf("batch exceeds the %d-file safety limit", maxBatchFiles)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan directory: %w", err)
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no supported documents found in %s", root)
	}
	sort.Strings(paths)
	return paths, nil
}

func automationFiles(root string) ([]string, error) {
	const maxBatchFiles = 1000
	var paths []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !isSupportedBatchExtension(filepath.Ext(path)) {
			return nil
		}
		if _, err := detect.Type(path); err != nil {
			return nil
		}
		paths = append(paths, path)
		if len(paths) > maxBatchFiles {
			return fmt.Errorf("watched folder exceeds the %d-file safety limit", maxBatchFiles)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan watched folder: %w", err)
	}
	sort.Strings(paths)
	return paths, nil
}

func isSupportedBatchExtension(extension string) bool {
	switch strings.ToLower(extension) {
	case ".pdf", ".docx", ".ppt", ".pptx", ".odt", ".rtf", ".txt", ".md", ".csv", ".xlsx", ".ods", ".json", ".xml", ".html", ".htm", ".yaml", ".yml", ".png", ".jpg", ".jpeg", ".gif", ".bmp", ".tif", ".tiff", ".webp":
		return true
	default:
		return false
	}
}

func validateOCRLanguage(language string) error {
	if strings.EqualFold(language, "eng") {
		language = "en"
	}
	manager, err := modelpacks.DefaultManager()
	if err != nil {
		return err
	}
	if manager.Supports(language) {
		return nil
	}
	return fmt.Errorf("no installed OCR model pack supports language %q; use --models to inspect available languages", language)
}

func completionScript(shell string) (string, error) {
	flags := "--help --version --list --inspect --ocr-status --models --model-install --model-use --model-remove --presets --preset-save --preset-run --preset-delete --watch-folder --output-dir --once --interval --summarize --ask --compare --sentences --sensitive --redact --sensitive-types --manifest --verify-manifest --quality --min-quality --stdin --stdin-name --jobs --smart --enhance --image --pdf --screen --rich --make-searchable --watch --clipboard --auto --index --search --library --limit --schema --tables --layout --format --chunks --output --stdout --recursive --lang --completion"
	switch strings.ToLower(shell) {
	case "bash":
		return "_clip() { COMPREPLY=( $(compgen -W '" + flags + "' -- \"${COMP_WORDS[COMP_CWORD]}\") ); }\ncomplete -F _clip clip\n", nil
	case "zsh":
		return "#compdef clip\n_arguments '*:file:_files' '" + strings.ReplaceAll(flags, " ", "' '") + "'\n", nil
	case "fish":
		var result strings.Builder
		for _, value := range strings.Fields(flags) {
			fmt.Fprintf(&result, "complete -c clip -l %s\n", strings.TrimPrefix(value, "--"))
		}
		return result.String(), nil
	case "powershell":
		return "Register-ArgumentCompleter -Native -CommandName clip -ScriptBlock { param($wordToComplete) @('" + strings.ReplaceAll(flags, " ", "','") + "') | Where-Object { $_ -like \"$wordToComplete*\" } }\n", nil
	default:
		return "", fmt.Errorf("unsupported shell %q", shell)
	}
}

func runScreenCapture(
	ctx context.Context,
	app *application.Application,
	clipboardAdapter *realClipboard,
	outputFormat clipoutput.Format,
	chunkSize int,
	outputPath string,
	stdoutFlag bool,
	rich bool,
	selection parser.Selection,
	stdout, stderr io.Writer,
) int {
	statusWriter := stdout
	if stdoutFlag {
		statusWriter = stderr
	}
	fmt.Fprintln(statusWriter, "Select an area of the screen…")
	capture, err := captureScreen(ctx)
	if err != nil {
		if errors.Is(err, screencapture.ErrCancelled) {
			fmt.Fprintln(stderr, "Screen capture cancelled")
			return 1
		}
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	defer os.Remove(capture.Path)

	result, err := app.ExtractText(ctx, capture.Path, nil, selection)
	if err != nil {
		fmt.Fprintf(stderr, "Error: screen OCR failed: %v\n", err)
		return 1
	}
	rendered, err := clipoutput.Render([]clipoutput.Document{{
		Source: "screen.png",
		Type:   "png",
		Text:   result.Text,
	}}, outputFormat, chunkSize)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	destination := "clipboard"
	switch {
	case outputPath != "":
		if err := os.WriteFile(outputPath, []byte(rendered), 0600); err != nil {
			fmt.Fprintf(stderr, "Error: write output: %v\n", err)
			return 1
		}
		destination = outputPath
	case stdoutFlag:
		fmt.Fprintln(stdout, rendered)
		destination = "stdout"
	default:
		if rich {
			richHTML, err := clipoutput.RenderHTML([]clipoutput.Document{{Source: "screen.png", Type: "png", Text: result.Text}})
			if err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			if err := clipboardAdapter.CopyRich(rendered, richHTML); err != nil {
				fmt.Fprintf(stderr, "Error: failed to copy rich text: %v\n", err)
				return 1
			}
		} else if err := clipboardAdapter.Copy(rendered); err != nil {
			fmt.Fprintf(stderr, "Error: failed to copy to clipboard: %v\n", err)
			return 1
		}
	}

	fmt.Fprintf(statusWriter, "✓ Captured %d × %d\n", capture.Width, capture.Height)
	fmt.Fprintf(statusWriter, "✓ Recognized %d words\n", len(strings.Fields(result.Text)))
	fmt.Fprintf(statusWriter, "✓ Sent to %s\n", destination)
	return 0
}

func searchableOutputPath(inputPath string) string {
	extension := filepath.Ext(inputPath)
	return strings.TrimSuffix(inputPath, extension) + ".searchable.pdf"
}

// getFilePathAndRangeFromArgs extracts the file path and optional range argument from parsed flag arguments.
// This function handles quoted filenames with spaces and intelligently distinguishes between
// filename words and range arguments.
func getFilePathAndRangeFromArgs(args []string) (string, string) {
	// If no arguments, return empty
	if len(args) == 0 {
		return "", ""
	}

	// If only one argument, it's the filename
	if len(args) == 1 {
		return args[0], ""
	}

	// If multiple arguments, we need to determine if the last argument is a range
	// A range argument should contain digits and optionally a dash
	lastArg := args[len(args)-1]
	if isRangeArgument(lastArg) {
		// Last argument is a range, join the rest as filename
		filename := strings.Join(args[:len(args)-1], " ")
		return filename, lastArg
	}

	// If last argument is not a range, treat all arguments as filename
	filename := strings.Join(args, " ")
	return filename, ""
}

// isRangeArgument checks if an argument looks like a range specification.
// A valid range contains digits and optionally a dash (e.g., "5", "5-10", "1-", "-10").
func isRangeArgument(arg string) bool {
	// Remove any quotes from the argument
	arg = strings.Trim(arg, `"`)

	// Check if empty
	if arg == "" {
		return false
	}

	// Check if it contains only digits, dashes, and optional whitespace
	hasDigits := false
	hasOtherChars := false

	for _, c := range arg {
		if c >= '0' && c <= '9' {
			hasDigits = true
		} else if c == '-' {
			// dash is handled below
		} else if !isSpace(c) {
			hasOtherChars = true
		}
	}

	// Must have at least one digit
	if !hasDigits {
		return false
	}

	// Count dashes - valid ranges have at most one dash
	dashCount := strings.Count(arg, "-")
	if dashCount > 1 {
		return false
	}

	// Check for open-ended ranges: "N-" or "-N"
	if dashCount == 1 {
		if arg[0] == '-' {
			// "-N" format - must have digits after the dash
			for _, c := range arg[1:] {
				if c >= '0' && c <= '9' {
					return true
				}
			}
			return false
		}
		if arg[len(arg)-1] == '-' {
			// "N-" format - must have digits before the dash
			for _, c := range arg[:len(arg)-1] {
				if c >= '0' && c <= '9' {
					return true
				}
			}
			return false
		}
	}

	// Check for valid dash-separated format: "N" or "N-M"
	// Must not have other characters
	if !hasOtherChars {
		return true
	}

	return false
}

// isSpace checks if a character is whitespace
func isSpace(c rune) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}
