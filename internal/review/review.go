// Package review builds self-contained OCR review reports from local scans.
package review

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	xdraw "golang.org/x/image/draw"

	"github.com/upendra7470/clip/internal/detect"
	"github.com/upendra7470/clip/internal/filetype"
	"github.com/upendra7470/clip/internal/parser"
	"github.com/upendra7470/clip/internal/security"
	"github.com/upendra7470/clip/parsers/ocr"
)

const (
	maxPages         = 50
	maxScans         = 100
	maxPreviewEdge   = 2000
	maxPreviewPixels = 25_000_000
	maxReportData    = 32 << 20
)

type page struct {
	Number          int
	Source          string
	Evidence        string
	TemplateMatched bool
	evidence        [][][]reviewWord
	Scans           []string
	Text            string
	Warnings        []string
}

type document struct {
	Name           string
	Template       string
	TemplateMarker string
	Batch          bool
	Skipped        []string
	PDF            bool
	Pages          []page
	reportBytes    int
}

func read(ctx context.Context, path string, selection parser.Selection) (document, error) {
	var doc document
	info, err := os.Stat(path)
	if err != nil {
		return doc, err
	}
	if !info.Mode().IsRegular() {
		return doc, errors.New("review requires one regular local file")
	}
	if info.Size() > security.MaxInputFileSize {
		return doc, security.ErrFileTooLarge
	}
	doc.Name = filepath.Base(path)
	kind, err := detect.Type(path)
	if err != nil {
		return doc, err
	}
	switch kind {
	case filetype.FileTypeImage:
		doc.Pages = []page{{Number: 1}}
		err = doc.addScan(ctx, &doc.Pages[0], path, selection)
	case filetype.FileTypePDF:
		doc.PDF = true
		err = doc.readPDF(ctx, path, selection)
	default:
		err = errors.New("review supports images and scanned PDFs")
	}
	for index := range doc.Pages {
		doc.Pages[index].Source = doc.Name
		raw, err := json.Marshal(doc.Pages[index].evidence)
		if err != nil {
			return doc, err
		}
		doc.Pages[index].Evidence = string(raw)
		doc.Pages[index].evidence = nil
		doc.reportBytes += len(raw)
		if doc.reportBytes > maxReportData {
			return doc, errors.New("review evidence exceeds the report size limit")
		}
	}
	return doc, err
}

func (doc *document) readPDF(ctx context.Context, path string, selection parser.Selection) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	config := model.NewStatelessConfiguration()
	count, err := api.PageCount(ctx, file, config)
	if err != nil {
		return fmt.Errorf("counting PDF pages: %w", err)
	}
	if count < 1 || count > maxPages {
		return fmt.Errorf("review supports PDFs with 1 to %d pages", maxPages)
	}
	if _, err := file.Seek(0, 0); err != nil {
		return err
	}
	doc.Pages = make([]page, count)
	for i := range doc.Pages {
		doc.Pages[i].Number = i + 1
	}

	temporary, err := os.MkdirTemp("", "clip-review-scans-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temporary)
	scanCount := 0
	err = api.ExtractImages(ctx, file, nil, func(scan model.Image, _ bool, _ int) error {
		if scan.Thumb || scan.IsImgMask || scan.Reader == nil {
			return nil
		}
		scanCount++
		if scanCount > maxScans {
			return fmt.Errorf("review supports up to %d embedded scans", maxScans)
		}
		if scan.PageNr < 1 || scan.PageNr > len(doc.Pages) {
			return errors.New("invalid PDF image page number")
		}
		page := &doc.Pages[scan.PageNr-1]
		data, err := security.ReadAllBounded(scan.Reader, security.MaxInputFileSize)
		if err != nil {
			return err
		}
		// Use the registered decoder's format rather than the PDF's resource name.
		_, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return fmt.Errorf("identifying the embedded scan: %w", err)
		}
		scanPath := filepath.Join(temporary, "scan."+format)
		if err := os.WriteFile(scanPath, data, 0600); err != nil {
			return err
		}
		return doc.addScan(ctx, page, scanPath, selection)
	}, config)
	var unsupported *api.UnsupportedResourceError
	if err != nil && (!errors.As(err, &unsupported) || ctx.Err() != nil) {
		return fmt.Errorf("extracting PDF scans: %w", err)
	}
	if scanCount == 0 {
		return errors.New("PDF contains no embedded scans to review")
	}
	for i := range doc.Pages {
		if len(doc.Pages[i].Scans) == 0 {
			doc.Pages[i].Warnings = append(doc.Pages[i].Warnings, "No embedded scan found on this page.")
		}
	}
	return nil
}

