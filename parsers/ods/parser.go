package ods

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/upendra7470/clip/internal/filetype"
	"github.com/upendra7470/clip/internal/parser"
	"github.com/upendra7470/clip/internal/security"
)

// ODSParserError represents an error that occurs during ODS parsing.
type ODSParserError struct {
	message string
	cause   error
}

func (e *ODSParserError) Error() string {
	if e.cause != nil {
		if e.message == "" {
			return e.cause.Error()
		}
		return e.message + ": " + e.cause.Error()
	}
	if e.message == "" {
		return "ODS parser error"
	}
	return e.message
}

func (e *ODSParserError) Unwrap() error {
	return e.cause
}

// Parser implements the parser.Parser and parser.RangeParser interfaces for ODS files.
type Parser struct{}

// NewParser creates a new ODS Parser instance.
func NewParser() *Parser {
	return &Parser{}
}

// Parse reads an ODS file and extracts readable text representation.
func (p *Parser) Parse(reader io.Reader) (*parser.DocumentUnit, error) {
	text, err := security.ReadAllBounded(reader, parser.MaxFileSize)
	if err != nil {
		return nil, fmt.Errorf("failed to read ods: %w", err)
	}
	return &parser.DocumentUnit{
		Text: string(text),
		Meta: map[string]interface{}{
			"type": filetype.FileTypeODS,
		},
	}, nil
}

// ParseFile implements the parser.Parser interface method for parsing files
func (p *Parser) ParseFile(path string) (*parser.DocumentUnit, error) {
	result, err := p.ParseWithContext(context.Background(), parser.ParseRequest{File: path})
	if err != nil {
		return nil, err
	}
	return &parser.DocumentUnit{
		Text: result.Text,
		Meta: map[string]interface{}{
			"path": path,
			"type": filetype.FileTypeODS,
		},
	}, nil
}

// ParseDirectory implements the parser.Parser interface method for parsing directories
func (p *Parser) ParseDirectory(dirPath string) ([]*parser.DocumentUnit, error) {
	return nil, fmt.Errorf("not implemented")
}

// ParseWithContext implements the parser.Parser interface method for parsing with context
func (p *Parser) ParseWithContext(ctx context.Context, req parser.ParseRequest) (parser.ParseResult, error) {
	if err := ctx.Err(); err != nil {
		return parser.ParseResult{}, err
	}
	lines, err := readODSLines(ctx, req.File)
	if err != nil {
		return parser.ParseResult{}, err
	}
	if len(lines) == 0 {
		return parser.ParseResult{}, wrapError("no readable content found in ODS", nil)
	}

	var result strings.Builder
	for i, line := range lines {
		if i > 0 {
			result.WriteString("\n")
		}
		result.WriteString(strings.TrimSpace(line))
	}

	return parser.ParseResult{
		Text: result.String(),
	}, nil
}

// FileType returns the file type this parser handles.
func (p *Parser) FileType() filetype.FileType {
	return filetype.FileTypeODS
}

// GetRangeUnit returns the unit type that this parser uses for ranges.
func (p *Parser) GetRangeUnit() parser.RangeUnit {
	return parser.RangeUnitRows
}

// ListUnits implements the parser.DocumentLister interface for ODS files.
func (p *Parser) ListUnits(ctx context.Context, req parser.ParseRequest) (int, []string, error) {
	rows, err := readODSLines(ctx, req.File)
	if err != nil {
		return 0, nil, err
	}
	return len(rows), nil, nil
}

// ParseRange extracts text from a specific row range in an ODS file.
func (p *Parser) ParseRange(ctx context.Context, req parser.ParseRequest, start, end int) (parser.ParseResult, error) {
	if err := ctx.Err(); err != nil {
		return parser.ParseResult{}, err
	}
	// Handle sentinel values BEFORE validation
	// -1 means "from start" for start, or "to end" for end
	// These will be normalized by the parser implementations

	if start < 1 || (end != -1 && end < 1) {
		return parser.ParseResult{}, wrapError(fmt.Sprintf("row numbers must start from 1, got %d-%d", start, end), nil)
	}
	if end != -1 && end < start {
		return parser.ParseResult{}, wrapError(fmt.Sprintf("invalid row range: start row must not be greater than end row (got %d-%d)", start, end), nil)
	}

	lines, err := readODSLines(ctx, req.File)
	if err != nil {
		return parser.ParseResult{}, err
	}
	if len(lines) == 0 {
		return parser.ParseResult{}, wrapError("no readable content found in ODS", nil)
	}
	// Normalize end value if it's -1
	if end == -1 {
		end = len(lines)
	}

	if start > len(lines) || end > len(lines) {
		return parser.ParseResult{}, wrapError(fmt.Sprintf("requested row range exceeds ODS row count (file has %d rows, requested %d-%d)", len(lines), start, end), nil)
	}

	var result strings.Builder
	for i := start - 1; i < end && i < len(lines); i++ {
		if i > start-1 {
			result.WriteString("\n")
		}
		result.WriteString(strings.TrimSpace(lines[i]))
	}

	if result.Len() == 0 {
		return parser.ParseResult{}, wrapError(fmt.Sprintf("no text content found in rows %d-%d", start, end), nil)
	}

	return parser.ParseResult{
		Text: result.String(),
	}, nil
}

