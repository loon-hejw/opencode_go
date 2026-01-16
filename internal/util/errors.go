// Package util provides error types
package util

import (
	"fmt"
)

// NamedError is an error with a name for categorization
type NamedError struct {
	Name    string
	Message string
	Data    interface{}
	Cause   error
}

// Error implements the error interface
func (e *NamedError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Name, e.Message, e.Cause)
	}
	return fmt.Sprintf("%s: %s", e.Name, e.Message)
}

// Unwrap returns the underlying error
func (e *NamedError) Unwrap() error {
	return e.Cause
}

// NewError creates a new named error
func NewError(name, message string) *NamedError {
	return &NamedError{
		Name:    name,
		Message: message,
	}
}

// WrapError wraps an error with a name
func WrapError(name string, err error) *NamedError {
	return &NamedError{
		Name:    name,
		Message: err.Error(),
		Cause:   err,
	}
}

// WithData adds data to the error
func (e *NamedError) WithData(data interface{}) *NamedError {
	e.Data = data
	return e
}

// Common error types
var (
	ErrNotFound       = NewError("NOT_FOUND", "resource not found")
	ErrUnauthorized   = NewError("UNAUTHORIZED", "unauthorized")
	ErrForbidden      = NewError("FORBIDDEN", "forbidden")
	ErrInvalidInput   = NewError("INVALID_INPUT", "invalid input")
	ErrAlreadyExists  = NewError("ALREADY_EXISTS", "resource already exists")
	ErrInternal       = NewError("INTERNAL", "internal error")
)
