package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/upendra7470/clip/internal/converter"
)

// Tests replace the runner to check argument forwarding without an interpreter.
var conversionRunner = executeConversion

func runConversion(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprintln(stdout, "Usage: clip --convert INPUT to OUTPUT [--mode fast|balanced|layout] [--report]\nRun clip --conversions for supported formats. Existing files are never overwritten.")
		return 0
	}
	if len(args) < 3 || args[1] != "to" {
		fmt.Fprintln(stderr, "Usage: clip --convert INPUT to OUTPUT [--mode fast|balanced|layout] [--report] (quote filenames containing spaces)")
		return 1
	}
	return conversionRunner(append([]string{"--convert"}, args...), stdout, stderr)
}

func findConversionCommand(args []string) *exec.Cmd {
	if explicit := os.Getenv("CLIP_PYTHON"); explicit != "" {
		return conversionCommand(explicit, nil, args)
	}

	if converter.Bundled() {
		path, err := converter.Engine()
		if err != nil {
			return nil
		}
		return exec.Command(path, args...)
	}

	// An installed launcher can point into a virtual environment outside PATH.
	if launcher, err := exec.LookPath("clip-python"); err == nil {
		if resolved, err := filepath.EvalSymlinks(launcher); err == nil {
			name := "python"
			if runtime.GOOS == "windows" {
				name += ".exe"
			}
			path := filepath.Join(filepath.Dir(resolved), name)
			if command := conversionCommand(path, nil, args); command != nil {
				return command
			}
		}
	}

	for _, name := range []string{"python3", "python", "py"} {
		path, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		var prefix []string
		if name == "py" {
			prefix = []string{"-3"}
		}
		if command := conversionCommand(path, prefix, args); command != nil {
			return command
		}
	}
	return nil
}

func executeConversion(args []string, stdout, stderr io.Writer) int {
	command := findConversionCommand(args)
	if command == nil {
		if converter.Bundled() && os.Getenv("CLIP_PYTHON") == "" {
			fmt.Fprintln(stderr, "Cannot prepare the conversion engine. Run clip doctor --fix to diagnose the local cache.")
			return 1
		}
		if os.Getenv("CLIP_PYTHON") != "" {
			fmt.Fprintln(stderr, "CLIP_PYTHON failed its compatibility check. Unset it to use the bundled converter, or point it to a compatible Python environment.")
			return 1
		}
		fmt.Fprintln(stderr, "Conversion requires clip-ocr-python 0.2+ (0.x) on Python 3.11–3.13. Set CLIP_PYTHON to the virtual environment's Python executable. See docs/CONVERSION.md.")
		return 1
	}
	command.Stdout = stdout
	command.Stderr = stderr
	if err := command.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return exit.ExitCode()
		}
		fmt.Fprintf(stderr, "Could not launch conversion engine: %v\n", err)
		return 1
	}
	return 0
}

func conversionCommand(path string, prefix, args []string) *exec.Cmd {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	const probe = `import sys
from importlib.metadata import version
from packaging.version import Version
if not (3, 11) <= sys.version_info[:2] < (3, 14): raise SystemExit(1)
if not Version("0.2") <= Version(version("clip-ocr-python")) < Version("1"): raise SystemExit(1)
import clipocr.convert
`
	if err := exec.CommandContext(ctx, path, append(prefix, "-c", probe)...).Run(); err != nil {
		return nil
	}
	return exec.Command(path, append(append(prefix, "-m", "clipocr"), args...)...)
}
