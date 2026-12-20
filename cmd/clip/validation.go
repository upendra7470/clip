package main

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	clipLayout "github.com/upendra7470/clip/internal/layout"
	clipoutput "github.com/upendra7470/clip/internal/output"
	"github.com/upendra7470/clip/internal/sensitive"
	"github.com/upendra7470/clip/internal/structured"
)

func (c *invocation) validateInput() int {
	if c.jobsFlag < 1 || c.jobsFlag > 16 {
		fmt.Fprintln(c.stderr, "Error: --jobs must be between 1 and 16")
		return 1
	}
	if c.stdinNameFlag != "" && !c.stdinFlag {
		fmt.Fprintln(c.stderr, "Error: --stdin-name requires --stdin")
		return 1
	}
	if c.stdinFlag {
		if len(c.flagSet.Args()) != 0 {
			fmt.Fprintln(c.stderr, "Error: --stdin does not accept a separate filename or range")
			return 1
		}
		if c.autoFlag || c.clipboardFlag || c.watchFlag || c.screenFlag || c.indexFlag || c.searchFlag != "" || c.watchFolderFlag != "" || c.listFlag || c.inspectFlag || c.modelsFlag || c.modelInstallFlag != "" || c.modelUseFlag != "" || c.modelRemoveFlag != "" || c.presetsFlag || c.presetSaveFlag != "" || c.presetRunFlag != "" || c.presetDeleteFlag != "" {
			fmt.Fprintln(c.stderr, "Error: --stdin cannot be combined with another input mode or inspection")
			return 1
		}
		if c.manifestFlag != "" {
			fmt.Fprintln(c.stderr, "Error: --manifest is unavailable for temporary stdin input")
			return 1
		}
		if c.jobsFlag != 1 {
			fmt.Fprintln(c.stderr, "Error: --jobs applies to directory extraction, not --stdin")
			return 1
		}
	}
	if c.jobsFlag != 1 && (c.autoFlag || c.clipboardFlag || c.watchFlag || c.screenFlag || c.indexFlag || c.searchFlag != "" || c.watchFolderFlag != "" || c.searchableFlag || c.listFlag || c.inspectFlag) {
		fmt.Fprintln(c.stderr, "Error: --jobs applies only to directory extraction")
		return 1
	}
	if c.jobsFlag != 1 && (c.modelsFlag || c.modelInstallFlag != "" || c.modelUseFlag != "" || c.modelRemoveFlag != "" || c.presetsFlag || c.presetSaveFlag != "" || c.presetRunFlag != "" || c.presetDeleteFlag != "") {
		fmt.Fprintln(c.stderr, "Error: --jobs cannot be combined with management commands")
		return 1
	}
	return 0
}

