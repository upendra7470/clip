// Package automation provides reusable Clip presets and restart-safe folder
// processing journals.
package automation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var safeName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

type Preset struct {
	Name      string    `json:"name"`
	Args      []string  `json:"args"`
	UpdatedAt time.Time `json:"updated_at"`
}

type PresetStore struct {
	Root string
}

type Signature struct {
	Size       int64 `json:"size"`
	ModifiedNS int64 `json:"modified_ns"`
}

type Journal struct {
	Version int                  `json:"version"`
	Files   map[string]Signature `json:"files"`
}

type BatchStats struct {
	Processed int
	Skipped   int
	Removed   int
}

func DefaultStore() (PresetStore, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return PresetStore{}, fmt.Errorf("find user configuration directory: %w", err)
	}
	return PresetStore{Root: filepath.Join(config, "clip", "presets")}, nil
}

func (store PresetStore) Save(name string, args []string) error {
	if !safeName.MatchString(name) {
		return fmt.Errorf("preset name must use lowercase letters, numbers, dots, dashes, or underscores")
	}
	if err := validatePresetArgs(args); err != nil {
		return err
	}
	if err := os.MkdirAll(store.Root, 0700); err != nil {
		return fmt.Errorf("create preset directory: %w", err)
	}
	preset := Preset{Name: name, Args: append([]string(nil), args...), UpdatedAt: time.Now().UTC()}
	return saveJSON(store.path(name), preset)
}

func (store PresetStore) Load(name string) (Preset, error) {
	if !safeName.MatchString(name) {
		return Preset{}, fmt.Errorf("invalid preset name %q", name)
	}
	data, err := os.ReadFile(store.path(name)) // #nosec G304 -- validated preset basename under the configured root.
	if err != nil {
		return Preset{}, err
	}
	var preset Preset
	if err := json.Unmarshal(data, &preset); err != nil {
		return Preset{}, fmt.Errorf("decode preset: %w", err)
	}
	if preset.Name != name {
		return Preset{}, fmt.Errorf("preset filename does not match its content")
	}
	if err := validatePresetArgs(preset.Args); err != nil {
		return Preset{}, err
	}
	return preset, nil
}

func (store PresetStore) List() ([]Preset, error) {
	entries, err := os.ReadDir(store.Root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var presets []Preset
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), ".json")
		preset, err := store.Load(name)
		if err != nil {
			return nil, err
		}
		presets = append(presets, preset)
	}
	sort.Slice(presets, func(i, j int) bool { return presets[i].Name < presets[j].Name })
	return presets, nil
}

func (store PresetStore) Delete(name string) error {
	if !safeName.MatchString(name) {
		return fmt.Errorf("invalid preset name %q", name)
	}
	if err := os.Remove(store.path(name)); err != nil {
		return fmt.Errorf("delete preset: %w", err)
	}
	return nil
}

func (store PresetStore) path(name string) string { return filepath.Join(store.Root, name+".json") }

func ProcessBatch(ctx context.Context, journalPath string, paths []string, process func(context.Context, string) error) (BatchStats, error) {
	if process == nil {
		return BatchStats{}, fmt.Errorf("folder processor is required")
	}
	journal, err := loadJournal(journalPath)
	if err != nil {
		return BatchStats{}, err
	}
	if journal.Files == nil {
		journal.Files = map[string]Signature{}
	}
	current := make(map[string]bool, len(paths))
	stats := BatchStats{}
	ordered := append([]string(nil), paths...)
	sort.Strings(ordered)
	for _, path := range ordered {
		select {
		case <-ctx.Done():
			return BatchStats{}, ctx.Err()
		default:
		}
		absolute, err := filepath.Abs(path)
		if err != nil {
			return BatchStats{}, err
		}
		info, err := os.Stat(absolute)
		if err != nil {
			return BatchStats{}, err
		}
		signature := Signature{Size: info.Size(), ModifiedNS: info.ModTime().UnixNano()}
		current[absolute] = true
		if journal.Files[absolute] == signature {
			stats.Skipped++
			continue
		}
		if err := process(ctx, absolute); err != nil {
			return BatchStats{}, fmt.Errorf("process %s: %w", absolute, err)
		}
		journal.Files[absolute] = signature
		stats.Processed++
	}
	for path := range journal.Files {
		if !current[path] {
			delete(journal.Files, path)
			stats.Removed++
		}
	}
	if err := saveJSON(journalPath, journal); err != nil {
		return BatchStats{}, err
	}
	return stats, nil
}

func loadJournal(path string) (Journal, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- journal path is selected by Clip's automation workflow.
	if errors.Is(err, os.ErrNotExist) {
		return Journal{Version: 1, Files: map[string]Signature{}}, nil
	}
	if err != nil {
		return Journal{}, err
	}
	var journal Journal
	if err := json.Unmarshal(data, &journal); err != nil {
		return Journal{}, fmt.Errorf("decode automation journal: %w", err)
	}
	if journal.Version != 1 {
		return Journal{}, fmt.Errorf("unsupported automation journal version %d", journal.Version)
	}
	return journal, nil
}

func saveJSON(path string, value any) error {
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(directory, ".clip-automation-*.tmp")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0600); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := json.NewEncoder(temporary).Encode(value); err != nil {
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
	return os.Rename(temporaryPath, path)
}

func validatePresetArgs(args []string) error {
	booleans := map[string]bool{"--smart": true, "--enhance": true, "--recursive": true, "--stdout": true, "--tables": true}
	values := map[string]bool{"--format": true, "--chunks": true, "--layout": true, "--lang": true, "--schema": true}
	for index := 0; index < len(args); index++ {
		argument := args[index]
		if booleans[argument] {
			continue
		}
		if values[argument] {
			index++
			if index >= len(args) || strings.HasPrefix(args[index], "--") {
				return fmt.Errorf("preset option %s requires a value", argument)
			}
			continue
		}
		return fmt.Errorf("preset contains unsafe or unsupported option %q", argument)
	}
	return nil
}
