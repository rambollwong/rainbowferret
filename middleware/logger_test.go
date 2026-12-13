package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLogger(t *testing.T) {
	var buf strings.Builder
	mw := LoggerWithConfig(LoggerConfig{
		Logf: func(format string, args ...any) {
			fmt.Fprintf(&buf, format, args...)
			buf.WriteString("\n")
		},
	})
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(201)
		w.Write([]byte("ok"))
	}))

	r := httptest.NewRequest("POST", "/api/v1/test", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != 201 {
		t.Fatalf("expected 201, got %d", w.Code)
	}
	if !strings.Contains(buf.String(), "POST /api/v1/test 201") {
		t.Fatalf("unexpected log line: %s", buf.String())
	}
}

// TestLoggerOnLog verifies that OnLog receives the structured entry and that
// RequestID is available when RequestID wraps Logger.
//
// TestLoggerOnLog 验证：OnLog 收到结构化记录；RequestID 包裹 Logger 时，
// 记录中包含请求 ID。
func TestLoggerOnLog(t *testing.T) {
	var got LogEntry
	mw := LoggerWithConfig(LoggerConfig{
		OnLog: func(e LogEntry) { got = e },
	})
	h := RequestID()(mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte("ok"))
	})))

	r := httptest.NewRequest("GET", "/x", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if got.Method != "GET" || got.Path != "/x" || got.Status != http.StatusCreated || got.Bytes != 2 {
		t.Fatalf("unexpected entry: %+v", got)
	}
	if got.RequestID == "" {
		t.Fatal("expected request ID in entry")
	}
}
