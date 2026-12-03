// Package provenance creates and verifies extraction receipts.
package provenance

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	Version         = "3.2"
	maxManifestSize = 1 << 20
)

type Input struct {
	Path        string `json:"path"`
	Bytes       int64  `json:"bytes"`
	ModifiedUTC string `json:"modified_utc"`
	SHA256      string `json:"sha256"`
}

type Output struct {
	Destination string `json:"destination"`
	Bytes       int    `json:"bytes"`
	SHA256      string `json:"sha256"`
}

type Manifest struct {
	SchemaVersion string            `json:"schema_version"`
	ClipVersion   string            `json:"clip_version"`
	CreatedUTC    string            `json:"created_utc"`
	Options       map[string]string `json:"options,omitempty"`
	Inputs        []Input           `json:"inputs"`
	Output        Output            `json:"output"`
}

type Verification struct {
	Valid    bool     `json:"valid"`
	Checked  int      `json:"checked"`
	Problems []string `json:"problems,omitempty"`
}

func Create(paths []string, rendered, destination, clipVersion string, options map[string]string) (Manifest, error) {
	if len(paths) == 0 {
		return Manifest{}, fmt.Errorf("manifest requires at least one input")
	}
	unique := make(map[string]bool)
	inputs := make([]Input, 0, len(paths))
	for _, path := range paths {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return Manifest{}, fmt.Errorf("resolve manifest input: %w", err)
		}
		absolute = filepath.Clean(absolute)
		if unique[absolute] {
			continue
		}
		unique[absolute] = true
		info, digest, err := hashFile(absolute)
		if err != nil {
			return Manifest{}, fmt.Errorf("hash manifest input %s: %w", absolute, err)
		}
		inputs = append(inputs, Input{Path: absolute, Bytes: info.Size(), ModifiedUTC: info.ModTime().UTC().Format(time.RFC3339Nano), SHA256: digest})
	}
	sort.Slice(inputs, func(i, j int) bool { return inputs[i].Path < inputs[j].Path })
	if destination != "clipboard" && destination != "stdout" {
		absoluteDestination, err := filepath.Abs(destination)
		if err != nil {
			return Manifest{}, fmt.Errorf("resolve output destination: %w", err)
		}
		destination = filepath.Clean(absoluteDestination)
	}
	outputDigest := sha256.Sum256([]byte(rendered))
	return Manifest{
		SchemaVersion: Version,
		ClipVersion:   clipVersion,
		CreatedUTC:    time.Now().UTC().Format(time.RFC3339Nano),
		Options:       cloneOptions(options),
		Inputs:        inputs,
		Output:        Output{Destination: destination, Bytes: len([]byte(rendered)), SHA256: hex.EncodeToString(outputDigest[:])},
	}, nil
}

func Write(path string, manifest Manifest) error {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve manifest path: %w", err)
	}
	for _, input := range manifest.Inputs {
		if samePath(absolute, input.Path) {
			return fmt.Errorf("manifest path cannot overwrite an input: %s", input.Path)
		}
	}
	if manifest.Output.Destination != "clipboard" && manifest.Output.Destination != "stdout" && samePath(absolute, manifest.Output.Destination) {
		return fmt.Errorf("manifest path cannot overwrite extracted output")
	}
	encoded, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("encode manifest: %w", err)
	}
	if len(encoded) > maxManifestSize {
		return fmt.Errorf("manifest exceeds %d bytes", maxManifestSize)
	}
	if err := os.MkdirAll(filepath.Dir(absolute), 0700); err != nil {
		return fmt.Errorf("create manifest directory: %w", err)
	}
	temporary, err := os.CreateTemp(filepath.Dir(absolute), ".clip-manifest-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary manifest: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0600); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(encoded); err != nil {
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
	if err := os.Rename(temporaryPath, absolute); err != nil {
		return fmt.Errorf("publish manifest: %w", err)
	}
	return nil
}

func Verify(path string) (Verification, error) {
	// #nosec G304 -- verification intentionally opens the manifest explicitly selected by the user.
	file, err := os.Open(path)
	if err != nil {
		return Verification{}, fmt.Errorf("open manifest: %w", err)
	}
	defer file.Close()
	limited := io.LimitReader(file, maxManifestSize+1)
	encoded, err := io.ReadAll(limited)
	if err != nil {
		return Verification{}, fmt.Errorf("read manifest: %w", err)
	}
	if len(encoded) > maxManifestSize {
		return Verification{}, fmt.Errorf("manifest exceeds %d bytes", maxManifestSize)
	}
	var manifest Manifest
	decoder := json.NewDecoder(strings.NewReader(string(encoded)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return Verification{}, fmt.Errorf("decode manifest: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return Verification{}, fmt.Errorf("decode manifest: trailing content")
	}
	if manifest.SchemaVersion != Version || len(manifest.Inputs) == 0 || !validDigest(manifest.Output.SHA256) || manifest.Output.Bytes < 0 {
		return Verification{}, fmt.Errorf("unsupported or incomplete manifest schema")
	}
	if manifest.Output.Destination != "clipboard" && manifest.Output.Destination != "stdout" && !filepath.IsAbs(manifest.Output.Destination) {
		return Verification{}, fmt.Errorf("manifest output path must be absolute")
	}
	for _, input := range manifest.Inputs {
		if !filepath.IsAbs(input.Path) || input.Bytes < 0 || !validDigest(input.SHA256) {
			return Verification{}, fmt.Errorf("manifest contains an invalid input record")
		}
	}
	result := Verification{Valid: true, Problems: []string{}}
	for _, input := range manifest.Inputs {
		result.Checked++
		info, digest, err := hashFile(input.Path)
		if err != nil {
			result.Problems = append(result.Problems, fmt.Sprintf("input unavailable: %s", input.Path))
			continue
		}
		if info.Size() != input.Bytes || digest != input.SHA256 {
			result.Problems = append(result.Problems, fmt.Sprintf("input changed: %s", input.Path))
		}
	}
	if destination := manifest.Output.Destination; destination != "clipboard" && destination != "stdout" {
		result.Checked++
		info, digest, err := hashFile(destination)
		if err != nil {
			result.Problems = append(result.Problems, fmt.Sprintf("output unavailable: %s", destination))
		} else if info.Size() != int64(manifest.Output.Bytes) || digest != manifest.Output.SHA256 {
			result.Problems = append(result.Problems, fmt.Sprintf("output changed: %s", destination))
		}
	}
	result.Valid = len(result.Problems) == 0
	return result, nil
}

func hashFile(path string) (os.FileInfo, string, error) {
	// #nosec G304 -- extraction and verification intentionally hash user-selected local files.
	file, err := os.Open(path)
	if err != nil {
		return nil, "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, "", err
	}
	if !info.Mode().IsRegular() {
		return nil, "", fmt.Errorf("not a regular file")
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return nil, "", err
	}
	return info, hex.EncodeToString(hash.Sum(nil)), nil
}

func samePath(left, right string) bool {
	leftAbsolute, leftErr := filepath.Abs(left)
	rightAbsolute, rightErr := filepath.Abs(right)
	return leftErr == nil && rightErr == nil && filepath.Clean(leftAbsolute) == filepath.Clean(rightAbsolute)
}

func cloneOptions(options map[string]string) map[string]string {
	result := make(map[string]string, len(options))
	for key, value := range options {
		result[key] = value
	}
	return result
}

func validDigest(value string) bool {
	if len(value) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}
