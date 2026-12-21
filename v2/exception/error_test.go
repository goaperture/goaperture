package exception

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCatchWritesJSONContentType(t *testing.T) {
	rec := httptest.NewRecorder()
	var w http.ResponseWriter = rec

	func() {
		defer Catch(&w)
		Fall("boom", "TEST_ERROR", http.StatusBadRequest)
	}()

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unexpected status: %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("unexpected content-type: %q", got)
	}

	var body struct {
		Error struct {
			Message string `json:"message"`
			Code    string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if body.Error.Message != "boom" || body.Error.Code != "TEST_ERROR" {
		t.Fatalf("unexpected body: %+v", body.Error)
	}
}

func TestCatchWritesJSONContentTypeForUndefinedPanic(t *testing.T) {
	rec := httptest.NewRecorder()
	var w http.ResponseWriter = rec

	func() {
		defer Catch(&w)
		panic("unexpected")
	}()

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("unexpected status: %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("unexpected content-type: %q", got)
	}
}
