//go:build !unix

package server

const openNoFollow = 0

func isSymlinkOpenErr(error) bool {
	return false
}
