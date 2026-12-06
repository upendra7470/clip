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
	output := flags.String("output", "", "Save the report to a new .html file")
	noOpen := flags.Bool("no-open", false, "Write the report without opening it")
	batch := flags.Bool("batch", false, "Review supported files in a folder")
	enhance := flags.Bool("enhance", false, "Always use enhanced OCR")
	language := flags.String("lang", "auto", "OCR language from an installed model pack")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: clip --review [--output report.html] [--no-open] [--enhance] [--lang language] [--batch] <image | scanned PDF | folder>")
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
	report, err := review.Write(ctx, flags.Arg(0), *output, parser.Selection{
		Enhance: *enhance, Language: *language, Layout: "exact",
	}, *batch)
	if err != nil {
		fmt.Fprintln(stderr, "Clip review:", err)
		return 1
	}
	fmt.Fprintln(stdout, report)
	if !*noOpen {
		if err := openReview(report); err != nil {
			fmt.Fprintln(stderr, "Could not open the review report. Open the printed path in a browser.")
		}
	}
	return 0
}
