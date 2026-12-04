package main

import (
	"bytes"
	"testing"
)

func TestRunRoutesUpdateHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"update", "--help"}, &stdout, &stderr)
	const expected = "Usage: clip update [--enable | --disable | --status]\n"
	if code != 0 || stdout.String() != expected || stderr.Len() != 0 {
		t.Fatalf("exit = %d, stdout = %q, stderr = %q", code, &stdout, &stderr)
	}
}
