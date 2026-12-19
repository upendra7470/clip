package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func offlineRequested(args []string) bool {
	return os.Getenv("CLIP_OFFLINE") == "1" || (len(args) > 0 && args[0] == "--offline")
}

// Translate verbs once so both command styles share the same validation.
func expandCommand(args []string) ([]string, error) {
	if len(args) < 2 {
		return args, nil
	}
	input := args[1]
	switch args[0] {
	case "scan", "inspect":
		flag := "--image"
		if args[0] == "inspect" {
			flag = "--inspect"
		}
		return append(append([]string{flag}, args[2:]...), "--", input), nil
	case "search":
		if strings.TrimSpace(input) == "" {
			return nil, fmt.Errorf("usage: clip search QUERY")
		}
		return append([]string{"--search", input}, args[2:]...), nil
	case "index":
		return append(append([]string{"--index"}, args[2:]...), "--", input), nil
	case "redact":
		if len(args) != 2 || strings.Contains(input, "://") {
			return nil, fmt.Errorf("usage: clip redact FILE (saves a redacted text copy)")
		}
		target := strings.TrimSuffix(input, filepath.Ext(input)) + ".redacted.txt"
		return []string{"--redact", "--output", target, "--", input}, nil
	case "watch":
		tail := args[2:]
		for _, arg := range tail {
			if arg == "--output-dir" || strings.HasPrefix(arg, "--output-dir=") {
				return append([]string{"--watch-folder", input}, tail...), nil
			}
		}
		root, err := filepath.Abs(input)
		if err != nil {
			return nil, err
		}
		return append([]string{"--watch-folder", input, "--output-dir", root + "-processed"}, tail...), nil
	}
	return args, nil
}
