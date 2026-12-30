package vrassistant

import (
	"embed"
	"io/fs"
)

//go:embed ui/*
var embeddedUI embed.FS

// UI returns the embedded webview frontend filesystem rooted at ui/.
func UI() (fs.FS, error) {
	return fs.Sub(embeddedUI, "ui")
}
