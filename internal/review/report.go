package review

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/upendra7470/clip/internal/parser"
)

//go:embed report.html
var markup string

//go:embed report.js
var script string

//go:embed batch.js templates.js archive.js
var scripts embed.FS

var reportTemplate = template.Must(template.New("review").Parse(markup))

// Write creates a private, offline report and returns its absolute path.
func Write(ctx context.Context, input, destination string, selection parser.Selection, batch bool) (string, error) {
	if destination != "" && !strings.EqualFold(filepath.Ext(destination), ".html") {
		return "", errors.New("review output must use the .html extension")
	}
	readInput := read
	if batch {
		readInput = readBatch
	}
	doc, err := readInput(ctx, input, selection)
	if err != nil {
		return "", err
	}
	var scratch string
	if destination == "" {
		scratch, err = os.MkdirTemp("", "clip-review-")
		if err != nil {
			return "", err
		}
		destination = filepath.Join(scratch, "review.html")
	}
	destination, err = filepath.Abs(destination)
	if err == nil {
		err = writeReport(destination, doc)
	}
	if err != nil && scratch != "" {
		_ = os.Remove(scratch)
	}
	return destination, err
}

func writeReport(destination string, doc document) error {
	file, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	var source strings.Builder
	source.WriteString(script)
	for _, name := range []string{"archive.js", "batch.js", "templates.js"} {
		content, _ := scripts.ReadFile(name)
		source.WriteByte('\n')
		source.Write(content)
	}
	javascript := strings.ReplaceAll(source.String(), "\r\n", "\n")
	hash := sha256.New()
	for _, page := range doc.Pages {
		fmt.Fprintf(hash, "%q:%d:%q:%q;", page.Source, page.Number, page.Text, page.Evidence)
		for _, scan := range page.Scans {
			io.WriteString(hash, scan)
		}
	}
	digest := sha256.Sum256([]byte(javascript))
	data := struct {
		document
		ID     string
		Policy string
		Script template.JS
	}{
		document: doc,
		ID:       fmt.Sprintf("%x", hash.Sum(nil)),
		Policy:   fmt.Sprintf("default-src 'none'; img-src data:; style-src 'unsafe-inline'; script-src 'sha256-%s'; base-uri 'none'; form-action 'none'", base64.StdEncoding.EncodeToString(digest[:])),
		// The report script is embedded source code. Document values use template escaping.
		Script: template.JS(javascript),
	}
	if err := errors.Join(reportTemplate.Execute(file, data), file.Close()); err != nil {
		_ = os.Remove(destination)
		return err
	}
	return nil
}
