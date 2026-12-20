package ocr

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/upendra7470/clip/internal/security"
)

// ExternalLanguage maps supported local Tesseract packs to fixed language IDs.
// Never pass arbitrary language names or config files to the subprocess.
func ExternalLanguage(language string) string {
	switch strings.ToLower(language) {
	case "te", "tel":
		return "tel"
	case "en+te", "eng+tel", "tel+eng":
		return "eng+tel"
	case "hi", "hin":
		return "hin"
	case "ta", "tam":
		return "tam"
	case "kn", "kan":
		return "kan"
	}
	return ""
}

func recognizeExternal(ctx context.Context, path, language string) (string, error) {
	image, err := security.ReadFileBounded(path)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "tesseract", "stdin", "stdout", "-l", language, "--psm", "6")
	var diagnostics bytes.Buffer
	cmd.Stderr = &diagnostics
	cmd.Stdin = bytes.NewReader(image)
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("local OCR needs Tesseract and %s language data (check tesseract --list-langs): %w", language, err)
	}
	if strings.Contains(diagnostics.String(), "Failed loading language") {
		return "", fmt.Errorf("missing OCR language data for %s, check tesseract --list-langs", language)
	}
	return strings.TrimSpace(string(output)), nil
}
