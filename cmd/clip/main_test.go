package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/upendra7470/clip/internal/application"
	"github.com/upendra7470/clip/internal/automation"
	"github.com/upendra7470/clip/internal/clipboard"
	clipoutput "github.com/upendra7470/clip/internal/output"
	"github.com/upendra7470/clip/internal/parser"
	"github.com/upendra7470/clip/internal/registry"
	"github.com/upendra7470/clip/internal/remoteinput"
	"github.com/upendra7470/clip/internal/screencapture"
	"github.com/upendra7470/clip/internal/security"
	"github.com/upendra7470/clip/parsers/ocr"
)

type screenOCRRunner struct{ text string }

func (runner screenOCRRunner) Recognize(context.Context, string) (string, error) {
	return runner.text, nil
}

func TestListReturnsFailureWhenInspectionFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.json")
	if err := os.WriteFile(path, []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--list", path}, &stdout, &stderr); code == 0 {
		t.Fatalf("Run() returned success, stderr = %q", stderr.String())
	}
}

func TestListRejectsOversizedFileBeforeReading(t *testing.T) {
	path := filepath.Join(t.TempDir(), "oversized.html")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(security.MaxInputFileSize + 1); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--list", path}, &stdout, &stderr); code == 0 {
		t.Fatalf("Run() accepted oversized inspection input")
	}
	if !bytes.Contains(stderr.Bytes(), []byte("exceeds maximum allowed")) {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestStructuredJSONOutput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(path, []byte("hello v2"), 0600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--format", "json", "--stdout", path}, &stdout, &stderr); code != 0 {
		t.Fatalf("Run() code = %d, stderr = %q", code, stderr.String())
	}
	var payload struct {
		Version   string `json:"version"`
		Documents []struct {
			Text string `json:"text"`
		} `json:"documents"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
	}
	if payload.Version != "2.0" || len(payload.Documents) != 1 || payload.Documents[0].Text != "hello v2" {
		t.Fatalf("unexpected payload: %#v", payload)
	}
}

func TestRichClipboardPublishesHTMLAndPlainText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.md")
	if err := os.WriteFile(path, []byte("# Hello\n\nRich **copy**"), 0600); err != nil {
		t.Fatal(err)
	}
	testClipboard := clipboard.NewTestClipboard()
	clipboard.SetTestClipboard(testClipboard)
	t.Cleanup(func() { clipboard.SetTestClipboard(nil) })

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--rich", "--format", "markdown", path}, &stdout, &stderr); code != 0 {
		t.Fatalf("Run() code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(testClipboard.GetCopiedText(), "Rich copy") {
		t.Fatalf("plain clipboard = %q", testClipboard.GetCopiedText())
	}
	if !strings.Contains(testClipboard.GetCopiedHTML(), "<p>Rich copy</p>") {
		t.Fatalf("HTML clipboard = %q", testClipboard.GetCopiedHTML())
	}
}

func TestRichClipboardRejectsFileDestination(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--rich", "--output", "out.html", "notes.md"}, &stdout, &stderr); code == 0 {
		t.Fatal("Run() accepted --rich with --output")
	}
	if !strings.Contains(stderr.String(), "--rich writes to the clipboard") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestBatchFilesRespectsRecursiveFlag(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "top.txt"), []byte("top"), 0600); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "nested")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "deep.md"), []byte("deep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "not-a-document.desktop"), []byte("[Desktop Entry]"), 0600); err != nil {
		t.Fatal(err)
	}

	flat, err := batchFiles(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(flat) != 1 {
		t.Fatalf("flat batch = %#v", flat)
	}
	recursive, err := batchFiles(root, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(recursive) != 2 {
		t.Fatalf("recursive batch = %#v", recursive)
	}
}

func TestHelpThroughRun(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want []string
		fail bool
	}{
		{"short", []string{"--help"}, []string{"Usage:", "--help-all", "--stdout https://"}, false},
		{"alias", []string{"-h"}, []string{"Usage:", "--help-all"}, false},
		{"reference", []string{"--help-all"}, []string{"--compare", "--min-quality", "--stdin-name", "--watch-folder"}, false},
		{"no input", nil, []string{"Usage:", "clip --help"}, true},
		{"unknown option", []string{"--bad-option"}, []string{"flag provided but not defined", "clip --help"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, &stdout, &stderr)
			if (code != 0) != tc.fail {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
			}
			message, other := stdout.String(), stderr.String()
			if tc.fail {
				message, other = other, message
			}
			if other != "" {
				t.Errorf("unexpected output on the other stream: %q", other)
			}
			for _, want := range tc.want {
				if !strings.Contains(message, want) {
					t.Errorf("missing %q in %q", want, message)
				}
			}
		})
	}
}

func TestCompletionScript(t *testing.T) {
	script, err := completionScript("powershell")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains([]byte(script), []byte("--smart")) {
		t.Fatalf("completion missing v2 options: %s", script)
	}
	if !bytes.Contains([]byte(script), []byte("--screen")) {
		t.Fatalf("completion missing screen OCR: %s", script)
	}
	if !bytes.Contains([]byte(script), []byte("--rich")) || !bytes.Contains([]byte(script), []byte("--make-searchable")) {
		t.Fatalf("completion missing v2.3 options: %s", script)
	}
	if !bytes.Contains([]byte(script), []byte("--watch")) {
		t.Fatalf("completion missing v2.4 options: %s", script)
	}
	if !bytes.Contains([]byte(script), []byte("--clipboard")) {
		t.Fatalf("completion missing v2.5 options: %s", script)
	}
	if !bytes.Contains([]byte(script), []byte("--auto")) {
		t.Fatalf("completion missing v2.6 options: %s", script)
	}
	if !bytes.Contains([]byte(script), []byte("--enhance")) {
		t.Fatalf("completion missing v2.7 options: %s", script)
	}
	if !bytes.Contains([]byte(script), []byte("--index")) || !bytes.Contains([]byte(script), []byte("--search")) {
		t.Fatalf("completion missing v2.8 options: %s", script)
	}
	if !bytes.Contains([]byte(script), []byte("--schema")) || !bytes.Contains([]byte(script), []byte("--tables")) {
		t.Fatalf("completion missing v2.9 options: %s", script)
	}
	if !bytes.Contains([]byte(script), []byte("--models")) || !bytes.Contains([]byte(script), []byte("--model-install")) {
		t.Fatalf("completion missing v2.10 options: %s", script)
	}
	if !bytes.Contains([]byte(script), []byte("--preset-save")) || !bytes.Contains([]byte(script), []byte("--watch-folder")) {
		t.Fatalf("completion missing v2.11 options: %s", script)
	}
	if !bytes.Contains([]byte(script), []byte("--summarize")) || !bytes.Contains([]byte(script), []byte("--ask")) || !bytes.Contains([]byte(script), []byte("--compare")) {
		t.Fatalf("completion missing v3.0 options: %s", script)
	}
	if !bytes.Contains([]byte(script), []byte("--sensitive")) || !bytes.Contains([]byte(script), []byte("--redact")) {
		t.Fatalf("completion missing v3.1 options: %s", script)
	}
	if !bytes.Contains([]byte(script), []byte("--manifest")) || !bytes.Contains([]byte(script), []byte("--verify-manifest")) {
		t.Fatalf("completion missing v3.2 options: %s", script)
	}
	if !bytes.Contains([]byte(script), []byte("--quality")) || !bytes.Contains([]byte(script), []byte("--min-quality")) {
		t.Fatalf("completion missing v3.3 options: %s", script)
	}
	if !bytes.Contains([]byte(script), []byte("--stdin")) || !bytes.Contains([]byte(script), []byte("--stdin-name")) || !bytes.Contains([]byte(script), []byte("--jobs")) {
		t.Fatalf("completion missing v4.0 options: %s", script)
	}
}

func TestStdinTextPipeline(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--stdin", "--stdin-name", "notes.txt", "--stdout"}, strings.NewReader("piped private text"), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "piped private text") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestParallelDirectoryExtractionPreservesOrder(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"c.txt", "a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(strings.TrimSuffix(name, ".txt")), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--jobs", "3", "--format", "json", "--stdout", root}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("run code = %d, stderr = %q", code, stderr.String())
	}
	var payload struct {
		Documents []struct {
			Source string `json:"source"`
			Text   string `json:"text"`
		} `json:"documents"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		t.Fatalf("decode output: %v\n%s", err, stdout.String())
	}
	if len(payload.Documents) != 3 || payload.Documents[0].Text != "a" || payload.Documents[1].Text != "b" || payload.Documents[2].Text != "c" {
		t.Fatalf("documents = %#v", payload.Documents)
	}
}

