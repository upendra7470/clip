package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/upendra7470/clip/internal/application"
	"github.com/upendra7470/clip/internal/autoinput"
	"github.com/upendra7470/clip/internal/clipboard"
	"github.com/upendra7470/clip/internal/clipboardocr"
	clipoutput "github.com/upendra7470/clip/internal/output"
	"github.com/upendra7470/clip/internal/parser"
	"github.com/upendra7470/clip/internal/resolver"
	"github.com/upendra7470/clip/internal/security"
	"github.com/upendra7470/clip/internal/stdininput"
	"github.com/upendra7470/clip/parsers/ocr"
)

func (c *invocation) process() int {
	var err error
	c.reg, err = newParserRegistry()
	if err != nil {
		fmt.Fprintf(c.stderr, "Failed to %v\n", err)
		return 1
	}
	c.fileResolver = resolver.New()
	c.clipboardAdapter = &realClipboard{}
	c.app = application.New(c.reg, c.clipboardAdapter)
	if c.cache && ocr.ExternalLanguage(c.languageFlag) != "" {
		fmt.Fprintln(c.stderr, "Disable --cache when using external OCR data.")
		return 1
	}
	if c.cache {
		if c.redactFlag || c.sensitiveFlag || c.stdinFlag || c.autoFlag || c.screenFlag || c.watchFolderFlag != "" {
			fmt.Fprintln(c.stderr, "Use --cache only with ordinary local files.")
			return 1
		}
		if err := c.app.EnableCache(version); err != nil {
			fmt.Fprintln(c.stderr, "Cannot enable extraction cache:", err)
			return 1
		}
	}
	if c.stream {
		if !c.stdoutFlag || c.outputPath != "" || c.manifestFlag != "" || c.qualityFlag || c.redactFlag || c.sensitiveFlag ||
			c.intelligenceCommands > 0 || c.schemaValue != "" || c.usesLibrary() || c.watchFolderFlag != "" ||
			c.usesCapture() || c.inspectFlag || c.listFlag || c.searchableFlag || c.stdinFlag || c.richFlag {
			fmt.Fprintln(c.stderr, "Use --stream --stdout without analysis or other output flags.")
			return 1
		}
		if c.outputFormat != clipoutput.Text && c.outputFormat != clipoutput.JSONL {
			fmt.Fprintln(c.stderr, "Stream a plain .txt file or use --format jsonl with a directory.")
			return 1
		}
	}
	c.inputArgs = c.flagSet.Args()
	c.remoteSource = ""
	if c.stdinFlag {
		input, stdinErr := stdininput.Materialize(c.stdin, c.stdinNameFlag)
		if stdinErr != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", stdinErr)
			return 1
		}
		defer input.Cleanup()
		c.inputArgs = []string{input.Path}
		c.remoteSource = input.Source
	}
	if c.watchFolderFlag != "" {
		return c.watchFolder()
	}
	if c.usesLibrary() {
		return c.library()
	}
	if c.autoFlag {
		if len(c.inputArgs) != 0 {
			fmt.Fprintln(c.stderr, "Error: --auto reads from the clipboard and does not accept a filename")
			return 1
		}
		ctx, cancel := context.WithTimeout(c.runContext, 5*time.Minute)
		defer cancel()
		snapshot, err := readClipboardSnapshot(ctx)
		if err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		if snapshot.Sensitive {
			fmt.Fprintln(c.stderr, "Error: refusing to process sensitive clipboard content")
			return 1
		}
		selection := parser.Selection{Smart: c.smartFlag, Enhance: c.enhanceFlag, Language: c.languageFlag, Layout: c.layoutFlag}
		if len(snapshot.Image) > 0 {
			text, err := clipboardocr.RecognizeOnce(ctx, clipboard.ImageEvent{Bytes: snapshot.Image}, func(ctx context.Context, path string) (string, error) {
				return ocr.RecognizeEnhancedLanguageLayout(ctx, path, selection.Smart, selection.Enhance, selection.Layout, selection.Language)
			})
			if err != nil {
				fmt.Fprintf(c.stderr, "Error: %v\n", err)
				return 1
			}
			documents := []clipoutput.Document{{Source: "clipboard.png", Type: "png", Text: text}}
			destination, err := deliverDocuments(c.runContext, documents, c.outputFormat, c.chunkSize, c.outputPath, c.stdoutFlag, c.richFlag, c.clipboardAdapter, c.stdout)
			if err != nil {
				fmt.Fprintf(c.stderr, "Error: %v\n", err)
				return 1
			}
			statusWriter := c.stdout
			if c.stdoutFlag {
				statusWriter = c.stderr
			}
			fmt.Fprintf(statusWriter, "✓ Auto-detected clipboard image: recognized %d words → %s\n", len(strings.Fields(text)), destination)
			return 0
		}
		if len(snapshot.Text) > security.MaxInputFileSize {
			fmt.Fprintf(c.stderr, "Error: clipboard text exceeds %d bytes\n", security.MaxInputFileSize)
			return 1
		}

		input, err := autoinput.Classify(snapshot.Text)
		if err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		switch input.Kind {
		case autoinput.Path:
			c.inputArgs = []string{input.Value}
		case autoinput.URL:
			if c.offline {
				fmt.Fprintln(c.stderr, "Offline mode blocks clipboard URLs.")
				return 1
			}
			download, err := fetchRemoteInput(ctx, input.Value)
			if err != nil {
				fmt.Fprintf(c.stderr, "Error: %v\n", err)
				return 1
			}
			defer download.Cleanup()
			c.inputArgs = []string{download.Path}
			c.remoteSource = download.Source
		case autoinput.Text:
			documents := []clipoutput.Document{{Source: "clipboard.txt", Type: "txt", Text: input.Value}}
			destination, err := deliverDocuments(c.runContext, documents, c.outputFormat, c.chunkSize, c.outputPath, c.stdoutFlag, c.richFlag, c.clipboardAdapter, c.stdout)
			if err != nil {
				fmt.Fprintf(c.stderr, "Error: %v\n", err)
				return 1
			}
			statusWriter := c.stdout
			if c.stdoutFlag {
				statusWriter = c.stderr
			}
			fmt.Fprintf(statusWriter, "✓ Auto-detected clipboard text: %d characters → %s\n", len([]rune(input.Value)), destination)
			return 0
		}
	}
	if c.clipboardFlag || c.watchFlag || c.screenFlag {
		return c.capture()
	}
	return c.document()
}
