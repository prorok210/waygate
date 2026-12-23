package safeio

import (
	"bytes"
	"context"
	"os/exec"
	"time"
)

const (
	defaultBoundedExecTimeout = 15 * time.Second
	maxBoundedExecOutputBytes = 64 << 10
)

type limitedBuffer struct {
	buf   bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	remaining := b.limit - b.buf.Len()
	if remaining > 0 {
		if len(p) > remaining {
			_, _ = b.buf.Write(p[:remaining])
		} else {
			_, _ = b.buf.Write(p)
		}
	}
	return len(p), nil
}

func (b *limitedBuffer) String() string {
	return b.buf.String()
}

// RunBoundedCommand executes bin with args under a timeout and bounded combined output buffer.
func RunBoundedCommand(ctx context.Context, timeout time.Duration, bin string, args ...string) (string, error) {
	if timeout <= 0 {
		timeout = defaultBoundedExecTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	//nolint:gosec // G204: bin and args are validated against strict executable, service-name, and symlink-checked path rules
	cmd := exec.CommandContext(runCtx, bin, args...)
	var out limitedBuffer
	out.limit = maxBoundedExecOutputBytes
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return out.String(), err
}
