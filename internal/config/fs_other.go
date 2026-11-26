//go:build !unix

package config

const openNoFollow = 0

func isSymlinkOpenErr(error) bool {
	return false
}
