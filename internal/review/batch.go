package review

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/upendra7470/clip/internal/detect"
	"github.com/upendra7470/clip/internal/filetype"
	"github.com/upendra7470/clip/internal/parser"
)

const maxBatchFiles = 30

func readBatch(ctx context.Context, dir string, selection parser.Selection) (document, error) {
	batch := document{Name: filepath.Base(dir), Batch: true}
	paths, err := scanPaths(dir)
	if err != nil {
		return batch, err
	}
	if len(paths) > maxBatchFiles {
		return batch, fmt.Errorf("review batches support up to %d documents", maxBatchFiles)
	}
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return batch, err
		}
		doc, err := read(ctx, path, selection)
		if err != nil {
			batch.Skipped = append(batch.Skipped, fmt.Sprintf("%s: %v", filepath.Base(path), err))
			continue
		}
		batch.PDF = batch.PDF || doc.PDF
		batch.reportBytes += doc.reportBytes
		if batch.reportBytes > maxReportData || len(batch.Pages)+len(doc.Pages) > maxScans {
			return batch, errors.New("batch exceeds the review report size or 100-page limit")
		}
		batch.Pages = append(batch.Pages, doc.Pages...)
	}
	if len(batch.Pages) == 0 {
		if len(batch.Skipped) > 0 {
			return batch, fmt.Errorf("no reviewable scans: %s", batch.Skipped[0])
		}
		return batch, errors.New("no supported images or scanned PDFs in the folder")
	}
	return batch, nil
}

func scanPaths(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		kind, err := detect.Type(path)
		if err == nil && (kind == filetype.FileTypeImage || kind == filetype.FileTypePDF) {
			paths = append(paths, path)
		}
	}
	return paths, nil
}
