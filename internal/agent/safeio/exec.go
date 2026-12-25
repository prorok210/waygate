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
	maxTextFileBusyAttempts   = 6
	initialTextFileBusyDelay  = 5 * time.Millisecond
)

// RetryTextFileBusy retries fn on transient Unix ETXTBSY errors caused by a concurrent
// fork/exec inheriting a freshly-written executable's writable file descriptor (Go issue #22315).
// Because ETXTBSY fails before execve starts the child process, retrying is side-effect-free.
func RetryTextFileBusy(ctx context.Context, fn func() error) error {
	delay := initialTextFileBusyDelay
	for attempt := 0; ; attempt++ {
		err := fn()
		if err == nil || !IsTextFileBusyErr(err) || attempt >= maxTextFileBusyAttempts-1 {
			return err
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return err
		case <-timer.C:
		}
		delay *= 2
	}
}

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

	var out limitedBuffer
	out.limit = maxBoundedExecOutputBytes
	err := RetryTextFileBusy(runCtx, func() error {
		out.buf.Reset()
		//nolint:gosec // G204: bin and args are validated against strict executable, service-name, and symlink-checked path rules
		cmd := exec.CommandContext(runCtx, bin, args...)
		cmd.Stdout = &out
		cmd.Stderr = &out
		return cmd.Run()
	})
	return out.String(), err
}
