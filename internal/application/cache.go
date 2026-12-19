package application

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
	"unicode/utf8"

	"github.com/upendra7470/clip/internal/modelpacks"
	"github.com/upendra7470/clip/internal/parser"
	"github.com/upendra7470/clip/internal/security"
)

// Use a fixed number of disk slots. Collisions evict an entry, never reuse it.
const cacheLimit = 4 << 20

type cacheEntry struct {
	Key    string
	Result parser.ParseResult
}

func (app *Application) EnableCache(version string) error {
	root, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	manager, err := modelpacks.DefaultManager()
	if err != nil {
		return err
	}
	packs, err := manager.List()
	if err != nil {
		return err
	}
	app.cacheDir = filepath.Join(root, "clip", "extractions")
	app.cacheVersion = fmt.Sprintf("%s:%v", version, packs)
	return os.MkdirAll(app.cacheDir, 0700)
}

func (app *Application) key(path string, span *parser.Range, opts parser.Selection) (string, error) {
	file, err := security.OpenBounded(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if err := json.NewEncoder(hash).Encode([]any{app.cacheVersion, path, span, opts}); err != nil {
		return "", err
	}
	size, err := io.Copy(hash, io.LimitReader(file, security.MaxInputFileSize+1))
	if size > security.MaxInputFileSize {
		return "", security.ErrFileTooLarge
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), err
}

func (app *Application) ExtractText(ctx context.Context, path string, span *parser.Range, opts parser.Selection) (parser.ParseResult, error) {
	if app.cacheDir == "" || ctx.Err() != nil {
		return app.extract(ctx, path, span, opts)
	}
	key, err := app.key(path, span, opts)
	if err != nil {
		return parser.ParseResult{}, err
	}
	slot := filepath.Join(app.cacheDir, key[:1]+".json")
	if info, err := os.Lstat(slot); err == nil && info.Mode().IsRegular() && info.Size() <= cacheLimit && time.Since(info.ModTime()) < 24*time.Hour {
		var entry cacheEntry
		data, err := security.ReadFileBounded(slot)
		if err == nil && json.Unmarshal(data, &entry) == nil && entry.Key == key {
			return entry.Result, ctx.Err()
		}
	}
	result, err := app.extract(ctx, path, span, opts)
	if err == nil && len(result.Text) <= cacheLimit && utf8.ValidString(result.Text) {
		if after, err := app.key(path, span, opts); err == nil && after == key {
			saveCache(slot, cacheEntry{Key: key, Result: result})
		}
	}
	return result, err
}

func saveCache(path string, entry cacheEntry) {
	data, err := json.Marshal(entry)
	if err != nil || len(data) > cacheLimit {
		return
	}
	stage, err := os.CreateTemp(filepath.Dir(path), ".cache-*")
	if err != nil {
		return
	}
	defer os.Remove(stage.Name())
	_, err = stage.Write(data)
	if closeErr := stage.Close(); err == nil && closeErr == nil {
		_ = os.Rename(stage.Name(), path)
	}
}
