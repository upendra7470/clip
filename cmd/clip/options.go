package main

import (
	"flag"
	"time"

	"github.com/upendra7470/clip/internal/searchindex"
)

type options struct {
	cache              bool
	stream             bool
	helpFlag           bool
	helpAllFlag        bool
	hFlag              bool
	versionFlag        bool
	listFlag           bool
	inspectFlag        bool
	ocrStatus          bool
	formatFlag         string
	chunkSize          int
	outputPath         string
	stdoutFlag         bool
	smartFlag          bool
	enhanceFlag        bool
	recursiveFlag      bool
	languageFlag       string
	completionFlag     string
	imageFlag          bool
	pdfFlag            bool
	layoutFlag         string
	screenFlag         bool
	richFlag           bool
	searchableFlag     bool
	watchFlag          bool
	clipboardFlag      bool
	autoFlag           bool
	indexFlag          bool
	searchFlag         string
	libraryFlag        string
	limitFlag          int
	schemaFlag         string
	tablesFlag         bool
	modelsFlag         bool
	modelInstallFlag   string
	modelUseFlag       string
	modelRemoveFlag    string
	presetsFlag        bool
	presetSaveFlag     string
	presetRunFlag      string
	presetDeleteFlag   string
	watchFolderFlag    string
	outputDirFlag      string
	onceFlag           bool
	intervalFlag       time.Duration
	summarizeFlag      bool
	askFlag            string
	compareFlag        string
	sentencesFlag      int
	sensitiveFlag      bool
	redactFlag         bool
	sensitiveTypesFlag string
	manifestFlag       string
	verifyManifestFlag string
	qualityFlag        bool
	minQualityFlag     float64
	stdinFlag          bool
	stdinNameFlag      string
	jobsFlag           int
}

