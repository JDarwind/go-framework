package httpkit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
)

const jsonContentType = "application/json"

type Response struct {
	w           http.ResponseWriter
	r           *http.Request
	status      int
	contentType string
	displayRaw  bool
}

// envelope is the body of every JSON response: the three fields are always present.
type envelope struct {
	Status    bool   `json:"status"`
	Response  any    `json:"response"`
	RequestID string `json:"request_id"`
}

func NewResponse(w http.ResponseWriter, r *http.Request) *Response {
	// Without the middleware the response still gets its own request ID.
	if stateOf(r.Context()) == nil {
		r = r.WithContext(withState(r.Context(), &requestState{id: newRequestID()}))
	}
	w.Header().Set(requestIDHeader, RequestID(r.Context()))
	return &Response{
		w:           w,
		r:           r,
		status:      http.StatusOK,
		contentType: jsonContentType,
		displayRaw:  false,
	}
}

// Raw writes the payload as it is, without the envelope.
func (res *Response) Raw() *Response {
	res.displayRaw = true
	return res
}

// ContentType changes the content type; anything but application/json has no envelope.
func (res *Response) ContentType(ct string) *Response {
	res.contentType = ct
	return res
}

func (res *Response) Status(code int) *Response {
	res.status = code
	return res
}

func (res *Response) Header(key, value string) *Response {
	res.w.Header().Set(key, value)
	return res
}

func (res *Response) RemoveHeader(key string) *Response {
	res.w.Header().Del(key)
	return res
}

// Success writes data with the current status (200 by default).
func (res *Response) Success(data any) {
	if res.displayRaw || res.contentType != jsonContentType {
		res.writeRaw(res.status, data)
		return
	}
	code := res.status
	if code == http.StatusNoContent { // 204 cannot carry the envelope
		code, data = http.StatusOK, nil
	}
	res.writeEnvelope(code, data)
}

// Created answers 201 with the created object.
func (res *Response) Created(data any) { res.Status(http.StatusCreated).Success(data) }

// Accepted answers 202: the work continues in the background.
func (res *Response) Accepted() { res.Status(http.StatusAccepted).Success(nil) }

// NoContent answers 200 with a null response (delete, logout, …).
func (res *Response) NoContent() { res.Status(http.StatusOK).Success(nil) }

// Items answers with a closed list, one that is never paginated.
func (res *Response) Items(items any) {
	res.Success(map[string]any{"items": emptyIfNil(items)})
}

// Paginated answers with one page of a collection of total elements. Query the data
// with page.Clamp(total).Offset(), so that a page past the end returns the last one.
func (res *Response) Paginated(items any, page Page, total int) {
	page = page.Clamp(total)
	res.Success(map[string]any{
		"items": emptyIfNil(items),
		"pagination": pagination{
			Page:       page.Number,
			PageSize:   page.Size,
			TotalItems: total,
			TotalPages: page.TotalPages(total),
		},
	})
}

// Error writes a failure. err can be:
//   - an *Error (or an error wrapping one): its status, code, message and details;
//   - a string: the generic code of the status, with that message (below 500 only);
//   - any other error: the generic code of the status; the error itself is only logged.
//
// The status argument wins over the one of the *Error. Without a status of at least 400 it is 500.
func (res *Response) Error(err any, status ...int) {
	code := res.status
	if len(status) > 0 {
		code = status[0]
	}
	if code < http.StatusBadRequest {
		code = http.StatusInternalServerError
	}

	var e *Error
	cause, isError := err.(error)
	switch {
	case isError && errors.As(cause, &e) && e != nil:
		e = e.WithDetails(e.Details...)
		e.Status = e.statusOr(code, status)
		if cause != error(e) && e.Status >= http.StatusInternalServerError {
			setException(res.r.Context(), cause.Error())
		}
	default:
		e = genericError(code)
		if message, ok := err.(string); ok && code < http.StatusInternalServerError {
			e.Message = message
		} else if err != nil {
			setException(res.r.Context(), fmt.Sprint(err))
		}
	}
	setErrorCode(res.r.Context(), e.Code)

	if res.displayRaw || res.contentType != jsonContentType {
		var body any = e.Message
		switch err.(type) {
		case string, []byte:
			if e.Status < http.StatusInternalServerError {
				body = err
			}
		}
		res.writeRaw(e.Status, body)
		return
	}
	res.writeEnvelope(e.Status, e)
}

func (e *Error) statusOr(fallback int, explicit []int) int {
	if len(explicit) > 0 || e.Status < http.StatusBadRequest {
		return fallback
	}
	return e.Status
}

func (res *Response) writeEnvelope(code int, data any) {
	var body bytes.Buffer
	payload := envelope{Status: code >= 200 && code < 300, Response: data, RequestID: RequestID(res.r.Context())}
	// Encoded before the header is written, so a failure can still answer 500.
	if err := json.NewEncoder(&body).Encode(payload); err != nil {
		setException(res.r.Context(), err.Error())
		setErrorCode(res.r.Context(), ErrInternal.Code)
		body.Reset()
		code = http.StatusInternalServerError
		_ = json.NewEncoder(&body).Encode(envelope{Response: ErrInternal, RequestID: payload.RequestID})
	}
	res.w.Header().Set("Content-Type", jsonContentType)
	res.w.WriteHeader(code)
	_, _ = res.w.Write(body.Bytes())
}

func (res *Response) writeRaw(code int, v any) {
	res.w.Header().Set("Content-Type", res.contentType)
	res.w.WriteHeader(code)
	switch x := v.(type) {
	case []byte:
		_, _ = res.w.Write(x)
	case string:
		_, _ = res.w.Write([]byte(x))
	default:
		fmt.Fprint(res.w, v)
	}
}

// emptyIfNil keeps an empty list as [] instead of null.
func emptyIfNil(items any) any {
	v := reflect.ValueOf(items)
	if !v.IsValid() || (v.Kind() == reflect.Slice && v.IsNil()) {
		return []any{}
	}
	return items
}
