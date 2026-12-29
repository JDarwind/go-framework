package httpkit

import "net/http"

// Error is the "response" object of a failed request. Clients branch on Code, never on Message.
type Error struct {
	Status  int      `json:"-"`
	Code    string   `json:"code"`
	Message string   `json:"message"`
	Details []Detail `json:"details"`
}

// Detail is a problem with one field. It never carries the submitted value.
type Detail struct {
	Field   string `json:"field"` // body.…, query.… or path.…
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Codes used in Detail.Code.
const (
	DetailRequired      = "required"
	DetailInvalidType   = "invalid_type"
	DetailInvalidFormat = "invalid_format"
	DetailTooShort      = "too_short"
	DetailTooLong       = "too_long"
	DetailOutOfRange    = "out_of_range"
	DetailInvalidChoice = "invalid_choice"
	DetailTooManyItems  = "too_many_items"
	DetailTooFewItems   = "too_few_items"
)

// NewError declares an application error. Code is snake_case and part of the API contract.
func NewError(status int, code, message string, details ...Detail) *Error {
	return &Error{Status: status, Code: code, Message: message, Details: append([]Detail{}, details...)}
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// WithDetails returns a copy carrying details.
func (e *Error) WithDetails(details ...Detail) *Error {
	return NewError(e.Status, e.Code, e.Message, details...)
}

// WithMessage returns a copy with another message.
func (e *Error) WithMessage(message string) *Error {
	return NewError(e.Status, e.Code, message, e.Details...)
}

// genericError is the fallback for a status without a more specific code.
func genericError(status int) *Error {
	for _, e := range []*Error{
		ErrBadRequest, ErrUnauthenticated, ErrForbidden, ErrNotFound, ErrMethodNotAllowed, ErrConflict,
		ErrPayloadTooLarge, ErrUnsupportedMediaType, ErrValidationFailed, ErrRateLimited,
		ErrInternal, ErrUpstream, ErrServiceUnavailable,
	} {
		if e.Status == status {
			return e.WithDetails()
		}
	}
	fallback := ErrBadRequest
	if status >= http.StatusInternalServerError {
		fallback = ErrInternal
	}
	e := fallback.WithDetails()
	e.Status = status
	return e
}
