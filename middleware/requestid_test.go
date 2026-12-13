package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestIDGenerate(t *testing.T) {
	mw := RequestID()
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := GetRequestID(r.Context())
		if id == "" {
			t.Fatal("expected non-empty request id")
		}
		if len(id) < 32 {
			t.Fatalf("request id too short: %d", len(id))
		}
		w.Header().Set("X-Debug-ID", id)
		w.WriteHeader(200)
	}))

	r := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Header().Get("X-Request-ID") == "" {
		t.Fatal("expected X-Request-ID response header")
	}
}

func TestRequestIDReuse(t *testing.T) {
	mw := RequestID()
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := GetRequestID(r.Context())
		w.Write([]byte(id))
	}))

	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("X-Request-ID", "upstream-trace-42")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Body.String() != "upstream-trace-42" {
		t.Fatalf("expected reused id, got %q", w.Body.String())
	}
}

func TestRequestIDCustomHeader(t *testing.T) {
	mw := RequestIDWithConfig(RequestIDConfig{HeaderName: "X-Correlation-ID"})
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))

	r := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Header().Get("X-Correlation-ID") == "" {
		t.Fatal("expected X-Correlation-ID header")
	}
	if w.Header().Get("X-Request-ID") != "" {
		t.Fatal("X-Request-ID should not be set with custom header name")
	}
}

// TestRequestIDRejectsInvalid verifies that unsafe client-supplied IDs are
// replaced by generated ones.
//
// TestRequestIDRejectsInvalid 验证：不安全的客户端 ID 会被生成的新 ID 替换。
func TestRequestIDRejectsInvalid(t *testing.T) {
	mw := RequestID()
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(GetRequestID(r.Context())))
	}))

	tests := []struct {
		name  string
		input string
	}{
		{"too long", strings.Repeat("a", 129)},
		{"control char", "bad\nid"},
		{"space", "bad id"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.Header.Set("X-Request-ID", tc.input)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)

			got := w.Body.String()
			if got == tc.input || got == "" {
				t.Fatalf("expected a generated ID, got %q", got)
			}
		})
	}
}

// TestRequestIDMaxLengthAccepted verifies that the maximum safe length is
// still reused.
//
// TestRequestIDMaxLengthAccepted 验证：最大安全长度内的 ID 仍会被复用。
func TestRequestIDMaxLengthAccepted(t *testing.T) {
	id := strings.Repeat("a", 128)
	mw := RequestID()
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(GetRequestID(r.Context())))
	}))

	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("X-Request-ID", id)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if got := w.Body.String(); got != id {
		t.Fatalf("expected reused ID, got %q", got)
	}
}
