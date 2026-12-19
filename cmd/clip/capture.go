package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/upendra7470/clip/internal/application"
	"github.com/upendra7470/clip/internal/clipboard"
	"github.com/upendra7470/clip/internal/clipboardocr"
	clipoutput "github.com/upendra7470/clip/internal/output"
	"github.com/upendra7470/clip/internal/parser"
	"github.com/upendra7470/clip/internal/screencapture"
	"github.com/upendra7470/clip/parsers/ocr"
)

func (c *invocation) capture() int {
	if c.clipboardFlag {
		if len(c.inputArgs) != 0 {
			fmt.Fprintln(c.stderr, "Error: --clipboard does not accept a filename")
			return 1
		}
		ctx, cancel := context.WithTimeout(c.runContext, 5*time.Minute)
		defer cancel()
		event, err := clipboard.ReadImage(ctx)
		if err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		err = clipboardocr.RunOnce(ctx, event, clipboardocr.Config{
			Format: c.outputFormat,
			Rich:   c.richFlag,
			Stdout: c.stdoutFlag,
		}, func(ctx context.Context, path string) (string, error) {
			return ocr.RecognizeEnhancedLanguageLayout(ctx, path, c.smartFlag, c.enhanceFlag, c.layoutFlag, c.languageFlag)
		}, c.clipboardAdapter, c.stdout, c.stderr)
		if err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		return 0
	}
	if c.watchFlag {
		if len(c.inputArgs) != 0 {
			fmt.Fprintln(c.stderr, "Error: --watch does not accept a filename")
			return 1
		}
		ctx, cancel := signal.NotifyContext(c.runContext, os.Interrupt, syscall.SIGTERM)
		defer cancel()
		events, err := clipboard.WatchImages(ctx)
		if err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		statusWriter := c.stdout
		if c.stdoutFlag {
			statusWriter = c.stderr
		}
		fmt.Fprintln(statusWriter, "Watching the clipboard for images… Press Ctrl+C to stop.")
		err = clipboardocr.Run(ctx, events, clipboardocr.Config{
			Format: c.outputFormat,
			Rich:   c.richFlag,
			Stdout: c.stdoutFlag,
		}, func(ctx context.Context, path string) (string, error) {
			return ocr.RecognizeEnhancedLanguageLayout(ctx, path, c.smartFlag, c.enhanceFlag, c.layoutFlag, c.languageFlag)
		}, c.clipboardAdapter, c.stdout, c.stderr)
		if err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		fmt.Fprintln(statusWriter, "✓ Clipboard OCR stopped")
		return 0
	}
	if len(c.inputArgs) != 0 {
		fmt.Fprintln(c.stderr, "Error: --screen does not accept a filename")
		return 1
	}
	ctx, cancel := context.WithTimeout(c.runContext, 5*time.Minute)
	defer cancel()
	return runScreenCapture(ctx, c.app, c.clipboardAdapter, c.outputFormat, c.chunkSize, c.outputPath, c.stdoutFlag, c.richFlag,
		parser.Selection{Smart: c.smartFlag, Enhance: c.enhanceFlag, Language: c.languageFlag, Layout: c.layoutFlag}, c.stdout, c.stderr)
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
	writeOCRWarnings(stderr, "screen.png", result.Warnings)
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
		if err := writeNewOutput(ctx, outputPath, rendered); err != nil {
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
