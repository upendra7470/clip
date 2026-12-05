package ocr

import (
	"context"
	"strings"

	clipLayout "github.com/upendra7470/clip/internal/layout"
	"github.com/upendra7470/clip/internal/parser"
	"github.com/upendra7470/clip/internal/quality"
	"github.com/upendra7470/clip/internal/security"
)

const reviewThreshold = 78

func recognizePage(ctx context.Context, runner Runner, file string, selection parser.Selection) (parser.ParseResult, error) {
	mode, err := clipLayout.ParseMode(selection.Layout)
	if err != nil {
		return parser.ParseResult{}, err
	}
	ocrCtx, cancel := context.WithTimeout(ctx, security.MaxOCRDuration)
	defer cancel()

	if selection.Enhance {
		text, err := enhancedPass(ocrCtx, runner, file, mode)
		return reportOCRResult(text), err
	}
	prepared, cleanup, err := prepareImage(file, selection.Smart)
	if err != nil {
		return parser.ParseResult{}, err
	}
	defer cleanup()

	var first string
	if selection.Smart {
		first, err = recognizeBestOrientationLayout(ocrCtx, runner, prepared, mode)
	} else {
		first, err = recognizeWithLayout(ocrCtx, runner, prepared, mode)
	}
	if err != nil {
		return parser.ParseResult{}, err
	}

	baseline := adaptiveQuality(first)
	if baseline.Score >= reviewThreshold {
		return parser.ParseResult{Text: first}, nil
	}
	retry, retryErr := enhancedPass(ocrCtx, runner, file, mode)
	if err := ctx.Err(); err != nil {
		return parser.ParseResult{}, err
	}
	if retryErr == nil {
		candidate := adaptiveQuality(retry)
		// Prefer the improved result only when it retains most of the text.
		// A short, clean fragment can score well even if it misses whole lines.
		if candidate.Score > baseline.Score && candidate.Words*3 >= baseline.Words*2 {
			first = retry
		}
	}
	return reportOCRResult(first), nil
}

func enhancedPass(ctx context.Context, runner Runner, file string, mode clipLayout.Mode) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	variants, cleanup, err := prepareEnhancedVariants(file)
	if err != nil {
		return "", err
	}
	defer cleanup()
	return recognizeEnhanced(ctx, runner, variants, mode)
}

func reportOCRResult(text string) parser.ParseResult {
	result := parser.ParseResult{Text: text}
	if strings.TrimSpace(text) == "" {
		result.Warnings = []string{"OCR found no readable text. Review the original scan."}
	} else if adaptiveQuality(text).Score < reviewThreshold {
		result.Warnings = []string{"OCR text quality is low. Review the original scan."}
	}
	return result
}

// Ignore spatial padding in exact-layout output. Several short, indented
// fragments on a page can indicate that skew split the original text lines.
func adaptiveQuality(text string) quality.Document {
	result := quality.Measure(strings.Join(strings.Fields(text), " "))
	lines, fragments := 0, 0
	for line := range strings.SplitSeq(text, "\n") {
		words := strings.Fields(line)
		if len(words) == 0 {
			continue
		}
		lines++
		if len(words) <= 3 && (strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "\t")) {
			fragments++
		}
	}
	if lines >= 6 && fragments*2 >= lines {
		result.Score -= 25
	}
	return result
}
