package httpkit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

type body struct {
	Status    bool            `json:"status"`
	Response  json.RawMessage `json:"response"`
	RequestID string          `json:"request_id"`
}

func serve(t *testing.T, h http.HandlerFunc, r *http.Request) (int, body, string) {
	t.Helper()
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(NewLogger(&logs))
	defer slog.SetDefault(previous)

	if h == nil {
		h = func(http.ResponseWriter, *http.Request) {}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /x", h)
	mux.HandleFunc("POST /x", h)
	w := httptest.NewRecorder()
	r.Header.Set(requestIDHeader, "from-client")
	Instrument(mux).ServeHTTP(w, r)

	var b body
	var fields map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
		t.Fatalf("%v: %q", err, w.Body)
	}
	_ = json.Unmarshal(w.Body.Bytes(), &fields)
	uuid7 := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	if len(fields) != 3 || !uuid7.MatchString(b.RequestID) || w.Header().Get(requestIDHeader) != b.RequestID {
		t.Fatalf("bad envelope: %s", w.Body)
	}
	if b.Status != (w.Code < 300) {
		t.Fatalf("status %v with HTTP %d", b.Status, w.Code)
	}
	if !strings.Contains(logs.String(), `"request_id":"`+b.RequestID+`"`) {
		t.Fatalf("log without request_id: %s", logs.String())
	}
	return w.Code, b, logs.String()
}

func TestResponses(t *testing.T) {
	for name, c := range map[string]struct {
		h    func(*Response)
		code int
		want string
	}{
		"created":       {func(r *Response) { r.Created(map[string]int{"id": 1}) }, 201, `{"id":1}`},
		"204":           {func(r *Response) { r.Status(204).Success("x") }, 200, `null`},
		"no content":    {func(r *Response) { r.NoContent() }, 200, `null`},
		"empty items":   {func(r *Response) { r.Items([]int(nil)) }, 200, `{"items":[]}`},
		"last page":     {func(r *Response) { r.Paginated([]int{1}, Page{9, 10}, 11) }, 200, `{"items":[1],"pagination":{"page":2,"page_size":10,"total_items":11,"total_pages":2}}`},
		"app error":     {func(r *Response) { r.Error(SeatsExceeded(5)) }, 409, `{"code":"seats_exceeded","message":"This license has 5 seats","details":[]}`},
		"wrapped":       {func(r *Response) { r.Error(fmt.Errorf("x: %w", ErrNotFound)) }, 404, `{"code":"not_found","message":"Resource not found","details":[]}`},
		"string":        {func(r *Response) { r.Status(400).Error("nope") }, 400, `{"code":"bad_request","message":"nope","details":[]}`},
		"hidden error":  {func(r *Response) { r.Error(errors.New("sql secret")) }, 500, `{"code":"internal_error","message":"Something went wrong","details":[]}`},
		"bad data":      {func(r *Response) { r.Success(func() {}) }, 500, `{"code":"internal_error","message":"Something went wrong","details":[]}`},
		"panic":         {func(r *Response) { panic("boom") }, 500, `{"code":"internal_error","message":"Something went wrong","details":[]}`},
		"http.NotFound": {func(r *Response) { http.NotFound(r.w, r.r) }, 404, `{"code":"route_not_found","message":"Resource not found","details":[]}`},
	} {
		t.Run(name, func(t *testing.T) {
			code, b, _ := serve(t, func(w http.ResponseWriter, r *http.Request) { c.h(NewResponse(w, r)) },
				httptest.NewRequest("GET", "/x", nil))
			if code != c.code || string(b.Response) != c.want {
				t.Fatalf("%d %s", code, b.Response)
			}
		})
	}
}

func TestRouterErrorsAndLog(t *testing.T) {
	code, b, logs := serve(t, nil, httptest.NewRequest("GET", "/missing", nil))
	if code != 404 || !strings.Contains(string(b.Response), "route_not_found") {
		t.Fatalf("%d %s", code, b.Response)
	}
	for _, want := range []string{`"level":"warning"`, `"timestamp":`, `"user_id":null`, `"error_code":"route_not_found"`} {
		if !strings.Contains(logs, want) {
			t.Fatalf("missing %s in %s", want, logs)
		}
	}
	if code, b, _ = serve(t, nil, httptest.NewRequest("DELETE", "/x", nil)); code != 405 || !strings.Contains(string(b.Response), "method_not_allowed") {
		t.Fatalf("%d %s", code, b.Response)
	}
	if got := sanitize(`Key (email)=(a@b.it) value "pw"`); strings.Contains(got, "a@b.it") || strings.Contains(got, "pw") {
		t.Fatal(got)
	}
}

type input struct {
	Name  string `json:"name" validate:"required,min=3"`
	Email string `json:"email" validate:"omitempty,email"`
	Items []struct {
		Kind string `json:"kind" validate:"oneof=a b"`
	} `json:"items" validate:"max=1,dive"`
	Active bool `json:"active"`
	Limit  int  `query:"limit" validate:"lte=5"`
}

func TestValidateRequest(t *testing.T) {
	for _, c := range []struct {
		method, url, contentType, body string
		code                           string
		details                        []string
	}{
		{"POST", "/x", "application/json", `{"name":"ada"}`, "", nil},
		{"POST", "/x", "application/json", `{`, "malformed_json", nil},
		{"POST", "/x", "application/json", `{} {}`, "malformed_json", nil},
		{"POST", "/x", "text/plain", `{}`, "unsupported_media_type", nil},
		{"POST", "/x", "", `"` + strings.Repeat("a", 1<<20) + `"`, "payload_too_large", nil},
		{"POST", "/x?limit=9", "", `{"email":"no","active":"si","items":[{"kind":"z"},{"kind":"a"}]}`, "validation_failed",
			[]string{"body.active invalid_type", "body.name required", "body.email invalid_format", "body.items too_many_items", "query.limit out_of_range"}},
		{"POST", "/x", "", `{"name":"ab","items":[{"kind":"z"}]}`, "validation_failed",
			[]string{"body.name too_short", "body.items[0].kind invalid_choice"}},
		{"GET", "/x?limit=abc", "", "", "validation_failed", []string{"query.limit invalid_type", "body.name required"}},
	} {
		r := httptest.NewRequest(c.method, c.url, strings.NewReader(c.body))
		if c.contentType != "" {
			r.Header.Set("Content-Type", c.contentType)
		}
		_, err := ValidateRequest(r, &input{})
		var code string
		var details []string
		if err != nil {
			code = err.Code
			for _, d := range err.Details {
				details = append(details, d.Field+" "+d.Code)
			}
		}
		if code != c.code || fmt.Sprint(details) != fmt.Sprint(c.details) {
			t.Errorf("%s %s: %q %v", c.url, c.contentType, code, details)
		}
	}
}

func TestParsePage(t *testing.T) {
	page, err := ParsePage(httptest.NewRequest("GET", "/x", nil))
	if err != nil || page != (Page{1, 10}) || page.Clamp(0).Offset() != 0 {
		t.Fatal(page, err)
	}
	_, err = ParsePage(httptest.NewRequest("GET", "/x?page=0&page_size=101", nil))
	if err == nil || len(err.Details) != 2 || err.Details[1].Field != "query.page_size" {
		t.Fatal(err)
	}
}
