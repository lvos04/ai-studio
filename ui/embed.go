package ui

import (
	"embed"
	"io/fs"
)

//go:embed web
var content embed.FS

func FS() fs.FS {
	f, e := fs.Sub(content, "web")
	if e != nil {
		panic(e)
	}
	return f
}
