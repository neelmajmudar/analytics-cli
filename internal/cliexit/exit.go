// Package cliexit holds the typed exit-code sentinel shared between the
// command tree and the API client. Lives in its own package so both
// cmd/analytics-cli and internal/apiclient can depend on it without an
// import cycle.
package cliexit

import "fmt"

const (
	OK       = 0
	BadInput = 2
	Backend  = 3
	Auth     = 4
	NotFound = 5
	Network  = 7
)

// Error is the sentinel error returned from any subcommand or HTTP call
// that wants to set a specific process exit code. main() inspects this
// via errors.As and calls os.Exit with the embedded Code.
type Error struct {
	Code int
	Err  error
}

func (e *Error) Error() string {
	if e.Err == nil {
		return fmt.Sprintf("exit code %d", e.Code)
	}
	return e.Err.Error()
}

func (e *Error) Unwrap() error { return e.Err }

// New returns a new exit error with the given code and underlying error.
func New(code int, err error) *Error {
	return &Error{Code: code, Err: err}
}

// Newf returns a new exit error with a formatted message.
func Newf(code int, format string, args ...any) *Error {
	return &Error{Code: code, Err: fmt.Errorf(format, args...)}
}
