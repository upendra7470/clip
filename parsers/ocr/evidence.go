package ocr

import (
	"context"
	"time"

	clipLayout "github.com/upendra7470/clip/internal/layout"
	"github.com/upendra7470/clip/internal/security"
)

// OriginalRows locates recognized words in the original orientation. Image
// conversion preserves dimensions, so the coordinates map to the source scan.
func OriginalRows(ctx context.Context, path, language string) ([][]clipLayout.Token, error) {
	ctx, cancel := context.WithTimeout(ctx, min(security.MaxOCRDuration, 30*time.Second))
	defer cancel()
	prepared, cleanup, err := prepareImage(path, false)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	output, err := runBundled(ctx, prepared, true, language)
	if err != nil {
		return nil, err
	}
	tokens, err := decodeLayout([]byte(output))
	if err != nil {
		return nil, err
	}
	return clipLayout.Rows(tokens), nil
}
