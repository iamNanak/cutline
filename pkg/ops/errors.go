package ops

import (
	"errors"
	"fmt"
)

// Code classifies an operation error so every transport can report it the
// same way (HTTP status, CLI exit code, MCP error text).
type Code string

const (
	CodeInvalidInput       Code = "invalid_input"       // the caller sent something wrong
	CodeNotFound           Code = "not_found"           // a project, clip, job… does not exist
	CodeFailedPrecondition Code = "failed_precondition" // not possible in the current state
	CodeUnavailable        Code = "unavailable"         // a needed tool or service is missing; try after fixing
	CodeInternal           Code = "internal"            // our bug
)

// Error is an operation error with a code and a message safe to show users.
type Error struct {
	Code    Code
	Message string
	Err     error // optional cause, for logs
}

func (e *Error) Error() string { return e.Message }

// Unwrap exposes the cause.
func (e *Error) Unwrap() error { return e.Err }

// Invalid reports bad input.
func Invalid(msg string) error { return &Error{Code: CodeInvalidInput, Message: msg} }

// NotFound reports a missing thing.
func NotFound(format string, args ...any) error {
	return &Error{Code: CodeNotFound, Message: fmt.Sprintf(format, args...)}
}

// FailedPrecondition reports an operation that cannot run in the current state.
func FailedPrecondition(format string, args ...any) error {
	return &Error{Code: CodeFailedPrecondition, Message: fmt.Sprintf(format, args...)}
}

// Unavailable reports a missing dependency (e.g. ffmpeg not installed).
func Unavailable(msg string, cause error) error {
	return &Error{Code: CodeUnavailable, Message: msg, Err: cause}
}

// CodeOf returns the code of err; errors that are not *Error are internal.
func CodeOf(err error) Code {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return CodeInternal
}

// PublicMessage returns text safe to show: the message of an *Error, or a
// generic line for anything else, so internal details do not leak.
func PublicMessage(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Message
	}
	return "internal error"
}
