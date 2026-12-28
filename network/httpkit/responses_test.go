package httpkit

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRawKeepsStatus(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)

	ok := httptest.NewRecorder()
	NewResponse(ok, r).Raw().Status(http.StatusCreated).Success("a")
	if ok.Code != http.StatusCreated || ok.Body.String() != "a" {
		t.Fatalf("success: %d %q", ok.Code, ok.Body)
	}

	ko := httptest.NewRecorder()
	NewResponse(ko, r).Raw().Error("b", http.StatusBadRequest)
	if ko.Code != http.StatusBadRequest || ko.Body.String() != "b" {
		t.Fatalf("error: %d %q", ko.Code, ko.Body)
	}
}
