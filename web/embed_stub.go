//go:build !embedweb

package web

import (
	"errors"
	"io/fs"
)

// ErrNotEmbedded is returned when the binary was built without -tags embedweb.
var ErrNotEmbedded = errors.New("web UI assets not embedded (build with -tags embedweb after make web-check)")

// DistFS returns ErrNotEmbedded when built without the embedweb build tag.
func DistFS() (fs.FS, error) {
	return nil, ErrNotEmbedded
}

// Embedded reports whether the compiled frontend bundle is linked into this binary.
func Embedded() bool {
	return false
}