func (doc *document) addScan(ctx context.Context, page *page, path string, selection parser.Selection) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	preview, size, err := encodePreview(path)
	if err != nil {
		return fmt.Errorf("preparing a preview for page %d: %w", page.Number, err)
	}
	result, err := ocr.RecognizePage(ctx, path, selection)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Keep the preview available for manual transcription.
		page.Warnings = append(page.Warnings, "OCR could not read this scan. Enter the text manually.")
	} else {
		page.Warnings = append(page.Warnings, result.Warnings...)
		if text := strings.TrimSpace(result.Text); text != "" {
			if page.Text != "" {
				page.Text += "\n\n"
			}
			page.Text += text
		}
	}
	doc.reportBytes += len(preview) + len(result.Text)
	if doc.reportBytes > maxReportData {
		return errors.New("review text and previews exceed the report size limit")
	}
	var rows [][]reviewWord
	if strings.TrimSpace(result.Text) != "" {
		rows = originalEvidence(ctx, path, selection.Language, size)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	page.evidence = append(page.evidence, rows)
	page.Scans = append(page.Scans, preview)
	return nil
}

func encodePreview(path string) (string, image.Point, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", image.Point{}, err
	}
	defer file.Close()
	config, _, err := image.DecodeConfig(file)
	if err != nil {
		return "", image.Point{}, err
	}
	if config.Width < 1 || config.Height < 1 || config.Width > security.MaxImageDimension ||
		config.Height > security.MaxImageDimension || config.Width > maxPreviewPixels/config.Height {
		return "", image.Point{}, errors.New("image exceeds the 25-megapixel review preview limit")
	}
	if _, err := file.Seek(0, 0); err != nil {
		return "", image.Point{}, err
	}
	img, _, err := image.Decode(file)
	if err != nil {
		return "", image.Point{}, err
	}
	width, height := img.Bounds().Dx(), img.Bounds().Dy()
	if edge := max(width, height); edge > maxPreviewEdge {
		width = max(1, width*maxPreviewEdge/edge)
		height = max(1, height*maxPreviewEdge/edge)
	}
	thumbnail := image.NewRGBA(image.Rect(0, 0, width, height))
	xdraw.Draw(thumbnail, thumbnail.Bounds(), image.NewUniform(color.White), image.Point{}, xdraw.Src)
	xdraw.ApproxBiLinear.Scale(thumbnail, thumbnail.Bounds(), img, img.Bounds(), xdraw.Over, nil)
	var pixels bytes.Buffer
	if err := jpeg.Encode(&pixels, thumbnail, &jpeg.Options{Quality: 85}); err != nil {
		return "", image.Point{}, err
	}
	return base64.StdEncoding.EncodeToString(pixels.Bytes()), image.Pt(config.Width, config.Height), nil
}

// Each word is encoded with its bounding box normalized to the source image.
type reviewWord struct {
	Text string     `json:"text"`
	Box  [4]float64 `json:"box"`
}

func originalEvidence(ctx context.Context, path, language string, size image.Point) [][]reviewWord {
	rows, err := ocr.OriginalRows(ctx, path, language)
	if err != nil {
		return nil
	}
	var evidence [][]reviewWord
	const maxEvidenceWords = 3000
	count := 0
	for _, row := range rows {
		words := make([]reviewWord, 0, len(row))
		for _, token := range row {
			if count >= maxEvidenceWords {
				return evidence
			}
			x := clampUnit(token.X / float64(size.X))
			y := clampUnit(token.Y / float64(size.Y))
			right := clampUnit((token.X + token.Width) / float64(size.X))
			bottom := clampUnit((token.Y + token.Height) / float64(size.Y))
			if right > x && bottom > y {
				words = append(words, reviewWord{Text: token.Text, Box: [4]float64{x, y, right, bottom}})
				count++
			}
		}
		if len(words) > 0 {
			evidence = append(evidence, words)
		}
	}
	return evidence
}

func clampUnit(value float64) float64 {
	return min(1, max(0, value))
}
