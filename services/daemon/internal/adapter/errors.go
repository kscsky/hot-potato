package adapter

import (
	"errors"
	"fmt"
)

var (
	ErrExecutableNotFound = errors.New("agent CLI executable not found")
	ErrStart              = errors.New("agent CLI failed to start")
	ErrExit               = errors.New("agent CLI exited with a non-zero status")
	ErrInvalidHandoff     = errors.New("agent output is not a single valid handoff JSON")
	ErrInvalidInvocation  = errors.New("agent invocation produced no usable result")
	ErrTimeout            = errors.New("agent run timed out")
	ErrCancelled          = errors.New("agent run was cancelled")
)

type ExitError struct {
	Code       int
	StderrTail string
}

func (e *ExitError) Error() string {
	if e.StderrTail == "" {
		return fmt.Sprintf("%s: exit code %d", ErrExit, e.Code)
	}
	return fmt.Sprintf("%s: exit code %d: %s", ErrExit, e.Code, e.StderrTail)
}

func (e *ExitError) Unwrap() error {
	return ErrExit
}
