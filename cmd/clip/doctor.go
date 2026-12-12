package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/upendra7470/clip/parsers/ocr"
)

func runDoctor(args []string, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		fmt.Fprintln(stderr, "Usage: clip doctor")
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
	if command := findConversionCommand(nil); command != nil {
		fmt.Fprintf(stdout, "Conversion: ready (%s)\n", command.Path)
	} else {
		fmt.Fprintln(stdout, "Conversion: unavailable; install clip-ocr-python and set CLIP_PYTHON to its interpreter")
	}
	return 0
}
