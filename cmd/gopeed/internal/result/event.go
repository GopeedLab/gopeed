// Package result defines CLI command events and their payloads.
package result

// A command yields zero or more Progress snapshots followed by exactly one
// Final. Final wraps the payload so a nil eval result also ends the stream.
type Event interface{ commandEvent() }

func (Progress) commandEvent() {}
func (Final) commandEvent()    {}

type Final struct{ Value any }

type Failure struct {
	Status string `json:"status"`
	Error  string `json:"error"`
}

func NewFailure(err error) Failure {
	return Failure{Status: "failed", Error: err.Error()}
}
