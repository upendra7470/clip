package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/upendra7470/clip/internal/automation"
	clipoutput "github.com/upendra7470/clip/internal/output"
	"github.com/upendra7470/clip/internal/parser"
	"github.com/upendra7470/clip/internal/structured"
)

func (c *invocation) watchFolder() int {
	if len(c.inputArgs) != 0 {
		fmt.Fprintln(c.stderr, "Error: --watch-folder does not accept a separate document input")
		return 1
	}
	root, err := filepath.Abs(c.watchFolderFlag)
	if err != nil {
		fmt.Fprintf(c.stderr, "Error: resolve watched folder: %v\n", err)
		return 1
	}
	outputDirectory, err := filepath.Abs(c.outputDirFlag)
	if err != nil {
		fmt.Fprintf(c.stderr, "Error: resolve automation output: %v\n", err)
		return 1
	}
	if pathWithin(root, outputDirectory) {
		fmt.Fprintln(c.stderr, "Error: --output-dir must be outside the watched folder")
		return 1
	}
	if err := os.MkdirAll(outputDirectory, 0700); err != nil {
		fmt.Fprintf(c.stderr, "Error: create automation output directory: %v\n", err)
		return 1
	}
	ctx, cancel := signal.NotifyContext(c.runContext, os.Interrupt, syscall.SIGTERM)
	defer cancel()
	journalPath := filepath.Join(outputDirectory, ".clip-journal.json")
	selection := parser.Selection{Smart: c.smartFlag, Enhance: c.enhanceFlag, Language: c.languageFlag, Layout: c.layoutFlag}
	runPass := func() error {
		paths, err := automationFiles(root)
		if err != nil {
			return err
		}
		stats, err := automation.ProcessBatch(ctx, journalPath, paths, func(ctx context.Context, path string) error {
			result, err := c.app.ExtractText(ctx, path, nil, selection)
			if err != nil {
				return err
			}
			documents := []clipoutput.Document{{Source: path, Type: strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), "."), Text: result.Text}}
			var rendered string
			if c.schemaValue != "" {
				payload, err := structured.Extract(c.schemaValue, documents)
				if err != nil {
					return err
				}
				rendered, err = structured.Render(payload, string(c.outputFormat))
				if err != nil {
					return err
				}
			} else {
				rendered, err = clipoutput.Render(documents, c.outputFormat, c.chunkSize)
				if err != nil {
					return err
				}
			}
			destination, err := automationDestination(root, outputDirectory, path, string(c.outputFormat), c.schemaValue)
			if err != nil {
				return err
			}
			if err := writePrivateAtomic(destination, []byte(rendered)); err != nil {
				return err
			}
			fmt.Fprintf(c.stdout, "✓ Automated %s → %s\n", path, destination)
			return nil
		})
		if err != nil {
			return err
		}
		fmt.Fprintf(c.stdout, "✓ Folder pass: %d processed, %d unchanged, %d removed\n", stats.Processed, stats.Skipped, stats.Removed)
		return nil
	}
	if err := runPass(); err != nil {
		fmt.Fprintf(c.stderr, "Error: %v\n", err)
		return 1
	}
	if c.onceFlag {
		return 0
	}
	fmt.Fprintf(c.stdout, "Watching %s every %s… Press Ctrl+C to stop.\n", root, c.intervalFlag.String())
	ticker := time.NewTicker(c.intervalFlag)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			fmt.Fprintln(c.stdout, "✓ Folder automation stopped")
			return 0
		case <-ticker.C:
			if err := runPass(); err != nil {
				fmt.Fprintf(c.stderr, "Folder automation warning: %v\n", err)
			}
		}
	}
}