// readODSLines opens an ODS file and returns row strings.
// ODS files are ZIP archives containing content.xml; anything else is rejected as invalid.
func readODSLines(ctx context.Context, path string) ([]string, error) {
	// #nosec G304 -- Clip intentionally opens the local document path selected by the user.
	fileData, err := security.ReadFileBounded(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, wrapError(fmt.Sprintf("file %s does not exist", path), err)
		}
		if errors.Is(err, os.ErrPermission) {
			return nil, wrapError(fmt.Sprintf("permission denied reading file %s", path), err)
		}
		return nil, wrapError(fmt.Sprintf("error opening file %s: %v", path, err), err)
	}

	zipReader, zipErr := zip.NewReader(bytes.NewReader(fileData), int64(len(fileData)))
	if zipErr != nil {
		return nil, wrapError(fmt.Sprintf("invalid ODS file: %s is not a valid ZIP archive", path), zipErr)
	}

	// Check total uncompressed size to prevent zip bombs
	if err := security.CheckZipArchiveTotalSize(zipReader.File); err != nil {
		return nil, wrapError("failed to read ODS as ZIP archive", err)
	}

	var contentXML string
	for _, zf := range zipReader.File {
		if zf.Name == "content.xml" {
			data, err := security.ReadZipFile(zf)
			if err != nil {
				return nil, err
			}
			contentXML = string(data)
			break
		}
	}

	if contentXML == "" {
		return nil, wrapError(fmt.Sprintf("invalid ODS file: %s contains no content.xml", path), nil)
	}

	return extractODSRows(ctx, contentXML)
}

const odsTableNamespace = "urn:oasis:names:tc:opendocument:xmlns:table:1.0"

func odsRepeat(element xml.StartElement, name string, max int) (int, error) {
	for _, attribute := range element.Attr {
		if attribute.Name.Space == odsTableNamespace && attribute.Name.Local == name {
			n, err := strconv.Atoi(attribute.Value)
			if err != nil || n < 1 || n > max {
				return 0, fmt.Errorf("invalid or excessive ODS repetition: %q", attribute.Value)
			}
			return n, nil
		}
	}
	return 1, nil
}

func extractODSRows(ctx context.Context, content string) ([]string, error) {
	decoder := xml.NewDecoder(strings.NewReader(content))
	const textNS = "urn:oasis:names:tc:opendocument:xmlns:text:1.0"
	const maxRows, maxColumns = 1_048_576, 16_384
	var rows, cells []string
	var cell strings.Builder
	var inRow, inCell, inParagraph bool
	rowRepeat, cellRepeat, outputSize, rowSize := 0, 0, 0, 0
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch item := token.(type) {
		case xml.StartElement:
			switch item.Name {
			case xml.Name{Space: odsTableNamespace, Local: "table-row"}:
				if inRow {
					return nil, fmt.Errorf("nested ODS row")
				}
				rowRepeat, err = odsRepeat(item, "number-rows-repeated", maxRows)
				inRow, cells, rowSize = true, nil, 0
			case xml.Name{Space: odsTableNamespace, Local: "table-cell"},
				xml.Name{Space: odsTableNamespace, Local: "covered-table-cell"}:
				if !inRow || inCell {
					return nil, fmt.Errorf("invalid ODS cell placement")
				}
				cellRepeat, err = odsRepeat(item, "number-columns-repeated", maxColumns)
				cell.Reset()
				inCell = true
			case xml.Name{Space: textNS, Local: "p"}:
				if inCell {
					if cell.Len() > 0 {
						cell.WriteByte('\n')
					}
					inParagraph = true
				}
			}
			if err != nil {
				return nil, err
			}
		case xml.CharData:
			if inParagraph {
				cell.Write(item)
			}
		case xml.EndElement:
			switch item.Name {
			case xml.Name{Space: textNS, Local: "p"}:
				inParagraph = false
			case xml.Name{Space: odsTableNamespace, Local: "table-cell"},
				xml.Name{Space: odsTableNamespace, Local: "covered-table-cell"}:
				if len(cells)+cellRepeat > maxColumns || cell.Len()+2 > (parser.MaxFileSize-rowSize)/cellRepeat {
					return nil, fmt.Errorf("expanded ODS row exceeds limits")
				}
				rowSize += (cell.Len() + 2) * cellRepeat
				value := cell.String()
				for i := 0; i < cellRepeat; i++ {
					cells = append(cells, value)
				}
				inCell = false
			case xml.Name{Space: odsTableNamespace, Local: "table-row"}:
				row := strings.Join(cells, ", ")
				if len(rows)+rowRepeat > maxRows || len(row)+1 > (parser.MaxFileSize-outputSize)/rowRepeat {
					return nil, fmt.Errorf("expanded ODS content exceeds limits")
				}
				outputSize += (len(row) + 1) * rowRepeat
				for i := 0; i < rowRepeat; i++ {
					rows = append(rows, row)
				}
				inRow = false
			}
		}
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("ODS document contains no rows")
	}
	return rows, nil
}

// wrapError wraps an error with additional context.
func wrapError(message string, err error) error {
	if err == nil {
		return &ODSParserError{
			message: message,
			cause:   nil,
		}
	}
	return &ODSParserError{
		message: message,
		cause:   err,
	}
}
