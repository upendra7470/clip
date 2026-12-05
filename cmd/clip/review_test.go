package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunReviewRejectsMultipleInputs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"--review", "--no-open", "one.png", "two.pdf"}, &stdout, &stderr)
	if code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "Usage: clip --review") {
		t.Fatalf("exit = %d, stdout = %q, stderr = %q", code, &stdout, &stderr)
	}
}
