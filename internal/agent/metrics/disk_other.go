//go:build !unix

package metrics

import "errors"

func statDiskDefault(string) (uint64, uint64, error) {
	return 0, 0, errors.New("disk statistics unsupported on this platform")
}
