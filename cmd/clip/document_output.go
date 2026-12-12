package main

import (
	"context"
	"fmt"
	"io"

	clipoutput "github.com/upendra7470/clip/internal/output"
	"github.com/upendra7470/clip/internal/provenance"
)

func writeExtractionManifest(path string, documents []clipoutput.Document, rendered, destination string, options map[string]string) error {
	if path == "" {
		return nil
	}
	paths := make([]string, 0, len(documents))
	for _, document := range documents {
		paths = append(paths, document.Source)
	}
	manifest, err := provenance.Create(paths, rendered, destination, version, options)
	if err != nil {
		return err
	}
	return provenance.Write(path, manifest)
}

func manifestOptions(format clipoutput.Format, layout, language, mode string, smart, enhance, redact bool) map[string]string {
	return map[string]string{
		"enhance":  fmt.Sprint(enhance),
		"format":   string(format),
		"language": language,
		"layout":   layout,
		"mode":     mode,
		"redact":   fmt.Sprint(redact),
		"smart":    fmt.Sprint(smart),
	}
}

func deliverDocuments(
	ctx context.Context,
	documents []clipoutput.Document,
	format clipoutput.Format,
	chunkSize int,
	outputPath string,
	stdoutFlag, rich bool,
	clipboardAdapter *realClipboard,
	stdout io.Writer,
) (string, error) {
	rendered, err := clipoutput.Render(documents, format, chunkSize)
	if err != nil {
		return "", err
	}
	if outputPath != "" {
		if err := writeNewOutput(ctx, outputPath, rendered); err != nil {
			return "", fmt.Errorf("write output: %w", err)
		}
		return outputPath, nil
	}
	if stdoutFlag {
		fmt.Fprintln(stdout, rendered)
		return "stdout", nil
	}
	if rich {
		richHTML, err := clipoutput.RenderHTML(documents)
		if err != nil {
			return "", err
		}
		if err := clipboardAdapter.CopyRich(rendered, richHTML); err != nil {
			return "", fmt.Errorf("failed to copy rich text: %w", err)
		}
		return "clipboard", nil
	}
	if err := clipboardAdapter.Copy(rendered); err != nil {
		return "", fmt.Errorf("failed to copy to clipboard: %w", err)
	}
	return "clipboard", nil
}

func deliverRaw(ctx context.Context, rendered, outputPath string, stdoutFlag bool, clipboardAdapter *realClipboard, stdout io.Writer) (string, error) {
	if outputPath != "" {
		if err := writeNewOutput(ctx, outputPath, rendered); err != nil {
			return "", fmt.Errorf("write output: %w", err)
		}
		return outputPath, nil
	}
	if stdoutFlag {
		fmt.Fprintln(stdout, rendered)
		return "stdout", nil
	}
	if err := clipboardAdapter.Copy(rendered); err != nil {
		return "", fmt.Errorf("failed to copy to clipboard: %w", err)
	}
	return "clipboard", nil
}
