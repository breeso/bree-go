package bree

import (
	"fmt"
	"strings"
)

// ErrorCode says why an evaluation made no decision.
type ErrorCode string

// The error codes, with the HTTP status bree serve answers for each.
const (
	// InvalidRequest: the request itself was malformed, such as input that
	// is not JSON. 400.
	InvalidRequest ErrorCode = "invalid_request"
	// RuleNotFound: no rule has that name. 404.
	RuleNotFound ErrorCode = "rule_not_found"
	// TypesMismatch: the rule's Input or Output types changed since this
	// program was generated. Regenerate and rebuild. 409.
	TypesMismatch ErrorCode = "types_mismatch"
	// InvalidInput: the input does not fit the rule's Input type, or the
	// rule rejected a value with invalid(). Violations lists each problem.
	// 422.
	InvalidInput ErrorCode = "invalid_input"
	// InvalidOutput: the rule returned something that does not fit its
	// Output type. 500.
	InvalidOutput ErrorCode = "invalid_output"
	// RuleError: the rule raised an error, such as indexing nil. 500.
	RuleError ErrorCode = "rule_error"
	// ExecutionLimitExceeded: the rule ran past its step or time limit. 500.
	ExecutionLimitExceeded ErrorCode = "execution_limit_exceeded"
	// MemoryLimitExceeded: the rule allocated past its memory limit. 500.
	MemoryLimitExceeded ErrorCode = "memory_limit_exceeded"
)

// HTTPStatus is the status code that fits the error: 4xx when the caller
// sent something wrong, 5xx when the rule failed.
func (c ErrorCode) HTTPStatus() int {
	switch c {
	case InvalidRequest:
		return 400
	case RuleNotFound:
		return 404
	case TypesMismatch:
		return 409
	case InvalidInput:
		return 422
	default:
		return 500
	}
}

// Violation is one problem with the input: a field, as a dotted path with
// 0-based array indexes such as "service_limits.0.service", and what is
// wrong with it.
type Violation struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// Error is why an evaluation made no decision.
type Error struct {
	Code       ErrorCode   `json:"code"`
	Message    string      `json:"message"`
	Violations []Violation `json:"violations,omitempty"`
}

func (e *Error) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s", e.Code, e.Message)
	for _, v := range e.Violations {
		fmt.Fprintf(&b, "; %s: %s", v.Field, v.Message)
	}
	return b.String()
}

// Problem is something wrong with a file in the rules directory: a type
// error, a failed test, a rule whose types changed.
type Problem struct {
	File    string `json:"file"`
	Line    *int   `json:"line"`
	Message string `json:"message"`
}

func (p Problem) String() string {
	if p.Line != nil {
		return fmt.Sprintf("%s:%d: %s", p.File, *p.Line, p.Message)
	}
	if p.File == "" {
		return p.Message
	}
	return fmt.Sprintf("%s: %s", p.File, p.Message)
}

// LoadError is why rules could not be loaded, with every problem found.
type LoadError struct {
	Problems []Problem `json:"problems"`
	Message  string    `json:"message"`
}

func (e *LoadError) Error() string { return e.Message }
