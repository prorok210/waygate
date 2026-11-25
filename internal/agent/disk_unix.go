//go:build unix

package agent

import (
	"fmt"
	"syscall"
)

func statDiskDefault(path string) (usedBytes, totalBytes uint64, err error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0, fmt.Errorf("statfs %s: %w", path, err)
	}
	if st.Bsize <= 0 {
		return 0, 0, fmt.Errorf("statfs %s: non-positive block size", path)
	}
	bsize := uint64(st.Bsize)
	total := uint64(st.Blocks) * bsize
	free := uint64(st.Bfree) * bsize
	if free > total {
		free = total
	}
	return total - free, total, nil
}
