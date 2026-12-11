package ods

import (
	"context"
	"reflect"
	"testing"
)

func TestODSXMLRows(t *testing.T) {
	const input = `<document xmlns:s="urn:oasis:names:tc:opendocument:xmlns:table:1.0" xmlns:t="urn:oasis:names:tc:opendocument:xmlns:text:1.0"><s:table-row s:number-rows-repeated="2"><s:table-cell s:number-columns-repeated="2"><t:p>A &amp; <t:span>B</t:span></t:p></s:table-cell></s:table-row></document>`
	rows, err := extractODSRows(context.Background(), input)
	if err != nil || !reflect.DeepEqual(rows, []string{"A & B, A & B", "A & B, A & B"}) {
		t.Fatalf("rows = %q, err = %v", rows, err)
	}
	if _, err := extractODSRows(context.Background(), input[:len(input)-2]); err == nil {
		t.Fatal("accepted malformed ODS XML")
	}
}
