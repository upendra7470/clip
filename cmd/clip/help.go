package main

import (
	"flag"
	"fmt"
	"io"
)

func showBriefUsage(w io.Writer) {
	fmt.Fprintln(w, usageLine)
	fmt.Fprintln(w, "Run clip --help for examples or clip --help-all for every option.")
}

func showHelp(w io.Writer) {
	fmt.Fprintln(w, "Clip extracts text from documents and scans and copies it to your clipboard.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, usageLine)
	fmt.Fprint(w, `       clip [options] --stdin
       clip --screen
       clip --review [options] <image | scanned PDF>

Place options before the input. A range selects pages, slides, rows or other
units depending on the file type. Use --inspect to list a document's units.

Examples
  clip report.pdf 2-5
  clip --enhance --stdout receipt.png
  clip --format markdown --output notes.md notes.docx
  clip --jobs 4 --recursive --format jsonl --stdout ./documents
  clip --stdout https://raw.githubusercontent.com/upendra7470/clip/main/CHANGELOG.md

Commands
  convert file.pdf to docx [--mode fast|balanced|layout] [--report]
  scan photo.png        Read an image
  inspect file.pdf      List document units
  index ./reports       Update the local search index
  search "due date"     Find indexed passages
  redact notes.pdf      Save notes.redacted.txt (text only)
  watch ./inbox         Write to a sibling inbox-processed folder
  doctor --fix          Prepare and verify bundled conversion
  update                Install the latest stable release
  rollback              Download the previous verified release

Common options
  --offline            Place first to block network access
  --cache              Keep local extraction results on disk
  --stream             Stream --stdout --format jsonl directory results
  --stdout             Print extracted text
  --output <file>      Write the result to a file
  --format <format>    text, markdown, json, jsonl or csv
  --screen             Extract text from a selected screen region
  --stdin-name <name>  Specify the file type with a name such as report.docx
                       when reading from --stdin
  --ocr-status         Check the bundled OCR engine
  --version            Show the installed version
  -h, --help           Show this guide
  doctor               Show executable, OCR, and conversion setup
  --convert-batch    Convert multiple files to one format
  --convert IN to OUT  Convert a file and save it
  --conversions        List supported input and output formats
  --help-all           List every option and its default where applicable
`)
}

func showAllOptions(w io.Writer, flags *flag.FlagSet) {
	fmt.Fprintln(w, usageLine)
	fmt.Fprintln(w, "\nOptions")
	fmt.Fprintln(w, "  --review                     Open a local scan review report (place first)")
	flags.VisitAll(func(f *flag.Flag) {
		valueName, description := flag.UnquoteUsage(f)
		label := "--" + f.Name
		if f.Name == "h" {
			label = "-h"
		}
		if valueName != "" {
			label += " <" + valueName + ">"
		}
		if f.DefValue != "" && f.DefValue != "false" {
			description += " (default " + f.DefValue + ")"
		}
		fmt.Fprintf(w, "  %-28s %s\n", label, description)
	})
}
