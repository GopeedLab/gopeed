package httpclient

import "fmt"

// StatusError reports an unexpected HTTP response status.
type StatusError struct {
	Code int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("http request fail, code:%d", e.Code)
}

func (e *StatusError) TaskErrorCode() string {
	return fmt.Sprintf("http_%d", e.Code)
}
