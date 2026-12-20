// SPDX-License-Identifier: Apache-2.0

// Package problem holds the error a handler answers with. It is written as application/problem+json
// with a stable code.
package problem

import (
	"encoding/json"
	"net/http"

	"github.com/ostendorf-cloud/burnlink/internal/api/gen"
)

// StatusByCode is the one table of HTTP statuses for the error codes of the contract. A test keeps
// it in step with the contract.
var StatusByCode = map[gen.ErrorCode]int{
	gen.NotFound:             http.StatusNotFound,
	gen.ValidationFailed:     http.StatusBadRequest,
	gen.OriginNotAllowed:     http.StatusForbidden,
	gen.UnsupportedMediaType: http.StatusUnsupportedMediaType,
	gen.PayloadTooLarge:      http.StatusRequestEntityTooLarge,
	gen.RateLimited:          http.StatusTooManyRequests,
	gen.Internal:             http.StatusInternalServerError,
}

// Error is an error with a stable code. A handler writes it with Write.
type Error struct {
	// Code is the stable, machine readable code from the contract.
	Code gen.ErrorCode
	// Title is a short, fixed text. It never holds internal details.
	Title string
	// StatusOverride replaces the status of the code when it is not zero.
	StatusOverride int
	// Detail is an optional fixed text for the person, safe to show.
	Detail string
	// Header holds extra response headers, for example Retry-After.
	Header http.Header
	// Err is the cause. It is logged and never sent.
	Err error
}

// Status is the HTTP status of the error.
func (e *Error) Status() int {
	if e.StatusOverride != 0 {
		return e.StatusOverride
	}
	return StatusByCode[e.Code]
}

// Error implements the error interface.
func (e *Error) Error() string {
	if e.Err != nil {
		return string(e.Code) + ": " + e.Title + ": " + e.Err.Error()
	}
	return string(e.Code) + ": " + e.Title
}

// Unwrap returns the cause.
func (e *Error) Unwrap() error { return e.Err }

// With returns a copy of e with a detail.
func (e *Error) With(detail string) *Error {
	c := *e
	c.Detail = detail
	return &c
}

// WithCause returns a copy of e that carries err as its cause.
func (e *Error) WithCause(err error) *Error {
	c := *e
	c.Err = err
	return &c
}

// The errors the handlers answer with.
var (
	ErrNotFound         = &Error{Code: gen.NotFound, Title: "The resource does not exist"}
	ErrNotAvailable     = &Error{Code: gen.NotFound, Title: "The secret is not available"}
	ErrValidation       = &Error{Code: gen.ValidationFailed, Title: "The request is not valid"}
	ErrCrossSite        = &Error{Code: gen.OriginNotAllowed, Title: "The request comes from another site"}
	ErrUnsupportedMedia = &Error{Code: gen.UnsupportedMediaType, Title: "The content type must be application/json"}
	ErrTooLarge         = &Error{Code: gen.PayloadTooLarge, Title: "The ciphertext is too large"}
	ErrRateLimited      = &Error{Code: gen.RateLimited, Title: "Too many requests"}
	ErrInternal         = &Error{Code: gen.Internal, Title: "The server failed to handle the request"}
	ErrNotReady         = &Error{Code: gen.Internal, StatusOverride: http.StatusServiceUnavailable, Title: "The service is not ready"}
)

// body is the JSON of an answer. The field order is fixed.
type body struct {
	Type   string        `json:"type"`
	Title  string        `json:"title"`
	Status int           `json:"status"`
	Detail string        `json:"detail,omitempty"`
	Code   gen.ErrorCode `json:"code"`
}

// Bytes returns the body of the answer for e. The same error always gives the same bytes: no
// request id and no time is part of it.
func Bytes(e *Error) []byte {
	out, err := json.Marshal(body{Type: "about:blank", Title: e.Title, Status: e.Status(), Detail: e.Detail, Code: e.Code})
	if err != nil {
		// The struct holds strings and an integer only.
		return []byte(`{"type":"about:blank","title":"Internal","status":500,"code":"internal"}`)
	}
	return append(out, '\n')
}

// Write answers with e. It never writes the cause.
func Write(w http.ResponseWriter, e *Error) {
	for name, values := range e.Header {
		for _, v := range values {
			w.Header().Add(name, v)
		}
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(e.Status())
	_, _ = w.Write(Bytes(e))
}