func (c *invocation) validateOptions() int {
	var err error
	if c.chunkSize < 0 {
		fmt.Fprintln(c.stderr, "Error: --chunks must be zero or greater")
		return 1
	}
	if c.summarizeFlag {
		c.intelligenceCommands++
	}
	if strings.TrimSpace(c.askFlag) != "" {
		c.intelligenceCommands++
	}
	if strings.TrimSpace(c.compareFlag) != "" {
		c.intelligenceCommands++
	}
	if c.intelligenceCommands > 1 {
		fmt.Fprintln(c.stderr, "Error: choose only one of --summarize, --ask, or --compare")
		return 1
	}
	if c.sentencesFlag < 1 || c.sentencesFlag > 50 {
		fmt.Fprintln(c.stderr, "Error: --sentences must be between 1 and 50")
		return 1
	}
	if c.intelligenceCommands == 0 && c.sentencesFlag != 5 {
		fmt.Fprintln(c.stderr, "Error: --sentences requires --summarize or --ask")
		return 1
	}
	if c.intelligenceCommands > 0 {
		if c.schemaValue != "" || c.tablesFlag || c.autoFlag || c.clipboardFlag || c.watchFlag || c.screenFlag || c.searchableFlag || c.listFlag || c.inspectFlag || c.indexFlag || c.searchFlag != "" || c.watchFolderFlag != "" {
			fmt.Fprintln(c.stderr, "Error: document intelligence requires file or directory input and cannot be combined with other analysis modes")
			return 1
		}
		if c.richFlag || c.chunkSize > 0 {
			fmt.Fprintln(c.stderr, "Error: document intelligence does not support --rich or --chunks")
			return 1
		}
		if c.compareFlag != "" && c.recursiveFlag {
			fmt.Fprintln(c.stderr, "Error: --compare accepts two files and does not support --recursive")
			return 1
		}
	}
	if c.sensitiveFlag && c.redactFlag {
		fmt.Fprintln(c.stderr, "Error: --sensitive and --redact cannot be used together")
		return 1
	}
	if !c.sensitiveFlag && !c.redactFlag && c.sensitiveTypesFlag != "all" {
		fmt.Fprintln(c.stderr, "Error: --sensitive-types requires --sensitive or --redact")
		return 1
	}
	c.sensitiveTypes, err = sensitive.ParseTypes(c.sensitiveTypesFlag)
	if err != nil {
		fmt.Fprintf(c.stderr, "Error: %v\n", err)
		return 1
	}
	if c.sensitiveFlag {
		if c.intelligenceCommands > 0 || c.schemaValue != "" || c.tablesFlag || c.autoFlag || c.clipboardFlag || c.watchFlag || c.screenFlag || c.searchableFlag || c.listFlag || c.inspectFlag || c.indexFlag || c.searchFlag != "" || c.watchFolderFlag != "" {
			fmt.Fprintln(c.stderr, "Error: --sensitive requires file or directory input and cannot be combined with another analysis mode")
			return 1
		}
		if c.richFlag || c.chunkSize > 0 {
			fmt.Fprintln(c.stderr, "Error: --sensitive does not support --rich or --chunks")
			return 1
		}
	}
	if c.redactFlag && (c.autoFlag || c.clipboardFlag || c.watchFlag || c.screenFlag || c.searchableFlag || c.listFlag || c.inspectFlag || c.indexFlag || c.searchFlag != "" || c.watchFolderFlag != "") {
		fmt.Fprintln(c.stderr, "Error: --redact currently requires file or directory input")
		return 1
	}
	if c.manifestFlag != "" {
		if c.autoFlag || c.clipboardFlag || c.watchFlag || c.screenFlag || c.searchableFlag || c.listFlag || c.inspectFlag || c.indexFlag || c.searchFlag != "" || c.watchFolderFlag != "" {
			fmt.Fprintln(c.stderr, "Error: --manifest requires file or directory extraction")
			return 1
		}
		if c.richFlag {
			fmt.Fprintln(c.stderr, "Error: --manifest does not support --rich output")
			return 1
		}
		if c.outputPath != "" {
			manifestPath, manifestErr := filepath.Abs(c.manifestFlag)
			outputFile, outputErr := filepath.Abs(c.outputPath)
			if manifestErr == nil && outputErr == nil && filepath.Clean(manifestPath) == filepath.Clean(outputFile) {
				fmt.Fprintln(c.stderr, "Error: --manifest and --output must use different files")
				return 1
			}
		}
	}
	if c.minQualityFlag < 0 || c.minQualityFlag > 100 || math.IsNaN(c.minQualityFlag) || math.IsInf(c.minQualityFlag, 0) {
		fmt.Fprintln(c.stderr, "Error: --min-quality must be between 0 and 100")
		return 1
	}
	if !c.qualityFlag && c.minQualityFlag != 0 {
		fmt.Fprintln(c.stderr, "Error: --min-quality requires --quality")
		return 1
	}
	if c.qualityFlag {
		if c.intelligenceCommands > 0 || c.sensitiveFlag || c.redactFlag || c.schemaValue != "" || c.tablesFlag || c.autoFlag || c.clipboardFlag || c.watchFlag || c.screenFlag || c.searchableFlag || c.listFlag || c.inspectFlag || c.indexFlag || c.searchFlag != "" || c.watchFolderFlag != "" {
			fmt.Fprintln(c.stderr, "Error: --quality requires file or directory input and cannot be combined with another analysis mode")
			return 1
		}
		if c.richFlag || c.chunkSize > 0 {
			fmt.Fprintln(c.stderr, "Error: --quality does not support --rich or --chunks")
			return 1
		}
	}
	if c.limitFlag <= 0 || c.limitFlag > 1000 {
		fmt.Fprintln(c.stderr, "Error: --limit must be between 1 and 1000")
		return 1
	}
	if c.indexFlag && c.searchFlag != "" {
		fmt.Fprintln(c.stderr, "Error: --index and --search cannot be used together")
		return 1
	}
	if c.tablesFlag {
		if c.schemaValue != "" && c.schemaValue != "table" {
			fmt.Fprintln(c.stderr, "Error: --tables cannot be combined with a non-table --schema")
			return 1
		}
		c.schemaValue = "table"
	}
	if c.schemaValue != "" {
		if err := structured.ValidateSchema(c.schemaValue); err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		if c.autoFlag || c.clipboardFlag || c.watchFlag || c.screenFlag || c.searchableFlag || c.listFlag || c.inspectFlag || c.indexFlag || c.searchFlag != "" {
			fmt.Fprintln(c.stderr, "Error: structured extraction requires a file or directory input")
			return 1
		}
		if c.richFlag {
			fmt.Fprintln(c.stderr, "Error: structured extraction does not support --rich")
			return 1
		}
		if c.chunkSize > 0 {
			fmt.Fprintln(c.stderr, "Error: structured extraction does not support --chunks")
			return 1
		}
	}
	if c.intervalFlag < time.Second || c.intervalFlag > 24*time.Hour {
		fmt.Fprintln(c.stderr, "Error: --interval must be between 1s and 24h")
		return 1
	}
	if c.watchFolderFlag == "" && (c.onceFlag || c.outputDirFlag != "") {
		fmt.Fprintln(c.stderr, "Error: --once and --output-dir require --watch-folder")
		return 1
	}
	if c.watchFolderFlag != "" {
		if c.autoFlag || c.clipboardFlag || c.watchFlag || c.screenFlag || c.imageFlag || c.pdfFlag || c.searchableFlag || c.listFlag || c.inspectFlag || c.indexFlag || c.searchFlag != "" {
			fmt.Fprintln(c.stderr, "Error: --watch-folder cannot be combined with other input modes")
			return 1
		}
		if c.outputDirFlag == "" {
			fmt.Fprintln(c.stderr, "Error: --watch-folder requires --output-dir")
			return 1
		}
		if c.richFlag || c.stdoutFlag || c.outputPath != "" {
			fmt.Fprintln(c.stderr, "Error: folder automation writes to --output-dir and cannot use rich, stdout, or --output")
			return 1
		}
	}
	if (c.indexFlag || c.searchFlag != "") && (c.autoFlag || c.clipboardFlag || c.watchFlag || c.screenFlag || c.imageFlag || c.pdfFlag || c.searchableFlag || c.listFlag || c.inspectFlag) {
		fmt.Fprintln(c.stderr, "Error: local search commands cannot be combined with other input modes")
		return 1
	}
	if c.indexFlag && (c.richFlag || c.stdoutFlag || c.outputPath != "" || c.chunkSize > 0) {
		fmt.Fprintln(c.stderr, "Error: --index accepts OCR, language, layout, and recursion options only")
		return 1
	}
	if c.searchFlag != "" && (c.richFlag || c.chunkSize > 0 || c.recursiveFlag) {
		fmt.Fprintln(c.stderr, "Error: --search does not support rich copy, chunks, or recursion")
		return 1
	}
	if c.imageFlag && c.pdfFlag {
		fmt.Fprintln(c.stderr, "Error: --image and --pdf cannot be used together")
		return 1
	}
	if c.screenFlag && (c.imageFlag || c.pdfFlag || c.listFlag || c.inspectFlag || c.recursiveFlag || c.searchableFlag) {
		fmt.Fprintln(c.stderr, "Error: --screen cannot be combined with file input modes, inspection, or recursion")
		return 1
	}
	if c.searchableFlag && (c.imageFlag || c.pdfFlag || c.richFlag || c.listFlag || c.inspectFlag || c.recursiveFlag || c.stdoutFlag || c.chunkSize > 0 || c.formatFlag != "text") {
		fmt.Fprintln(c.stderr, "Error: --make-searchable only accepts OCR, layout, language, and --output options")
		return 1
	}
	if c.watchFlag && (c.autoFlag || c.clipboardFlag || c.screenFlag || c.imageFlag || c.pdfFlag || c.searchableFlag || c.listFlag || c.inspectFlag || c.recursiveFlag || c.outputPath != "" || c.chunkSize > 0) {
		fmt.Fprintln(c.stderr, "Error: --watch cannot be combined with file modes, inspection, recursion, chunks, or --output")
		return 1
	}
	if c.clipboardFlag && (c.autoFlag || c.screenFlag || c.imageFlag || c.pdfFlag || c.searchableFlag || c.listFlag || c.inspectFlag || c.recursiveFlag || c.outputPath != "" || c.chunkSize > 0) {
		fmt.Fprintln(c.stderr, "Error: --clipboard cannot be combined with file modes, inspection, recursion, chunks, or --output")
		return 1
	}
	if c.autoFlag && (c.screenFlag || c.imageFlag || c.pdfFlag || c.searchableFlag || c.listFlag || c.inspectFlag) {
		fmt.Fprintln(c.stderr, "Error: --auto cannot be combined with explicit input modes or inspection")
		return 1
	}
	if _, err := clipLayout.ParseMode(c.layoutFlag); err != nil {
		fmt.Fprintf(c.stderr, "Error: %v\n", err)
		return 1
	}
	if err := validateOCRLanguage(c.languageFlag); err != nil {
		fmt.Fprintf(c.stderr, "Error: %v\n", err)
		return 1
	}
	c.outputFormat, err = clipoutput.ParseFormat(c.formatFlag)
	if err != nil {
		fmt.Fprintf(c.stderr, "Error: %v\n", err)
		return 1
	}
	if c.smartFlag && c.outputFormat == clipoutput.Text {
		c.outputFormat = clipoutput.Markdown
	}
	if c.richFlag && (c.stdoutFlag || c.outputPath != "") {
		fmt.Fprintln(c.stderr, "Error: --rich writes to the clipboard and cannot be combined with --stdout or --output")
		return 1
	}
	if c.richFlag && c.outputFormat != clipoutput.Text && c.outputFormat != clipoutput.Markdown {
		fmt.Fprintln(c.stderr, "Error: --rich supports text or markdown format, not JSON")
		return 1
	}
	return 0
}