func TestDirectURLRequiresHTTPS(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--stdout", "http://example.com/report.pdf"}, strings.NewReader(""), &stdout, &stderr); code == 0 {
		t.Fatal("run accepted an insecure remote URL")
	}
	if !strings.Contains(stderr.String(), "requires an https URL") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestDirectHTTPSInputUsesRemotePipeline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "remote.txt")
	if err := os.WriteFile(path, []byte("remote document"), 0600); err != nil {
		t.Fatal(err)
	}
	previous := fetchRemoteInput
	fetchRemoteInput = func(context.Context, string) (remoteinput.Download, error) {
		return remoteinput.Download{Path: path, Source: "https://example.com/final.txt"}, nil
	}
	t.Cleanup(func() { fetchRemoteInput = previous })

	var stdout, stderr bytes.Buffer
	if code := run([]string{"--format", "json", "--stdout", "https://example.com/input.txt"}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("run code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"source": "https://example.com/final.txt"`) || !strings.Contains(stdout.String(), `"text": "remote document"`) {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestJobsRejectsSingleFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "one.txt")
	if err := os.WriteFile(path, []byte("one"), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--jobs", "2", "--stdout", path}, strings.NewReader(""), &stdout, &stderr); code == 0 {
		t.Fatal("run accepted --jobs for a file")
	}
	if !strings.Contains(stderr.String(), "requires a directory") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestQualityReportAndThreshold(t *testing.T) {
	root := t.TempDir()
	clean := filepath.Join(root, "clean.txt")
	bad := filepath.Join(root, "bad.txt")
	if err := os.WriteFile(clean, []byte("This is a complete and readable extraction with useful words and clear sentences."), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte("r3v3nu3 \xef\xbf\xbd \x00 x x x x x"), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--quality", "--min-quality", "80", "--format", "json", "--stdout", clean}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), `"overall_score"`) {
		t.Fatalf("clean code = %d, stdout = %q, stderr = %q", code, stdout.String(), stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"--quality", "--min-quality", "80", "--stdout", bad}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "below required") {
		t.Fatalf("bad code = %d, stderr = %q", code, stderr.String())
	}
}

func TestManifestCreateVerifyAndDetectChange(t *testing.T) {
	root := t.TempDir()
	input := filepath.Join(root, "input.txt")
	output := filepath.Join(root, "output.txt")
	receipt := filepath.Join(root, "receipt.json")
	if err := os.WriteFile(input, []byte("verifiable source"), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--output", output, "--manifest", receipt, input}, &stdout, &stderr); code != 0 {
		t.Fatalf("create code = %d, stderr = %q", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"--verify-manifest", receipt}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "Manifest valid") {
		t.Fatalf("verify code = %d, stdout = %q, stderr = %q", code, stdout.String(), stderr.String())
	}
	if err := os.WriteFile(input, []byte("modified source"), 0600); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"--verify-manifest", receipt}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "input changed") {
		t.Fatalf("changed verify code = %d, stderr = %q", code, stderr.String())
	}
}

