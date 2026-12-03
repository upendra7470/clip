// Package stdininput safely materializes bounded standard input for parsers.
package stdininput

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/upendra7470/clip/internal/security"
)

const sniffBytes = 512

type Input struct {
	Path    string
	Source  string
	cleanup func()
}

func (input Input) Cleanup() {
	if input.cleanup != nil {
		input.cleanup()
	}
}

func Materialize(reader io.Reader, name string) (Input, error) {
	if reader == nil {
		return Input{}, fmt.Errorf("stdin reader is unavailable")
	}
	name = strings.TrimSpace(name)
	if name != "" {
		if !safeName(name) {
			return Input{}, fmt.Errorf("--stdin-name must be a plain filename")
		}
		if !supportedExtension(strings.ToLower(filepath.Ext(name))) {
			return Input{}, fmt.Errorf("unsupported --stdin-name extension %q", filepath.Ext(name))
		}
	}

	directory, err := os.MkdirTemp("", "clip-stdin-*")
	if err != nil {
		return Input{}, fmt.Errorf("create private stdin workspace: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(directory) }
	temporaryPath := filepath.Join(directory, "input.tmp")
	// #nosec G304 -- the path is inside the private directory created immediately above.
	file, err := os.OpenFile(temporaryPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		cleanup()
		return Input{}, fmt.Errorf("create stdin input: %w", err)
	}
	written, copyErr := io.Copy(file, io.LimitReader(reader, security.MaxInputFileSize+1))
	closeErr := file.Close()
	if copyErr != nil {
		cleanup()
		return Input{}, fmt.Errorf("read stdin: %w", copyErr)
	}
	if closeErr != nil {
		cleanup()
		return Input{}, fmt.Errorf("close stdin input: %w", closeErr)
	}
	if written == 0 {
		cleanup()
		return Input{}, fmt.Errorf("stdin is empty")
	}
	if written > security.MaxInputFileSize {
		cleanup()
		return Input{}, fmt.Errorf("stdin exceeds %d bytes", security.MaxInputFileSize)
	}

	if name == "" {
		header, err := readHeader(temporaryPath)
		if err != nil {
			cleanup()
			return Input{}, err
		}
		extension, err := sniffExtension(header)
		if err != nil {
			cleanup()
			return Input{}, err
		}
		name = "stdin" + extension
	}
	path := filepath.Join(directory, name)
	if err := os.Rename(temporaryPath, path); err != nil {
		cleanup()
		return Input{}, fmt.Errorf("publish stdin input: %w", err)
	}
	return Input{Path: path, Source: "stdin:" + name, cleanup: cleanup}, nil
}

func safeName(name string) bool {
	if len(name) == 0 || len(name) > 128 || name != filepath.Base(name) || name == "." || name == ".." {
		return false
	}
	for _, character := range name {
		if (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z') || (character >= '0' && character <= '9') || character == '.' || character == '_' || character == '-' || character == ' ' {
			continue
		}
		return false
	}
	base := strings.ToUpper(strings.TrimSuffix(name, filepath.Ext(name)))
	if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" {
		return false
	}
	if len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '1' && base[3] <= '9' {
		return false
	}
	return true
}

func readHeader(path string) ([]byte, error) {
	// #nosec G304 -- path is the private temporary stdin file created by Materialize.
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("inspect stdin: %w", err)
	}
	defer file.Close()
	header := make([]byte, sniffBytes)
	count, err := file.Read(header)
	if err != nil && err != io.EOF {
		return nil, fmt.Errorf("inspect stdin: %w", err)
	}
	return header[:count], nil
}

func sniffExtension(header []byte) (string, error) {
	switch {
	case bytes.HasPrefix(header, []byte("%PDF")):
		return ".pdf", nil
	case bytes.HasPrefix(header, []byte{0x89, 'P', 'N', 'G'}):
		return ".png", nil
	case bytes.HasPrefix(header, []byte{0xff, 0xd8, 0xff}):
		return ".jpg", nil
	case bytes.HasPrefix(header, []byte("GIF8")):
		return ".gif", nil
	case bytes.HasPrefix(header, []byte{'I', 'I', 0x2a, 0x00}), bytes.HasPrefix(header, []byte{'M', 'M', 0x00, 0x2a}):
		return ".tiff", nil
	case len(header) >= 12 && bytes.Equal(header[:4], []byte("RIFF")) && bytes.Equal(header[8:12], []byte("WEBP")):
		return ".webp", nil
	case bytes.HasPrefix(header, []byte(`{\rtf`)):
		return ".rtf", nil
	case bytes.HasPrefix(header, []byte{'P', 'K', 0x03, 0x04}):
		return "", fmt.Errorf("ZIP-based stdin requires --stdin-name with .docx, .xlsx, .pptx, .odt, or .ods")
	}
	if validTextPrefix(header) {
		return ".txt", nil
	}
	return "", fmt.Errorf("could not detect stdin type; provide --stdin-name with a supported extension")
}

func validTextPrefix(header []byte) bool {
	if bytes.IndexByte(header, 0) >= 0 {
		return false
	}
	for trim := 0; trim <= 3 && trim <= len(header); trim++ {
		if utf8.Valid(header[:len(header)-trim]) {
			return true
		}
	}
	return false
}

func supportedExtension(extension string) bool {
	switch extension {
	case ".pdf", ".docx", ".ppt", ".pptx", ".odt", ".rtf", ".txt", ".md", ".markdown", ".csv", ".xlsx", ".ods", ".json", ".xml", ".html", ".htm", ".yaml", ".yml", ".png", ".jpg", ".jpeg", ".gif", ".bmp", ".tif", ".tiff", ".webp":
		return true
	default:
		return false
	}
}
