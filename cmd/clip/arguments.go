package main

import "strings"

// Keep accepting filenames passed as multiple arguments, with an optional trailing range.
func getFilePathAndRangeFromArgs(args []string) (string, string) {
	if len(args) == 0 {
		return "", ""
	}

	if len(args) == 1 {
		return args[0], ""
	}

	lastArg := args[len(args)-1]
	if isRangeArgument(lastArg) {
		filename := strings.Join(args[:len(args)-1], " ")
		return filename, lastArg
	}

	filename := strings.Join(args, " ")
	return filename, ""
}

// isRangeArgument checks if an argument looks like a range specification.
// A valid range contains digits and optionally a dash (e.g., "5", "5-10", "1-", "-10").
func isRangeArgument(arg string) bool {
	arg = strings.Trim(arg, `"`)

	if arg == "" {
		return false
	}

	hasDigits := false
	hasOtherChars := false

	for _, c := range arg {
		if c >= '0' && c <= '9' {
			hasDigits = true
		} else if c == '-' {
			// dash is handled below
		} else if !isSpace(c) {
			hasOtherChars = true
		}
	}

	if !hasDigits {
		return false
	}

	// Count dashes - valid ranges have at most one dash
	dashCount := strings.Count(arg, "-")
	if dashCount > 1 {
		return false
	}

	// Check for open-ended ranges: "N-" or "-N"
	if dashCount == 1 {
		if arg[0] == '-' {
			// "-N" format - must have digits after the dash
			for _, c := range arg[1:] {
				if c >= '0' && c <= '9' {
					return true
				}
			}
			return false
		}
		if arg[len(arg)-1] == '-' {
			// "N-" format - must have digits before the dash
			for _, c := range arg[:len(arg)-1] {
				if c >= '0' && c <= '9' {
					return true
				}
			}
			return false
		}
	}

	if !hasOtherChars {
		return true
	}

	return false
}

// isSpace checks if a character is whitespace
func isSpace(c rune) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}
