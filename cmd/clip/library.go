package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/upendra7470/clip/internal/parser"
	"github.com/upendra7470/clip/internal/searchindex"
)

func (c *invocation) library() int {
	var err error
	libraryPath := c.libraryFlag
	if libraryPath == "" {
		libraryPath, err = searchindex.DefaultPath()
		if err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
	}
	if c.indexFlag {
		if len(c.inputArgs) != 1 {
			fmt.Fprintln(c.stderr, "Error: --index requires exactly one directory")
			return 1
		}
		root, err := filepath.Abs(c.inputArgs[0])
		if err != nil {
			fmt.Fprintf(c.stderr, "Error: resolve index directory: %v\n", err)
			return 1
		}
		info, err := os.Stat(root)
		if err != nil || !info.IsDir() {
			fmt.Fprintf(c.stderr, "Error: --index requires an accessible directory: %s\n", root)
			return 1
		}
		paths, err := batchFiles(root, true)
		if err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		ctx, cancel := context.WithTimeout(c.runContext, 30*time.Minute)
		defer cancel()
		selection := parser.Selection{Smart: c.smartFlag, Enhance: c.enhanceFlag, Language: c.languageFlag, Layout: c.layoutFlag}
		stats, err := searchindex.Update(ctx, libraryPath, root, paths, func(ctx context.Context, path string) (searchindex.Extracted, error) {
			result, err := c.app.ExtractText(ctx, path, nil, selection)
			return searchindex.Extracted{Type: strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), "."), Text: result.Text}, err
		})
		if err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		fmt.Fprintf(c.stdout, "✓ Local index updated: %d extracted, %d unchanged, %d removed → %s\n", stats.Indexed, stats.Reused, stats.Removed, libraryPath)
		return 0
	}
	if len(c.inputArgs) != 0 {
		fmt.Fprintln(c.stderr, "Error: --search does not accept a filename")
		return 1
	}
	index, err := searchindex.Load(libraryPath)
	if err != nil {
		fmt.Fprintf(c.stderr, "Error: load local index: %v\n", err)
		return 1
	}
	results, err := searchindex.Search(index, c.searchFlag, c.limitFlag)
	if err != nil {
		fmt.Fprintf(c.stderr, "Error: %v\n", err)
		return 1
	}
	rendered, err := searchindex.Render(results, string(c.outputFormat))
	if err != nil {
		fmt.Fprintf(c.stderr, "Error: %v\n", err)
		return 1
	}
	if c.outputPath != "" {
		if err := writeNewOutput(c.runContext, c.outputPath, rendered); err != nil {
			fmt.Fprintf(c.stderr, "Error: write search results: %v\n", err)
			return 1
		}
		fmt.Fprintf(c.stdout, "✓ Found %d result(s) → %s\n", len(results), c.outputPath)
	} else {
		fmt.Fprintln(c.stdout, rendered)
		fmt.Fprintf(c.stderr, "✓ Found %d result(s) in %s\n", len(results), libraryPath)
	}
	return 0
}
