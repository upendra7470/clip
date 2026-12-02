// Package modelpacks securely installs and selects optional OCR recognition
// model packs without weakening Clip's bundled default model.
package modelpacks

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	manifestName = "manifest.json"
	maxManifest  = 64 * 1024
	maxModel     = 256 * 1024 * 1024
)

var safeName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

type Asset struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
}

type Manifest struct {
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Description string   `json:"description,omitempty"`
	Scripts     []string `json:"scripts"`
	Languages   []string `json:"languages"`
	Detection   Asset    `json:"detection_model"`
	Recognition Asset    `json:"recognition_model"`
}

type Pack struct {
	Manifest Manifest `json:"manifest"`
	Active   bool     `json:"active"`
	BuiltIn  bool     `json:"built_in"`
}

type Paths struct {
	DetectionModel   string
	RecognitionModel string
	Pack             string
}

type Manager struct {
	Root string
}

func DefaultManager() (Manager, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return Manager{}, fmt.Errorf("find user cache directory: %w", err)
	}
	return Manager{Root: filepath.Join(cache, "clip", "model-packs")}, nil
}

func (manager Manager) Install(ctx context.Context, source string) (Manifest, error) {
	manifest, err := readManifest(filepath.Join(source, manifestName))
	if err != nil {
		return Manifest{}, err
	}
	if err := validateManifest(manifest); err != nil {
		return Manifest{}, err
	}
	if err := os.MkdirAll(manager.packsRoot(), 0700); err != nil {
		return Manifest{}, fmt.Errorf("create model pack directory: %w", err)
	}
	target := filepath.Join(manager.packsRoot(), manifest.Name)
	if _, err := os.Stat(target); err == nil {
		return Manifest{}, fmt.Errorf("model pack %q is already installed", manifest.Name)
	} else if !errors.Is(err, os.ErrNotExist) {
		return Manifest{}, fmt.Errorf("inspect model pack destination: %w", err)
	}
	temporary, err := os.MkdirTemp(manager.packsRoot(), ".install-*")
	if err != nil {
		return Manifest{}, fmt.Errorf("create model pack staging directory: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(temporary) }
	defer cleanup()
	for _, asset := range []Asset{manifest.Detection, manifest.Recognition} {
		select {
		case <-ctx.Done():
			return Manifest{}, ctx.Err()
		default:
		}
		if err := verifyAndCopy(filepath.Join(source, asset.File), filepath.Join(temporary, asset.File), asset.SHA256); err != nil {
			return Manifest{}, err
		}
	}
	manifestData, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return Manifest{}, err
	}
	if err := os.WriteFile(filepath.Join(temporary, manifestName), manifestData, 0600); err != nil {
		return Manifest{}, fmt.Errorf("write installed model manifest: %w", err)
	}
	if err := os.Rename(temporary, target); err != nil {
		return Manifest{}, fmt.Errorf("publish model pack: %w", err)
	}
	return manifest, nil
}

func (manager Manager) List() ([]Pack, error) {
	active, _ := manager.active()
	packs := []Pack{{
		Manifest: Manifest{Name: "builtin-latin", Version: "embedded", Description: "Bundled printed Latin-script OCR", Scripts: []string{"Latin"}, Languages: []string{"auto", "latin", "en", "eng", "fr", "de", "es", "it", "pt", "nl"}},
		BuiltIn:  true, Active: active == "" || active == "builtin-latin",
	}}
	entries, err := os.ReadDir(manager.packsRoot())
	if errors.Is(err, os.ErrNotExist) {
		return packs, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list model packs: %w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		manifest, err := readManifest(filepath.Join(manager.packsRoot(), entry.Name(), manifestName))
		if err != nil {
			return nil, fmt.Errorf("read installed pack %s: %w", entry.Name(), err)
		}
		packs = append(packs, Pack{Manifest: manifest, Active: active == manifest.Name})
	}
	sort.Slice(packs, func(i, j int) bool { return packs[i].Manifest.Name < packs[j].Manifest.Name })
	return packs, nil
}

func (manager Manager) Activate(name string) error {
	if name != "builtin-latin" && !safeName.MatchString(name) {
		return fmt.Errorf("invalid model pack name %q", name)
	}
	if name != "builtin-latin" {
		if _, err := readManifest(filepath.Join(manager.packsRoot(), name, manifestName)); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("model pack %q is not installed", name)
			}
			return err
		}
	}
	if err := os.MkdirAll(manager.Root, 0700); err != nil {
		return fmt.Errorf("create model pack state directory: %w", err)
	}
	data, _ := json.Marshal(struct {
		Active string `json:"active"`
	}{Active: name})
	if err := os.WriteFile(manager.statePath(), data, 0600); err != nil {
		return fmt.Errorf("activate model pack: %w", err)
	}
	return nil
}

