//go:build !unix

package crypto

const openNoFollow = 0

func isSymlinkOpenErr(error) bool {
	return false
}
