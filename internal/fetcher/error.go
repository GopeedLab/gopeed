package fetcher

import (
	"context"
	"errors"
	"net"
	"os"
)

const (
	ErrorCodeUnknown  = "unknown"
	ErrorCodeNetwork  = "network_error"
	ErrorCodeDiskFull = "disk_full"
)

// CodedError provides a stable code for the task API.
type CodedError interface {
	error
	TaskErrorCode() string
}

type codedError struct {
	error
	code string
}

func (e codedError) TaskErrorCode() string { return e.code }
func (e codedError) Unwrap() error         { return e.error }

// WithCommonErrorCode supplies a code for errors shared by multiple protocols.
func WithCommonErrorCode(err error) error {
	if err == nil {
		return nil
	}
	var coded CodedError
	if errors.As(err, &coded) {
		return err
	}

	var opError *net.OpError
	var dnsError *net.DNSError
	switch {
	case isDiskFull(err):
		return codedError{error: err, code: ErrorCodeDiskFull}
	case errors.As(err, &opError), errors.As(err, &dnsError),
		errors.Is(err, context.DeadlineExceeded), errors.Is(err, os.ErrDeadlineExceeded):
		return codedError{error: err, code: ErrorCodeNetwork}
	default:
		return err
	}
}
