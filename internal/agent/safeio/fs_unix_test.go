//go:build unix

package safeio

import (
	"context"
	"errors"
	"fmt"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVerifyOwnerUID(t *testing.T) {
	t.Parallel()
	require.NoError(t, verifyOwnerUID(1000, 1000, "file"))
	require.NoError(t, verifyOwnerUID(0, 1000, "file"))
	require.NoError(t, verifyOwnerUID(0, 0, "directory"))
	require.NoError(t, verifyOwnerUID(1001, -1, "file"))
	require.ErrorIs(t, verifyOwnerUID(1001, 1000, "file"), ErrInsecurePermissions)
	require.ErrorIs(t, verifyOwnerUID(1001, 1000, "directory"), ErrInsecurePermissions)
}

func TestRetryTextFileBusy(t *testing.T) {
	t.Parallel()

	require.True(t, IsTextFileBusyErr(syscall.ETXTBSY))
	require.True(t, IsTextFileBusyErr(fmt.Errorf("fork/exec: %w", syscall.ETXTBSY)))
	require.False(t, IsTextFileBusyErr(syscall.ENOENT))
	require.False(t, IsTextFileBusyErr(nil))

	attempts := 0
	err := RetryTextFileBusy(context.Background(), func() error {
		attempts++
		if attempts < 3 {
			return fmt.Errorf("fork/exec: %w", syscall.ETXTBSY)
		}
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, 3, attempts)

	otherErr := errors.New("boom")
	nonRetryAttempts := 0
	err = RetryTextFileBusy(context.Background(), func() error {
		nonRetryAttempts++
		return otherErr
	})
	require.ErrorIs(t, err, otherErr)
	require.Equal(t, 1, nonRetryAttempts)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cancelAttempts := 0
	err = RetryTextFileBusy(ctx, func() error {
		cancelAttempts++
		return syscall.ETXTBSY
	})
	require.ErrorIs(t, err, syscall.ETXTBSY)
	require.Equal(t, 1, cancelAttempts)
}
