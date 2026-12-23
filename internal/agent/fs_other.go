//go:build !unix

package agent

import "os"

const (
	openNoFollow = 0
	openNonBlock = 0
)

func isSymlinkOpenErr(error) bool {
	return false
}

func checkNoHardLinks(os.FileInfo, string) error {
	return nil
}