func (manager Manager) Remove(name string) error {
	if name == "builtin-latin" {
		return fmt.Errorf("the built-in model pack cannot be removed")
	}
	if !safeName.MatchString(name) {
		return fmt.Errorf("invalid model pack name %q", name)
	}
	manifest, err := readManifest(filepath.Join(manager.packsRoot(), name, manifestName))
	if err != nil {
		return fmt.Errorf("model pack %q is not installed", name)
	}
	if manifest.Name != name {
		return fmt.Errorf("model pack directory does not match its manifest")
	}
	active, _ := manager.active()
	if active == name {
		if err := manager.Activate("builtin-latin"); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(filepath.Join(manager.packsRoot(), name)); err != nil {
		return fmt.Errorf("remove model pack: %w", err)
	}
	return nil
}

func (manager Manager) Resolve(language, builtinDetection, builtinRecognition string) (Paths, error) {
	requested := strings.ToLower(strings.TrimSpace(language))
	if requested == "" {
		requested = "auto"
	}
	packs, err := manager.List()
	if err != nil {
		return Paths{}, err
	}
	selected := ""
	if requested == "auto" {
		for _, pack := range packs {
			if pack.Active {
				selected = pack.Manifest.Name
				break
			}
		}
	} else {
		for _, pack := range packs {
			for _, supported := range pack.Manifest.Languages {
				if strings.EqualFold(requested, supported) {
					selected = pack.Manifest.Name
					break
				}
			}
			if selected != "" {
				break
			}
		}
	}
	if selected == "" {
		return Paths{}, fmt.Errorf("no installed OCR model pack supports language %q", language)
	}
	if selected == "builtin-latin" {
		return Paths{DetectionModel: builtinDetection, RecognitionModel: builtinRecognition, Pack: selected}, nil
	}
	manifest, err := readManifest(filepath.Join(manager.packsRoot(), selected, manifestName))
	if err != nil {
		return Paths{}, err
	}
	base := filepath.Join(manager.packsRoot(), selected)
	return Paths{DetectionModel: filepath.Join(base, manifest.Detection.File), RecognitionModel: filepath.Join(base, manifest.Recognition.File), Pack: selected}, nil
}

func (manager Manager) Supports(language string) bool {
	_, err := manager.Resolve(language, "builtin-detection", "builtin-recognition")
	return err == nil
}

func (manager Manager) packsRoot() string { return filepath.Join(manager.Root, "packs") }
func (manager Manager) statePath() string { return filepath.Join(manager.Root, "active.json") }

func (manager Manager) active() (string, error) {
	data, err := os.ReadFile(manager.statePath()) // #nosec G304 -- manager root is user configuration.
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var state struct {
		Active string `json:"active"`
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return "", fmt.Errorf("decode active model pack: %w", err)
	}
	return state.Active, nil
}

func readManifest(path string) (Manifest, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return Manifest{}, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() <= 0 || info.Size() > maxManifest {
		return Manifest{}, fmt.Errorf("model pack manifest must be a regular file no larger than %d bytes", maxManifest)
	}
	file, err := os.Open(path) // #nosec G304 -- source directory is explicitly selected by the user.
	if err != nil {
		return Manifest{}, err
	}
	defer file.Close()
	decoder := json.NewDecoder(io.LimitReader(file, maxManifest+1))
	decoder.DisallowUnknownFields()
	var manifest Manifest
	if err := decoder.Decode(&manifest); err != nil {
		return Manifest{}, fmt.Errorf("decode model pack manifest: %w", err)
	}
	if err := validateManifest(manifest); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

func validateManifest(manifest Manifest) error {
	if !safeName.MatchString(manifest.Name) {
		return fmt.Errorf("model pack name must use lowercase letters, numbers, dots, dashes, or underscores")
	}
	if strings.TrimSpace(manifest.Version) == "" {
		return fmt.Errorf("model pack version is required")
	}
	if len(manifest.Scripts) == 0 || len(manifest.Languages) == 0 {
		return fmt.Errorf("model pack scripts and languages are required")
	}
	for _, asset := range []Asset{manifest.Detection, manifest.Recognition} {
		if filepath.Base(asset.File) != asset.File || !safeName.MatchString(asset.File) {
			return fmt.Errorf("model asset filename %q is unsafe", asset.File)
		}
		if len(asset.SHA256) != sha256.Size*2 {
			return fmt.Errorf("model asset %s requires a SHA-256 checksum", asset.File)
		}
		if _, err := hex.DecodeString(asset.SHA256); err != nil {
			return fmt.Errorf("model asset %s has an invalid SHA-256 checksum", asset.File)
		}
	}
	return nil
}

func verifyAndCopy(source, destination, expected string) error {
	info, err := os.Lstat(source)
	if err != nil {
		return fmt.Errorf("inspect model asset: %w", err)
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("model asset must be a regular file")
	}
	if info.Size() <= 0 || info.Size() > maxModel {
		return fmt.Errorf("model asset size must be between 1 and %d bytes", maxModel)
	}
	input, err := os.Open(source) // #nosec G304 -- validated regular asset in the selected pack.
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600) // #nosec G304 -- destination is a private staging directory plus a validated basename.
	if err != nil {
		return err
	}
	hash := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(output, hash), io.LimitReader(input, maxModel+1))
	closeErr := output.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if written > maxModel {
		return fmt.Errorf("model asset exceeds %d bytes", maxModel)
	}
	actual := hex.EncodeToString(hash.Sum(nil))
	if !strings.EqualFold(actual, expected) {
		return fmt.Errorf("model asset checksum mismatch: expected %s, got %s", expected, actual)
	}
	return nil
}
