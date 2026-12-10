package main

import (
	"bytes"
	"io"
	"reflect"
	"testing"
)

func TestConversionDispatch(t *testing.T) {
	original := conversionRunner
	defer func() { conversionRunner = original }()
	var received []string
	conversionRunner = func(args []string, stdout, stderr io.Writer) int {
		received = args
		return 7
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--convert", "my exam.pdf", "to", "my exam.docx"}, &stdout, &stderr); code != 7 {
		t.Fatalf("expected engine status, got %d", code)
	}
	if !reflect.DeepEqual(received, []string{"--convert", "my exam.pdf", "to", "my exam.docx"}) {
		t.Fatalf("filenames were not preserved: %v", received)
	}
	if code := Run([]string{"--convert", "x.pdf", "x.docx"}, &stdout, &stderr); code != 1 {
		t.Fatalf("invalid syntax accepted: %d", code)
	}
	if code := Run([]string{"--conversions"}, &stdout, &stderr); code != 7 {
		t.Fatalf("format list was not delegated: %d", code)
	}
}
