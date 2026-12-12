package fetcher

import (
	"errors"
	"fmt"
	"net"
	"syscall"
	"testing"
)

func TestWithCommonErrorCode(t *testing.T) {
	networkError := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
	for _, tc := range []struct {
		code string
		err  error
	}{
		{ErrorCodeDiskFull, fmt.Errorf("write output: %w", syscall.ENOSPC)},
		{ErrorCodeNetwork, fmt.Errorf("open connection: %w", networkError)},
	} {
		t.Run(tc.code, func(t *testing.T) {
			err := WithCommonErrorCode(tc.err)
			var coded CodedError
			if !errors.As(err, &coded) || coded.TaskErrorCode() != tc.code {
				t.Fatalf("error %v has no code %q", err, tc.code)
			}
			if !errors.Is(err, tc.err) || err.Error() != tc.err.Error() {
				t.Fatalf("error = %v, want original detail %v", err, tc.err)
			}
		})
	}
}
