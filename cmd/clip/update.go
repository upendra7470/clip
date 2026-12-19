package main

import (
	"fmt"
	"io"
	"time"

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
			err = showUpdateStatus(stdout, state)
		default:
			var tag string
			tag, err = state.Apply(version, false)
			if err == nil {
				if tag == "" {
					fmt.Fprintf(stdout, "Clip %s is up to date with published releases.\n", version)
				} else {
					fmt.Fprintf(stdout, "Updated Clip to %s. Run clip doctor --fix to check conversion.\n", tag)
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

func showUpdateStatus(stdout io.Writer, state selfupdate.State) error {
	enabled, err := state.Enabled()
	if err != nil {
		return err
	}
	result, err := state.LastResult()
	if err != nil {
		return err
	}
	printUpdateStatus(stdout, enabled)
	fmt.Fprintln(stdout, "Installed version:", version)
	if result.CheckedAt.IsZero() {
		fmt.Fprintln(stdout, "Last update check: none recorded")
		return nil
	}
	fmt.Fprintln(stdout, "Last update check:", result.CheckedAt.Format(time.RFC3339))
	switch {
	case result.Failure != "":
		fmt.Fprintf(stdout, "Last result: failed (%q)\n", result.Failure)
	case result.Installed != "":
		fmt.Fprintln(stdout, "Last result: installed", result.Installed)
	default:
		fmt.Fprintln(stdout, "Last result: up to date")
	}
	return nil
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

func runRollback(args []string, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		fmt.Fprintln(stderr, "Usage: clip rollback")
		return 2
	}
	state, err := selfupdate.LocalState()
	if err == nil {
		var tag string
		tag, err = state.Rollback(version)
		if tag != "" {
			fmt.Fprintf(stdout, "Restored Clip %s.\n", tag)
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, "Clip rollback:", err)
		return 1
	}
	return 0
}
