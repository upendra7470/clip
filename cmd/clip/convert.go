package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
)

// Conversion uses the Python document engines. Keeping the existing Go binary
// as the entry point preserves `clip --convert INPUT to OUTPUT` on all platforms.
var conversionRunner = executeConversion

func runConversion(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprintln(stdout, "Usage: clip --convert INPUT to OUTPUT\nRun clip --conversions for supported formats. Existing files are never overwritten.")
		return 0
	}
	if len(args) != 3 || args[1] != "to" {
		fmt.Fprintln(stderr, "Usage: clip --convert INPUT to OUTPUT (quote filenames containing spaces)")
		return 1
	}
	return conversionRunner(append([]string{"--convert"}, args...), stdout, stderr)
}

func executeConversion(args []string, stdout, stderr io.Writer) int {
	var command *exec.Cmd
	if python := os.Getenv("CLIP_PYTHON"); python != "" {
		command = exec.Command(python, append([]string{"-m", "clipocr"}, args...)...)
	} else if launcher, err := exec.LookPath("clip-python"); err == nil {
		command = exec.Command(launcher, args...)
	} else {
		for _, name := range []string{"python3", "python", "py"} {
			path, err := exec.LookPath(name)
			if err != nil {
				continue
			}
			prefix := []string{}
			if name == "py" {
				prefix = append(prefix, "-3")
			}
			probe := exec.Command(path, append(prefix, "-c", "from clipocr.convert import convert")...)
			if probe.Run() == nil {
				command = exec.Command(path, append(append(prefix, "-m", "clipocr"), args...)...)
				break
			}
		}
	}
	if command == nil {
		fmt.Fprintln(stderr, "Conversion requires Clip's Python package (Python 3.11–3.13). Install it in a virtual environment and set CLIP_PYTHON to that environment's Python executable. See docs/CONVERSION.md.")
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
