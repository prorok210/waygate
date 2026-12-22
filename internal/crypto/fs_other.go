//go:build !unix

package crypto

import "os"

const openNoFollow = 0

func isSymlinkOpenErr(error) bool {
	return false
}

func checkFileOwner(os.FileInfo) error {
	return nil
}

func checkDirOwner(os.FileInfo) error {
	return nil
}