func (opts *options) bind(flagSet *flag.FlagSet) {
	flagSet.BoolVar(&opts.cache, "cache", false, "Cache local extraction results on disk for up to 24 hours")
	flagSet.BoolVar(&opts.stream, "stream", false, "Stream a .txt file or a JSONL directory to stdout")
	flagSet.BoolVar(&opts.helpFlag, "help", false, "Show help message")
	flagSet.BoolVar(&opts.helpAllFlag, "help-all", false, "List all command-line options")
	flagSet.BoolVar(&opts.hFlag, "h", false, "Show help message")
	flagSet.BoolVar(&opts.versionFlag, "version", false, "Show version information")
	flagSet.BoolVar(&opts.listFlag, "list", false, "List document units (pages, sections, slides, etc.)")
	flagSet.BoolVar(&opts.inspectFlag, "inspect", false, "Inspect document units (pages, sections, slides, etc.)")
	flagSet.BoolVar(&opts.ocrStatus, "ocr-status", false, "Show OCR engine availability")
	flagSet.StringVar(&opts.formatFlag, "format", "text", "Output format: text, markdown, json, jsonl, or csv")
	flagSet.IntVar(&opts.chunkSize, "chunks", 0, "Split output into AI-ready chunks of approximately N characters")
	flagSet.StringVar(&opts.outputPath, "output", "", "Write extracted content to a file instead of the clipboard")
	flagSet.BoolVar(&opts.stdoutFlag, "stdout", false, "Write extracted content to standard output")
	flagSet.BoolVar(&opts.smartFlag, "smart", false, "Enable OCR cleanup and structure-preserving Markdown output")
	flagSet.BoolVar(&opts.enhanceFlag, "enhance", false, "Use multi-pass preprocessing for difficult OCR")
	flagSet.BoolVar(&opts.recursiveFlag, "recursive", false, "Process supported files in subdirectories")
	flagSet.StringVar(&opts.languageFlag, "lang", "auto", "OCR language (auto, en, te, eng+tel, hi, ta, kn or installed pack)")
	flagSet.StringVar(&opts.completionFlag, "completion", "", "Print shell completion: bash, zsh, fish, or powershell")
	flagSet.BoolVar(&opts.imageFlag, "image", false, "Extract an image with layout-aware OCR")
	flagSet.BoolVar(&opts.pdfFlag, "pdf", false, "Extract a PDF while preserving its layout")
	flagSet.StringVar(&opts.layoutFlag, "layout", "auto", "Layout reconstruction: auto, plain, or exact")
	flagSet.BoolVar(&opts.screenFlag, "screen", false, "Select a screen region and copy its text")
	flagSet.BoolVar(&opts.richFlag, "rich", false, "Copy formatted HTML with a plain-text fallback")
	flagSet.BoolVar(&opts.searchableFlag, "make-searchable", false, "Add an invisible OCR text layer to a scanned PDF")
	flagSet.BoolVar(&opts.watchFlag, "watch", false, "Continuously OCR images copied to the clipboard")
	flagSet.BoolVar(&opts.clipboardFlag, "clipboard", false, "OCR the image currently on the clipboard")
	flagSet.BoolVar(&opts.autoFlag, "auto", false, "Automatically process the current clipboard content")
	flagSet.BoolVar(&opts.indexFlag, "index", false, "Build or incrementally update the local document index")
	flagSet.StringVar(&opts.searchFlag, "search", "", "Search the local document index")
	flagSet.StringVar(&opts.libraryFlag, "library", "", "Use a specific local document index file")
	flagSet.IntVar(&opts.limitFlag, "limit", searchindex.DefaultResultMax, "Maximum number of search results")
	flagSet.StringVar(&opts.schemaFlag, "schema", "", "Extract structured data: invoice, receipt, form, table or exam")
	flagSet.BoolVar(&opts.tablesFlag, "tables", false, "Extract detected tabular rows as structured data")
	flagSet.BoolVar(&opts.modelsFlag, "models", false, "List installed OCR model packs")
	flagSet.StringVar(&opts.modelInstallFlag, "model-install", "", "Install a verified OCR model pack directory")
	flagSet.StringVar(&opts.modelUseFlag, "model-use", "", "Activate an installed OCR model pack")
	flagSet.StringVar(&opts.modelRemoveFlag, "model-remove", "", "Remove an installed OCR model pack")
	flagSet.BoolVar(&opts.presetsFlag, "presets", false, "List saved workflow presets")
	flagSet.StringVar(&opts.presetSaveFlag, "preset-save", "", "Save the current processing options as a preset")
	flagSet.StringVar(&opts.presetRunFlag, "preset-run", "", "Run a saved preset on the provided input")
	flagSet.StringVar(&opts.presetDeleteFlag, "preset-delete", "", "Delete a saved workflow preset")
	flagSet.StringVar(&opts.watchFolderFlag, "watch-folder", "", "Process new or changed documents in a folder")
	flagSet.StringVar(&opts.outputDirFlag, "output-dir", "", "Destination directory for folder automation")
	flagSet.BoolVar(&opts.onceFlag, "once", false, "Run one folder automation pass and exit")
	flagSet.DurationVar(&opts.intervalFlag, "interval", 2*time.Second, "Folder watch scan interval")
	flagSet.BoolVar(&opts.summarizeFlag, "summarize", false, "Create a cited offline summary")
	flagSet.StringVar(&opts.askFlag, "ask", "", "Find cited evidence for a question")
	flagSet.StringVar(&opts.compareFlag, "compare", "", "Compare the input with another document")
	flagSet.IntVar(&opts.sentencesFlag, "sentences", 5, "Maximum summary sentences or evidence results")
	flagSet.BoolVar(&opts.sensitiveFlag, "sensitive", false, "Report common sensitive values without exposing them")
	flagSet.BoolVar(&opts.redactFlag, "redact", false, "Redact common sensitive values from extracted text")
	flagSet.StringVar(&opts.sensitiveTypesFlag, "sensitive-types", "all", "Sensitive types: card,email,ip,phone, or all")
	flagSet.StringVar(&opts.manifestFlag, "manifest", "", "Write a verifiable extraction manifest")
	flagSet.StringVar(&opts.verifyManifestFlag, "verify-manifest", "", "Verify inputs and output recorded in a manifest")
	flagSet.BoolVar(&opts.qualityFlag, "quality", false, "Report deterministic extraction and OCR quality")
	flagSet.Float64Var(&opts.minQualityFlag, "min-quality", 0, "Fail when the overall quality score is below 0-100")
	flagSet.BoolVar(&opts.stdinFlag, "stdin", false, "Read one document or text stream from standard input")
	flagSet.StringVar(&opts.stdinNameFlag, "stdin-name", "", "Filename hint for stdin, required for ZIP-based formats")
	flagSet.IntVar(&opts.jobsFlag, "jobs", 1, "Parallel workers for directory extraction (1-16)")
}

func (o *options) usesCapture() bool {
	return o.autoFlag || o.clipboardFlag || o.watchFlag || o.screenFlag
}

func (o *options) usesLibrary() bool {
	return o.indexFlag || o.searchFlag != ""
}

func (o *options) managesModels() bool {
	return o.modelsFlag || o.modelInstallFlag != "" || o.modelUseFlag != "" || o.modelRemoveFlag != ""
}

func (o *options) managesPresets() bool {
	return o.presetsFlag || o.presetSaveFlag != "" || o.presetRunFlag != "" || o.presetDeleteFlag != ""
}
