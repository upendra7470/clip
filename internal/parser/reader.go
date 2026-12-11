package parser

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/upendra7470/clip/internal/security"
)

// ParseReader sends bounded reader input through the format's file parser.
func ParseReader(reader io.Reader, extension string, parse func(string) (*DocumentUnit, error)) (*DocumentUnit, error) {
	data, err := security.ReadAllBounded(reader, MaxFileSize)
	if err != nil {
		return nil, err
	}
	file, err := os.CreateTemp("", "clip-reader-*"+extension)
	if err != nil {
		return nil, err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if _, err := file.Write(data); err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	unit, err := parse(file.Name())
	if err != nil {
		return nil, err
	}
	delete(unit.Meta, "path")
	return unit, nil
}

// ParseDirectoryWith parses matching regular files in lexical path order.
func ParseDirectoryWith(root string, parse func(string) (*DocumentUnit, error), extensions ...string) ([]*DocumentUnit, error) {
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("expected directory: %s", root)
	}
	var units []*DocumentUnit
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if !slices.Contains(extensions, ext) {
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("non-regular input: %s", path)
		}
		unit, err := parse(path)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		units = append(units, unit)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return units, nil
}
