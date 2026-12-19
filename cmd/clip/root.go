package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/upendra7470/clip/internal/application"
	"github.com/upendra7470/clip/internal/automation"
	"github.com/upendra7470/clip/internal/clipboard"
	clipoutput "github.com/upendra7470/clip/internal/output"
	"github.com/upendra7470/clip/internal/provenance"
	"github.com/upendra7470/clip/internal/registry"
	"github.com/upendra7470/clip/internal/remoteinput"
	"github.com/upendra7470/clip/internal/resolver"
	"github.com/upendra7470/clip/internal/screencapture"
	"github.com/upendra7470/clip/parsers/ocr"
)

var captureScreen = screencapture.Capture
var readClipboardSnapshot = clipboard.ReadSnapshot
var defaultPresetStore = automation.DefaultStore
var fetchRemoteInput = remoteinput.Fetch

func Run(args []string, stdout, stderr io.Writer) int {
	return run(args, os.Stdin, stdout, stderr)
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	runContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	offline := offlineRequested(args)
	if len(args) > 0 && args[0] == "--offline" {
		args = args[1:]
	}
	args, err := expandCommand(args)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if len(args) > 0 {
		if offline && (args[0] == "rollback" || (args[0] == "update" && len(args) == 1)) {
			fmt.Fprintln(stderr, "Offline mode blocks release downloads.")
			return 1
		}
		switch args[0] {
		case "--convert-batch":
			return conversionRunner(args, stdout, stderr)
		case "convert", "--convert":
			return runConversion(args[1:], stdout, stderr)
		case "--conversions":
			if len(args) != 1 {
				fmt.Fprintln(stderr, "Usage: clip --conversions")
				return 1
			}
			return conversionRunner(args, stdout, stderr)
		case "doctor":
			return runDoctor(args[1:], stdout, stderr)
		case "rollback":
			return runRollback(args[1:], stdout, stderr)
		case "update":
			return runUpdate(args[1:], stdout, stderr)
		case "--review", "-review":
			return runReview(args[1:], stdout, stderr)
		}
	}
	c := &invocation{offline: offline, runContext: runContext, stdin: stdin, stdout: stdout, stderr: stderr}
	c.flagSet = flag.NewFlagSet("clip", flag.ContinueOnError)
	c.flagSet.SetOutput(stderr)
	c.flagSet.Usage = func() { showBriefUsage(stderr) }
	c.bind(c.flagSet)
	if err := c.flagSet.Parse(args); err != nil {
		return 1
	}
	return c.execute()
}

type invocation struct {
	options
	offline              bool
	runContext           context.Context
	stdin                io.Reader
	stdout               io.Writer
	stderr               io.Writer
	flagSet              *flag.FlagSet
	schemaValue          string
	sensitiveTypes       map[string]bool
	intelligenceCommands int
	outputFormat         clipoutput.Format
	reg                  *registry.Registry
	fileResolver         *resolver.Resolver
	clipboardAdapter     *realClipboard
	app                  *application.Application
	inputArgs            []string
	remoteSource         string
}

func (c *invocation) execute() int {
	c.schemaValue = strings.ToLower(strings.TrimSpace(c.schemaFlag))

	if c.helpAllFlag {
		showAllOptions(c.stdout, c.flagSet)
		return 0
	}
	if c.helpFlag || c.hFlag {
		showHelp(c.stdout)
		return 0
	}

	if c.versionFlag {
		fmt.Fprintf(c.stdout, "clip v%s\n", version)
		return 0
	}
	if c.verifyManifestFlag != "" {
		if c.flagSet.NFlag() != 1 || len(c.flagSet.Args()) != 0 {
			fmt.Fprintln(c.stderr, "Error: --verify-manifest must be used by itself")
			return 1
		}
		result, verifyErr := provenance.Verify(c.verifyManifestFlag)
		if verifyErr != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", verifyErr)
			return 1
		}
		if !result.Valid {
			fmt.Fprintf(c.stderr, "✗ Manifest verification failed (%d item(s) checked)\n", result.Checked)
			for _, problem := range result.Problems {
				fmt.Fprintf(c.stderr, "  - %s\n", problem)
			}
			return 1
		}
		fmt.Fprintf(c.stdout, "✓ Manifest valid (%d item(s) checked)\n", result.Checked)
		return 0
	}

	if c.completionFlag != "" {
		script, err := completionScript(c.completionFlag)
		if err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		fmt.Fprint(c.stdout, script)
		return 0
	}
	if code := c.validateInput(); code != 0 {
		return code
	}
	if c.presetsFlag || c.presetSaveFlag != "" || c.presetRunFlag != "" || c.presetDeleteFlag != "" {
		return c.presets()
	}
	if c.modelsFlag || c.modelInstallFlag != "" || c.modelUseFlag != "" || c.modelRemoveFlag != "" {
		return c.models()
	}
	if code := c.validateOptions(); code != 0 {
		return code
	}
	if c.ocrStatus {
		if path, ok := ocr.Available(); ok {
			fmt.Fprintf(c.stdout, "Built-in OCR ready: %s\n", path)
			fmt.Fprintln(c.stdout, "Scanned PDF OCR ready: built in")
			return 0
		}
		fmt.Fprintln(c.stderr, "OCR unavailable: this development build does not contain the bundled OCR assets")
		return 1
	}
	return c.process()
}
