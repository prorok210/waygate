//go:build !unix

package main

const openNoFollow = 0

func isSymlinkOpenErr(error) bool {
	return false
}
