//go:build !unix

package pki

const openNoFollow = 0

func isSymlinkOpenErr(error) bool {
	return false
}
