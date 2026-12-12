package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/upendra7470/clip/internal/detect"
)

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
