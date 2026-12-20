package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/upendra7470/clip/internal/converter"
	"github.com/upendra7470/clip/parsers/ocr"
)

func runDoctor(args []string, stdout, stderr io.Writer) int {
	fix := len(args) == 1 && args[0] == "--fix"
	if len(args) != 0 && !fix {
		fmt.Fprintln(stderr, "Usage: clip doctor [--fix]")
		return 2
	}
	fmt.Fprintf(stdout, "Clip: %s\n", version)
	if path, err := os.Executable(); err == nil {
		fmt.Fprintf(stdout, "Running executable: %s\n", path)
	}
	for _, name := range []string{"clip", "clip-ocr"} {
		if path, err := exec.LookPath(name); err == nil {
			fmt.Fprintf(stdout, "PATH resolves %s to: %s\n", name, path)
		}
	}
	if path, ok := ocr.Available(); ok {
		fmt.Fprintf(stdout, "OCR: ready (%s)\n", path)
	} else {
		fmt.Fprintln(stdout, "OCR: unavailable; install an official bundled Clip release for offline OCR")
	}
	if converter.Bundled() && os.Getenv("CLIP_PYTHON") == "" {
		if !fix {
			fmt.Fprintln(stdout, "Conversion: bundled (run clip doctor --fix to install or verify)")
			return 0
		}
		path, err := converter.Engine()
		if err != nil {
			fmt.Fprintln(stderr, "Check your user cache permissions and free space:", err)
			return 1
		}
		if err := exec.Command(path, "--conversions").Run(); err != nil {
			fmt.Fprintln(stderr, "Conversion self-test failed:", err)
			return 1
		}
		fmt.Fprintf(stdout, "Conversion: ready (bundled, %s)\n", path)
	} else if command := findConversionCommand(nil); command != nil {
		fmt.Fprintf(stdout, "Conversion: ready (%s)\n", command.Path)
	} else {
		if os.Getenv("CLIP_PYTHON") != "" {
			fmt.Fprintln(stdout, "Conversion: invalid CLIP_PYTHON override. Unset it or select a compatible interpreter.")
		} else {
			fmt.Fprintln(stdout, "Conversion: unavailable. Install a bundled release or select a Clip Python interpreter with CLIP_PYTHON.")
		}
		if fix {
			return 1
		}
	}
	return 0
}