func TestSensitiveScanAndRedaction(t *testing.T) {
	path := filepath.Join(t.TempDir(), "contact.txt")
	if err := os.WriteFile(path, []byte("Email alice@example.com or call 212-555-0199."), 0600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--sensitive", "--format", "json", "--stdout", path}, &stdout, &stderr); code != 0 {
		t.Fatalf("scan code = %d, stderr = %q", code, stderr.String())
	}
	if strings.Contains(stdout.String(), "alice@example.com") || !strings.Contains(stdout.String(), `"count": 2`) {
		t.Fatalf("unsafe or incomplete scan output: %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"--redact", "--sensitive-types", "email", "--stdout", path}, &stdout, &stderr); code != 0 {
		t.Fatalf("redact code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "[REDACTED:EMAIL]") || !strings.Contains(stdout.String(), "212-555-0199") {
		t.Fatalf("redacted output = %q", stdout.String())
	}
}

func TestPrivateIntelligenceCommands(t *testing.T) {
	root := t.TempDir()
	report := filepath.Join(root, "report.txt")
	revised := filepath.Join(root, "revised.txt")
	if err := os.WriteFile(report, []byte("Revenue grew from subscriptions.\nPayment is due in thirty days.\nThe office chairs are blue."), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(revised, []byte("Revenue grew from renewals.\nPayment is due in forty days."), 0600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"summary", []string{"--summarize", "--sentences", "2", "--stdout", report}, "report.txt"},
		{"question", []string{"--ask", "When is payment due?", "--format", "json", "--stdout", report}, `"mode": "question"`},
		{"comparison", []string{"--compare", revised, "--format", "json", "--stdout", report}, `"similarity"`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(test.args, &stdout, &stderr); code != 0 {
				t.Fatalf("Run() code = %d, stderr = %q", code, stderr.String())
			}
			if !strings.Contains(stdout.String(), test.want) {
				t.Fatalf("stdout = %q, want %q", stdout.String(), test.want)
			}
		})
	}
}

func TestPrivateIntelligenceRejectsConflictingModes(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--summarize", "--ask", "question", "report.pdf"}, &stdout, &stderr); code == 0 {
		t.Fatal("Run() accepted conflicting intelligence modes")
	}
	if !strings.Contains(stderr.String(), "choose only one") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestPresetSaveAndRunWorkflow(t *testing.T) {
	previous := defaultPresetStore
	store := automation.PresetStore{Root: t.TempDir()}
	defaultPresetStore = func() (automation.PresetStore, error) { return store, nil }
	t.Cleanup(func() { defaultPresetStore = previous })

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--preset-save", "research", "--format", "json", "--stdout"}, &stdout, &stderr); code != 0 {
		t.Fatalf("save code = %d, stderr = %q", code, stderr.String())
	}
	path := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(path, []byte("preset result"), 0600); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"--preset-run", "research", path}, &stdout, &stderr); code != 0 {
		t.Fatalf("run code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"preset result"`) {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestWatchFolderOnceWritesAndSkipsOutput(t *testing.T) {
	root := t.TempDir()
	output := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("automated result"), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	args := []string{"--watch-folder", root, "--output-dir", output, "--once", "--format", "json"}
	if code := Run(args, &stdout, &stderr); code != 0 {
		t.Fatalf("first code = %d, stderr = %q", code, stderr.String())
	}
	data, err := os.ReadFile(filepath.Join(output, "notes.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "automated result") {
		t.Fatalf("output = %q", data)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(args, &stdout, &stderr); code != 0 {
		t.Fatalf("second code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "0 processed, 1 unchanged") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestModelsListsBundledPack(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--models"}, &stdout, &stderr); code != 0 {
		t.Fatalf("Run() code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "builtin-latin") || !strings.Contains(stdout.String(), "languages=") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestLocalIndexAndSearchWorkflow(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "contract.txt"), []byte("Payment terms are thirty days after invoice."), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "report.md"), []byte("Quarterly revenue increased."), 0600); err != nil {
		t.Fatal(err)
	}
	library := filepath.Join(t.TempDir(), "library.json")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--index", "--library", library, root}, &stdout, &stderr); code != 0 {
		t.Fatalf("index code = %d, stderr = %q", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"--search", "payment terms", "--library", library, "--format", "json"}, &stdout, &stderr); code != 0 {
		t.Fatalf("search code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "contract.txt") || strings.Contains(stdout.String(), "report.md") {
		t.Fatalf("search output = %q", stdout.String())
	}
}

func TestStructuredInvoiceWorkflow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invoice.txt")
	if err := os.WriteFile(path, []byte("Acme Ltd\nInvoice Number: INV-77\nTotal: $42.00"), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--schema", "invoice", "--format", "json", "--stdout", path}, &stdout, &stderr); code != 0 {
		t.Fatalf("Run() code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"invoice_number"`) || !strings.Contains(stdout.String(), "INV-77") || !strings.Contains(stdout.String(), "$42.00") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestStructuredTableCSVWorkflow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "table.txt")
	if err := os.WriteFile(path, []byte("Item  Qty  Price\nPen  2  3.00\nBook  1  9.00"), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--tables", "--format", "csv", "--stdout", path}, &stdout, &stderr); code != 0 {
		t.Fatalf("Run() code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Pen") || !strings.Contains(stdout.String(), "Book") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestExplicitPDFRejectsNonPDF(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(path, []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--pdf", path}, &stdout, &stderr); code == 0 {
		t.Fatalf("Run() accepted text as PDF")
	}
	if !bytes.Contains(stderr.Bytes(), []byte("--pdf requires a PDF")) {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestRejectsConflictingExplicitModes(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--image", "--pdf", "anything.pdf"}, &stdout, &stderr); code == 0 {
		t.Fatal("Run() accepted conflicting modes")
	}
}

func TestRejectsInvalidLayout(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--layout", "visual", "anything.pdf"}, &stdout, &stderr); code == 0 {
		t.Fatal("Run() accepted invalid layout")
	}
}

func TestScreenRejectsFileModes(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--screen", "--pdf"}, &stdout, &stderr); code == 0 {
		t.Fatal("Run() accepted --screen with --pdf")
	}
	if !bytes.Contains(stderr.Bytes(), []byte("--screen cannot be combined")) {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestScreenRejectsFilename(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--screen", "document.png"}, &stdout, &stderr); code == 0 {
		t.Fatal("Run() accepted a filename with --screen")
	}
	if !bytes.Contains(stderr.Bytes(), []byte("does not accept a filename")) {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestWatchRejectsFilename(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--watch", "document.png"}, &stdout, &stderr); code == 0 {
		t.Fatal("Run() accepted a filename with --watch")
	}
	if !bytes.Contains(stderr.Bytes(), []byte("--watch does not accept a filename")) {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestWatchRejectsFileModes(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--watch", "--pdf"}, &stdout, &stderr); code == 0 {
		t.Fatal("Run() accepted --watch with --pdf")
	}
	if !bytes.Contains(stderr.Bytes(), []byte("--watch cannot be combined")) {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestClipboardRejectsFilename(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--clipboard", "document.png"}, &stdout, &stderr); code == 0 {
		t.Fatal("Run() accepted a filename with --clipboard")
	}
	if !bytes.Contains(stderr.Bytes(), []byte("--clipboard does not accept a filename")) {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestClipboardRejectsFileModes(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--clipboard", "--pdf"}, &stdout, &stderr); code == 0 {
		t.Fatal("Run() accepted --clipboard with --pdf")
	}
	if !bytes.Contains(stderr.Bytes(), []byte("--clipboard cannot be combined")) {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestAutoRendersClipboardTextAsStructuredOutput(t *testing.T) {
	previous := readClipboardSnapshot
	readClipboardSnapshot = func(context.Context) (clipboard.Snapshot, error) {
		return clipboard.Snapshot{Text: "first paragraph\n\nsecond paragraph"}, nil
	}
	t.Cleanup(func() { readClipboardSnapshot = previous })

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--auto", "--format", "json", "--stdout"}, &stdout, &stderr); code != 0 {
		t.Fatalf("Run() code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"source": "clipboard.txt"`) || !strings.Contains(stdout.String(), "second paragraph") {
		t.Fatalf("stdout = %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "Auto-detected clipboard text") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestAutoProcessesClipboardFilePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clipboard-notes.txt")
	if err := os.WriteFile(path, []byte("universal input works"), 0600); err != nil {
		t.Fatal(err)
	}
	previous := readClipboardSnapshot
	readClipboardSnapshot = func(context.Context) (clipboard.Snapshot, error) {
		return clipboard.Snapshot{Text: `"` + path + `"`}, nil
	}
	t.Cleanup(func() { readClipboardSnapshot = previous })

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--auto", "--stdout"}, &stdout, &stderr); code != 0 {
		t.Fatalf("Run() code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "universal input works") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestAutoRejectsSensitiveClipboard(t *testing.T) {
	previous := readClipboardSnapshot
	readClipboardSnapshot = func(context.Context) (clipboard.Snapshot, error) {
		return clipboard.Snapshot{Sensitive: true}, nil
	}
	t.Cleanup(func() { readClipboardSnapshot = previous })

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--auto"}, &stdout, &stderr); code == 0 {
		t.Fatal("Run() processed sensitive clipboard content")
	}
	if !strings.Contains(stderr.String(), "refusing to process sensitive") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestAutoRejectsFilename(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--auto", "document.pdf"}, &stdout, &stderr); code == 0 {
		t.Fatal("Run() accepted a filename with --auto")
	}
	if !strings.Contains(stderr.String(), "--auto reads from the clipboard") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunScreenCaptureExtractsAndDeletesTemporaryImage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "screen.png")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 20, 10))
	img.Set(0, 0, color.White)
	if err := png.Encode(file, img); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	previousCapture := captureScreen
	captureScreen = func(context.Context) (screencapture.Result, error) {
		return screencapture.Result{Path: path, Width: 20, Height: 10}, nil
	}
	t.Cleanup(func() { captureScreen = previousCapture })

	reg := registry.New()
	imageParser := ocr.NewParserWithRunner(screenOCRRunner{text: "hello from screen"})
	if err := reg.Register(imageParser.FileType(), imageParser); err != nil {
		t.Fatal(err)
	}
	app := application.New(reg, &realClipboard{})
	var stdout, stderr bytes.Buffer
	code := runScreenCapture(context.Background(), app, &realClipboard{}, clipoutput.Text, 0, "", true, false,
		parser.Selection{Layout: "plain"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("runScreenCapture() = %d, stderr = %q", code, stderr.String())
	}
	if !bytes.Contains(stdout.Bytes(), []byte("hello from screen")) {
		t.Fatalf("stdout = %q", stdout.String())
	}
	if !bytes.Contains(stderr.Bytes(), []byte("Captured 20 × 10")) || !bytes.Contains(stderr.Bytes(), []byte("Recognized 3 words")) {
		t.Fatalf("stderr = %q", stderr.String())
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("temporary screenshot still exists: %v", err)
	}
}
