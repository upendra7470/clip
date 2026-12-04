package main

import (
	"fmt"
	"io"

	"github.com/upendra7470/clip/internal/selfupdate"
)

func runUpdate(args []string, stdout, stderr io.Writer) int {
	const usage = "Usage: clip update [--enable | --disable | --status]"
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(stdout, usage)
		return 0
	}

	var option string
	if len(args) == 1 {
		option = args[0]
	}
	if len(args) > 1 || (len(args) == 1 && option != "--enable" && option != "--disable" && option != "--status") {
		fmt.Fprintln(stderr, usage)
		return 2
	}

	state, err := selfupdate.LocalState()
	if err == nil {
		switch option {
		case "--enable", "--disable":
			err = state.SetEnabled(option == "--enable", version)
			if err == nil {
				printUpdateStatus(stdout, option == "--enable")
			}
		case "--status":
			var enabled bool
			enabled, err = state.Enabled()
			if err == nil {
				printUpdateStatus(stdout, enabled)
			}
		default:
			var tag string
			tag, err = state.Apply(version, false)
			if err == nil {
				if tag == "" {
					fmt.Fprintf(stdout, "Clip %s is up to date.\n", version)
				} else {
					fmt.Fprintf(stdout, "Updated Clip to %s.\n", tag)
				}
			}
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, "Clip update:", err)
		return 1
	}
	return 0
}

func printUpdateStatus(stdout io.Writer, enabled bool) {
	if enabled {
		fmt.Fprintln(stdout, "Clip automatic updates enabled.")
	} else {
		fmt.Fprintln(stdout, "Clip automatic updates disabled.")
	}
}

func startAutomaticUpdate(args []string) {
	if len(args) == 0 {
		return
	}
	switch args[0] {
	case "--help", "-h", "-help", "--version", "-version", "--completion", "-completion":
		return
	}
	state, err := selfupdate.LocalState()
	if err == nil {
		state.StartBackground(version)
	}
}

func runUpdateWorker() {
	state, err := selfupdate.LocalState()
	if err == nil {
		_, _ = state.Apply(version, true)
	}
}
