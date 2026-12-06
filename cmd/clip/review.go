package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/upendra7470/clip/internal/parser"
	"github.com/upendra7470/clip/internal/review"
)

func runReview(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("review", flag.ContinueOnError)
	flags.SetOutput(stderr)
	output := flags.String("output", "", "Save the report to a new .html file or template results to a new directory")
	templatePath := flags.String("template", "", "Apply a saved template to a batch of scans")
	noOpen := flags.Bool("no-open", false, "Write the report without opening it")
	batch := flags.Bool("batch", false, "Review supported files in a folder")
	enhance := flags.Bool("enhance", false, "Always use enhanced OCR")
	language := flags.String("lang", "auto", "OCR language from an installed model pack")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: clip --review [--output report.html] [--no-open] [--enhance] [--lang language] [--batch] <image | scanned PDF | folder>")
		fmt.Fprintln(flags.Output(), "       clip --review --batch --template template.json --output new-directory [--no-open] <folder>")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 1 {
		flags.Usage()
		return 2
	}
	if err := validateOCRLanguage(*language); err != nil {
		fmt.Fprintln(stderr, "Clip review:", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	selection := parser.Selection{Enhance: *enhance, Language: *language, Layout: "exact"}
	if *templatePath != "" {
		if !*batch || *output == "" {
			fmt.Fprintln(stderr, "Clip review: --template requires --batch and --output <new-directory>")
			return 2
		}
		result, err := review.ApplyFolder(ctx, flags.Arg(0), *output, *templatePath, selection)
		if err != nil {
			fmt.Fprintln(stderr, "Clip review:", err)
			return 1
		}
		fmt.Fprintln(stdout, result.Directory)
		fmt.Fprintf(stderr, "%d records accepted, %d exceptions.\n", result.Accepted, result.Exceptions)
		if !*noOpen && len(result.Reports) > 0 {
			openReviewReport(result.Reports[0], stderr)
		}
		return 0
	}
	report, err := review.Write(ctx, flags.Arg(0), *output, selection, *batch)
	if err != nil {
		fmt.Fprintln(stderr, "Clip review:", err)
		return 1
	}
	fmt.Fprintln(stdout, report)
	if !*noOpen {
		openReviewReport(report, stderr)
	}
	return 0
}

func openReviewReport(path string, stderr io.Writer) {
	if err := openReview(path); err != nil {
		fmt.Fprintf(stderr, "Could not open the review report. Open %q in a browser.\n", path)
	}
}
