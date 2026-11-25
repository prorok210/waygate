//go:build !unix

package agent

const openNoFollow = 0

func isSymlinkOpenErr(error) bool {
	return false
}
