package main

import (
	"fmt"

	"github.com/upendra7470/clip/internal/parser"
	"github.com/upendra7470/clip/internal/registry"
	"github.com/upendra7470/clip/parsers/csv"
	"github.com/upendra7470/clip/parsers/docx"
	"github.com/upendra7470/clip/parsers/html"
	"github.com/upendra7470/clip/parsers/json"
	"github.com/upendra7470/clip/parsers/markdown"
	"github.com/upendra7470/clip/parsers/ocr"
	"github.com/upendra7470/clip/parsers/ods"
	"github.com/upendra7470/clip/parsers/odt"
	"github.com/upendra7470/clip/parsers/pdf"
	"github.com/upendra7470/clip/parsers/ppt"
	"github.com/upendra7470/clip/parsers/pptx"
	"github.com/upendra7470/clip/parsers/rtf"
	"github.com/upendra7470/clip/parsers/txt"
	"github.com/upendra7470/clip/parsers/xlsx"
	"github.com/upendra7470/clip/parsers/xml"
	"github.com/upendra7470/clip/parsers/yaml"
)

func newParserRegistry() (*registry.Registry, error) {
	registry := registry.New()
	parsers := []struct {
		name   string
		parser parser.Parser
	}{
		{"TXT", &txt.Parser{}},
		{"Markdown", &markdown.Parser{}},
		{"PDF", pdf.NewParser()},
		{"DOCX", &docx.Parser{}},
		{"PPT", &ppt.Parser{}},
		{"PPTX", &pptx.Parser{}},
		{"CSV", &csv.Parser{}},
		{"XLSX", &xlsx.Parser{}},
		{"JSON", &json.Parser{}},
		{"XML", &xml.Parser{}},
		{"HTML", &html.Parser{}},
		{"YAML", &yaml.Parser{}},
		{"ODT", &odt.Parser{}},
		{"ODS", &ods.Parser{}},
		{"RTF", &rtf.Parser{}},
		{"OCR", ocr.NewParser()},
	}
	for _, entry := range parsers {
		if err := registry.Register(entry.parser.FileType(), entry.parser); err != nil {
			return nil, fmt.Errorf("register %s parser: %w", entry.name, err)
		}
	}
	return registry, nil
}
