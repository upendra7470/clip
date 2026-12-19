package main

import (
	"fmt"
	"strings"

	clipLayout "github.com/upendra7470/clip/internal/layout"
	clipoutput "github.com/upendra7470/clip/internal/output"
	"github.com/upendra7470/clip/internal/structured"
)

func (c *invocation) presets() int {
	presetCommands := 0
	if c.presetsFlag {
		presetCommands++
	}
	if c.presetSaveFlag != "" {
		presetCommands++
	}
	if c.presetRunFlag != "" {
		presetCommands++
	}
	if c.presetDeleteFlag != "" {
		presetCommands++
	}
	if presetCommands > 1 {
		fmt.Fprintln(c.stderr, "Error: choose only one preset command")
		return 1
	}
	store, err := defaultPresetStore()
	if err != nil {
		fmt.Fprintf(c.stderr, "Error: %v\n", err)
		return 1
	}
	switch {
	case c.presetsFlag:
		if len(c.flagSet.Args()) != 0 {
			fmt.Fprintln(c.stderr, "Error: --presets does not accept document inputs")
			return 1
		}
		presets, err := store.List()
		if err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		if len(presets) == 0 {
			fmt.Fprintln(c.stdout, "No saved presets.")
		} else {
			for _, preset := range presets {
				fmt.Fprintf(c.stdout, "%s  %s\n", preset.Name, strings.Join(preset.Args, " "))
			}
		}
	case c.presetSaveFlag != "":
		if len(c.flagSet.Args()) != 0 {
			fmt.Fprintln(c.stderr, "Error: --preset-save stores options and does not accept an input")
			return 1
		}
		if c.schemaValue != "" {
			if err := structured.ValidateSchema(c.schemaValue); err != nil {
				fmt.Fprintf(c.stderr, "Error: %v\n", err)
				return 1
			}
		}
		if _, err := clipoutput.ParseFormat(c.formatFlag); err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		if _, err := clipLayout.ParseMode(c.layoutFlag); err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		if err := validateOCRLanguage(c.languageFlag); err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		if c.chunkSize < 0 {
			fmt.Fprintln(c.stderr, "Error: --chunks must be zero or greater")
			return 1
		}
		args := buildPresetArgs(c.smartFlag, c.enhanceFlag, c.recursiveFlag, c.stdoutFlag, c.tablesFlag, c.formatFlag, c.chunkSize, c.layoutFlag, c.languageFlag, c.schemaValue)
		if err := store.Save(c.presetSaveFlag, args); err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		fmt.Fprintf(c.stdout, "✓ Saved preset %s: %s\n", c.presetSaveFlag, strings.Join(args, " "))
	case c.presetRunFlag != "":
		preset, err := store.Load(c.presetRunFlag)
		if err != nil {
			fmt.Fprintf(c.stderr, "Error: load preset: %v\n", err)
			return 1
		}
		args := append([]string(nil), preset.Args...)
		if c.offline {
			args = append([]string{"--offline"}, args...)
		}
		return run(append(args, c.flagSet.Args()...), c.stdin, c.stdout, c.stderr)
	case c.presetDeleteFlag != "":
		if len(c.flagSet.Args()) != 0 {
			fmt.Fprintln(c.stderr, "Error: --preset-delete does not accept document inputs")
			return 1
		}
		if err := store.Delete(c.presetDeleteFlag); err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		fmt.Fprintf(c.stdout, "✓ Deleted preset %s\n", c.presetDeleteFlag)
	}
	return 0
}
