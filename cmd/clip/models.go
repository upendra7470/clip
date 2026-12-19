package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/upendra7470/clip/internal/modelpacks"
	"github.com/upendra7470/clip/parsers/ocr"
)

func (c *invocation) models() int {
	modelCommands := 0
	if c.modelsFlag {
		modelCommands++
	}
	if c.modelInstallFlag != "" {
		modelCommands++
	}
	if c.modelUseFlag != "" {
		modelCommands++
	}
	if c.modelRemoveFlag != "" {
		modelCommands++
	}
	if modelCommands > 1 {
		fmt.Fprintln(c.stderr, "Error: choose only one model management command")
		return 1
	}
	if len(c.flagSet.Args()) != 0 {
		fmt.Fprintln(c.stderr, "Error: model management commands do not accept document inputs")
		return 1
	}
	manager, err := modelpacks.DefaultManager()
	if err != nil {
		fmt.Fprintf(c.stderr, "Error: %v\n", err)
		return 1
	}
	switch {
	case c.modelsFlag:
		packs, err := manager.List()
		if err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		fmt.Fprintln(c.stdout, "OCR model packs:")
		for _, pack := range packs {
			marker := " "
			if pack.Active {
				marker = "*"
			}
			fmt.Fprintf(c.stdout, "%s %s %s  languages=%s  scripts=%s\n", marker, pack.Manifest.Name, pack.Manifest.Version, strings.Join(pack.Manifest.Languages, ","), strings.Join(pack.Manifest.Scripts, ","))
		}
	case c.modelInstallFlag != "":
		ctx, cancel := context.WithTimeout(c.runContext, 5*time.Minute)
		defer cancel()
		manifest, err := manager.Install(ctx, c.modelInstallFlag)
		if err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		fmt.Fprintf(c.stdout, "✓ Installed OCR model pack %s %s\n", manifest.Name, manifest.Version)
	case c.modelUseFlag != "":
		if err := manager.Activate(c.modelUseFlag); err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		fmt.Fprintf(c.stdout, "✓ Active OCR model pack: %s\n", c.modelUseFlag)
	case c.modelRemoveFlag != "":
		if err := manager.Remove(c.modelRemoveFlag); err != nil {
			fmt.Fprintf(c.stderr, "Error: %v\n", err)
			return 1
		}
		fmt.Fprintf(c.stdout, "✓ Removed OCR model pack: %s\n", c.modelRemoveFlag)
	}
	return 0
}

func validateOCRLanguage(language string) error {
	if strings.EqualFold(language, "eng") {
		language = "en"
	}
	manager, err := modelpacks.DefaultManager()
	if err != nil {
		return err
	}
	if manager.Supports(language) || ocr.ExternalLanguage(language) != "" {
		return nil
	}
	return fmt.Errorf("no installed OCR model pack supports language %q; use --models to inspect available languages", language)
}
