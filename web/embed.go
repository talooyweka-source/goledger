// Package web contains the embedded single-page frontend.
package web

import (
	"embed"
	"io/fs"
)

//go:embed static
var embedded embed.FS

// FS returns the embedded assets rooted at the static directory.
func FS() fs.FS {
	rooted, err := fs.Sub(embedded, "static")
	if err != nil {
		panic(err)
	}
	return rooted
}
