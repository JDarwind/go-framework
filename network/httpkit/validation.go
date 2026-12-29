package httpkit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"reflect"
	"strconv"
	"strings"

	"github.com/go-playground/validator/v10"
)

// ValidationMessages overrides messages: field name (as in JSON) -> rule -> message.
type ValidationMessages interface {
	Messages() map[string]map[string]string
}

// MaxBodyBytes is the biggest request body ValidateRequest reads.
var MaxBodyBytes int64 = 1 << 20

var validate = newValidator()

func newValidator() *validator.Validate {
	v := validator.New()
	v.RegisterTagNameFunc(func(f reflect.StructField) string {
		for _, tag := range []string{"json", "query"} {
			if name, _, _ := strings.Cut(f.Tag.Get(tag), ","); name != "" && name != "-" {
				return name
			}
		}
		return strings.ToLower(f.Name)
	})
	return v
}

// ValidateRequest decodes the JSON body (not for GET and HEAD) and the `query` tags
// into req and validates it. It returns the value of req, or the error to pass to Response.Error.
func ValidateRequest[T any](r *http.Request, req *T) (any, *Error) {
	var details []Detail

	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		typeDetail, err := decodeBody(r, req)
		if err != nil {
			return nil, err
		}
		if typeDetail != nil {
			details = append(details, *typeDetail)
		}
	}

	details = append(details, bindQueryParams(r, req)...)

	if err := validate.Struct(req); err != nil {
		var invalid validator.ValidationErrors
		if !errors.As(err, &invalid) {
			return nil, ErrInternal.WithDetails()
		}
		details = append(details, validationDetails(r, req, invalid, details)...)
	}

	if len(details) > 0 {
		return nil, ErrValidationFailed.WithDetails(details...)
	}
	return any(*req), nil
}

// decodeBody returns a Detail for a value of the wrong type or shape, which is reported
// with the other field problems, and an Error when the body cannot be used at all.
func decodeBody(r *http.Request, dst any) (*Detail, *Error) {
	if r.Body == nil {
		return nil, nil
	}
	body, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, MaxBodyBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return nil, ErrPayloadTooLarge.WithDetails()
		}
		return nil, ErrBadRequest.WithDetails()
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, nil
	}
	if ct := r.Header.Get("Content-Type"); ct != "" {
		media, _, err := mime.ParseMediaType(ct)
		if err != nil || (media != jsonContentType && !strings.HasSuffix(media, "+json")) {
			return nil, ErrUnsupportedMediaType.WithDetails()
		}
	}
	if !json.Valid(body) {
		return nil, ErrMalformedJSON.WithDetails()
	}
	if err := json.Unmarshal(body, dst); err != nil {
		var wrongType *json.UnmarshalTypeError
		if errors.As(err, &wrongType) {
			field := strings.TrimSuffix("body."+wrongType.Field, ".")
			return &Detail{field, DetailInvalidType, typeMessage(wrongType.Type)}, nil
		}
		return &Detail{"body", DetailInvalidFormat, "Invalid format"}, nil
	}
	return nil, nil
}

func typeMessage(t reflect.Type) string {
	switch t.Kind() {
	case reflect.Bool:
		return "Must be a boolean"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "Must be an integer"
	case reflect.Float32, reflect.Float64:
		return "Must be a number"
	case reflect.String:
		return "Must be a string"
	case reflect.Slice, reflect.Array:
		return "Must be an array"
	default:
		return "Must be an object"
	}
}

func validationDetails(r *http.Request, req any, invalid validator.ValidationErrors, reported []Detail) []Detail {
	t := reflect.TypeOf(req).Elem()

	var custom map[string]map[string]string
	if m, ok := req.(ValidationMessages); ok {
		custom = m.Messages()
	}

	seen := map[string]bool{}
	for _, d := range reported {
		seen[d.Field] = true
	}

	var out []Detail
	for _, e := range invalid {
		name := e.Namespace()
		if t.Name() != "" {
			_, name, _ = strings.Cut(name, ".")
		}

		field := "body." + name
		if top, ok := t.FieldByName(e.StructField()); ok && name == e.Field() {
			tag := top.Tag.Get("query")
			isRead := r.Method == http.MethodGet || r.Method == http.MethodHead
			if tag != "" && (isRead || r.URL.Query().Has(tag)) {
				field = "query." + tag
			}
		}
		if seen[field] { // already reported as of the wrong type
			continue
		}

		code, message := ruleProblem(e)
		if msg, ok := custom[name][e.Tag()]; ok {
			message = msg
		}
		out = append(out, Detail{field, code, message})
	}
	return out
}

func ruleProblem(e validator.FieldError) (code, message string) {
	tag, param := e.Tag(), e.Param()
	switch {
	case strings.HasPrefix(tag, "required"):
		return DetailRequired, "This field is required"
	case tag == "email":
		return DetailInvalidFormat, "Enter a valid email address"
	case tag == "oneof":
		return DetailInvalidChoice, "Must be one of: " + strings.Join(strings.Fields(param), ", ")
	case tag == "eq" || tag == "ne":
		return DetailInvalidChoice, "Invalid choice"
	}

	words, lower := map[string]string{
		"min": "at least", "gte": "at least", "gt": "more than",
		"max": "at most", "lte": "at most", "lt": "less than",
		"len": "exactly",
	}[tag], tag == "min" || tag == "gte" || tag == "gt"
	if words == "" {
		return DetailInvalidFormat, "Invalid format"
	}

	switch e.Kind() {
	case reflect.String:
		if tag == "len" {
			n, _ := strconv.Atoi(param)
			lower = len([]rune(fmt.Sprint(e.Value()))) < n
		}
		if lower {
			return DetailTooShort, fmt.Sprintf("Must be %s %s characters", words, param)
		}
		return DetailTooLong, fmt.Sprintf("Must be %s %s characters", words, param)
	case reflect.Slice, reflect.Array, reflect.Map:
		if tag == "len" {
			n, _ := strconv.Atoi(param)
			lower = reflect.ValueOf(e.Value()).Len() < n
		}
		if lower {
			return DetailTooFewItems, fmt.Sprintf("Select %s %s items", words, param)
		}
		return DetailTooManyItems, fmt.Sprintf("Select %s %s items", words, param)
	default:
		if param == "" { // dates compared with the current time
			return DetailOutOfRange, "Outside the allowed range"
		}
		return DetailOutOfRange, fmt.Sprintf("Must be %s %s", words, param)
	}
}

func bindQueryParams(r *http.Request, dst any) []Detail {
	values := r.URL.Query()

	v := reflect.ValueOf(dst).Elem()
	if v.Kind() != reflect.Struct {
		return nil
	}
	t := v.Type()

	var details []Detail
	for i := 0; i < t.NumField(); i++ {
		tag := t.Field(i).Tag.Get("query")
		if tag == "" {
			continue
		}

		val := values.Get(tag)
		if val == "" {
			continue
		}

		f := v.Field(i)
		if !f.CanSet() {
			continue
		}

		var err error
		switch f.Kind() {
		case reflect.String:
			f.SetString(val)
		case reflect.Int:
			var n int
			if n, err = strconv.Atoi(val); err == nil {
				f.SetInt(int64(n))
			}
		case reflect.Bool:
			var b bool
			if b, err = strconv.ParseBool(val); err == nil {
				f.SetBool(b)
			}
		}
		if err != nil {
			details = append(details, Detail{"query." + tag, DetailInvalidType, typeMessage(f.Type())})
		}
	}
	return details
}
