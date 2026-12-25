//go:build !unix

package safeio

import "os"

const (
	OpenNoFollow = 0
	OpenNonBlock = 0
)

func IsSymlinkOpenErr(error) bool {
	return false
}

func IsTextFileBusyErr(error) bool {
	return false
}

func CheckNoHardLinks(os.FileInfo, string) error {
	return nil
}

func CheckFileOwner(os.FileInfo) error {
	return nil
}

func CheckDirOwner(os.FileInfo) error {
	return nil
}
