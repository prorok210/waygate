//go:build embedweb

package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var rawDistFS embed.FS

// DistFS returns the embedded production TypeScript SPA bundle.
func DistFS() (fs.FS, error) {
	return fs.Sub(rawDistFS, "dist")
}

// Embedded reports whether the compiled frontend bundle is linked into this binary.
func Embedded() bool {
	return true
}
