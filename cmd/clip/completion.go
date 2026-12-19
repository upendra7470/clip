package main

import (
	"fmt"
	"strings"
)

const usageLine = "Usage: clip [options] <file | directory | HTTPS URL> [range]"

func completionScript(shell string) (string, error) {
	flags := "convert scan inspect search index redact watch doctor update rollback --cache --stream --offline --convert-batch --convert --conversions --help --help-all --version --list --inspect --ocr-status --models --model-install --model-use --model-remove --presets --preset-save --preset-run --preset-delete --watch-folder --output-dir --once --interval --summarize --ask --compare --sentences --sensitive --redact --sensitive-types --manifest --verify-manifest --quality --min-quality --stdin --stdin-name --jobs --smart --enhance --image --pdf --screen --review --rich --make-searchable --watch --clipboard --auto --index --search --library --limit --schema --tables --layout --format --chunks --output --stdout --recursive --lang --completion"
	switch strings.ToLower(shell) {
	case "bash":
		return "_clip() { COMPREPLY=( $(compgen -W '" + flags + "' -- \"${COMP_WORDS[COMP_CWORD]}\") ); }\ncomplete -F _clip clip\n", nil
	case "zsh":
		return "#compdef clip\n_arguments '*:file:_files' '" + strings.ReplaceAll(flags, " ", "' '") + "'\n", nil
	case "fish":
		var result strings.Builder
		for _, value := range strings.Fields(flags) {
			if !strings.HasPrefix(value, "--") {
				fmt.Fprintf(&result, "complete -c clip -a %s\n", value)
				continue
			}
			fmt.Fprintf(&result, "complete -c clip -l %s\n", strings.TrimPrefix(value, "--"))
		}
		return result.String(), nil
	case "powershell":
		return "Register-ArgumentCompleter -Native -CommandName clip -ScriptBlock { param($wordToComplete) @('" + strings.ReplaceAll(flags, " ", "','") + "') | Where-Object { $_ -like \"$wordToComplete*\" } }\n", nil
	default:
		return "", fmt.Errorf("unsupported shell %q", shell)
	}
}
