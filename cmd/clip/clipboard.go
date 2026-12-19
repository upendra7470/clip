package main

import "github.com/upendra7470/clip/internal/clipboard"

// realClipboard adapts the clipboard package to the application.Clipboard interface.
type realClipboard struct{}

func (r *realClipboard) Copy(text string) error {
	return clipboard.Copy(text)
}

func (r *realClipboard) CopyRich(plainText, html string) error {
	return clipboard.CopyRich(plainText, html)
}
