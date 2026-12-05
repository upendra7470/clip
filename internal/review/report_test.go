package review

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"html"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReportEscapesTextAndDoesNotOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "review.html")
	untrusted := "</textarea><script>alert(1)</script>"
	doc := document{Name: "example <receipt>", Pages: []page{{
		Number: 1, Text: untrusted, Warnings: []string{untrusted}, Scans: []string{"AQID"},
	}}}
	if err := writeReport(path, doc); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	report := string(data)
	if strings.Contains(report, untrusted) || !strings.Contains(report, "&lt;/textarea&gt;") ||
		!strings.Contains(report, "data:image/jpeg;base64,AQID") ||
		!strings.Contains(report, "data-flagged=\"true\"") {
		t.Fatal("report did not safely render the scan and escaped document values")
	}

	start := strings.Index(report, "<script>") + len("<script>")
	end := strings.LastIndex(report, "</script>")
	if start < len("<script>") || end < start {
		t.Fatal("report is missing its embedded script")
	}
	digest := sha256.Sum256([]byte(report[start:end]))
	if !strings.Contains(html.UnescapeString(report), "sha256-"+base64.StdEncoding.EncodeToString(digest[:])) {
		t.Fatal("CSP does not authorize the embedded script")
	}
	if err := writeReport(path, document{}); !errors.Is(err, os.ErrExist) {
		t.Fatalf("overwriting the report returned %v", err)
	}
}
