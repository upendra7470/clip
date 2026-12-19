package main

import (
	"os"

	"github.com/upendra7470/clip/internal/selfupdate"
)

// version is set at build time via -ldflags "-X main.version=<version>".
// Builds without injection (plain `go build`) report "dev".
var version = "dev"

func main() {
	args := os.Args[1:]
	if len(args) == 1 && args[0] == selfupdate.WorkerFlag {
		if offlineRequested(args) {
			return
		}
		runUpdateWorker()
		return
	}
	if !offlineRequested(args) && len(args) > 0 && args[0] != "update" && args[0] != "rollback" {
		startAutomaticUpdate(args)
	}
	os.Exit(Run(args, os.Stdout, os.Stderr))
}
