package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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

func TestLoggerStatusDefault(t *testing.T) {
	var got LogEntry
	mw := LoggerWithConfig(LoggerConfig{
		OnLog: func(e LogEntry) { got = e },
	})
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))

	if got.Status != http.StatusOK {
		t.Fatalf("expected default status 200, got %d", got.Status)
	}
}

func TestLoggerSlow(t *testing.T) {
	var got LogEntry
	mw := LoggerWithConfig(LoggerConfig{
		SlowThreshold: time.Millisecond,
		OnLog:         func(e LogEntry) { got = e },
	})
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(5 * time.Millisecond)
	}))

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))

	if !got.Slow {
		t.Fatalf("expected slow entry, got %+v", got)
	}
}

func TestLoggerSampleRateAll(t *testing.T) {
	count := 0
	mw := LoggerWithConfig(LoggerConfig{
		SampleRate: 2,
		OnLog:      func(LogEntry) { count++ },
	})
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	for i := 0; i < 10; i++ {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	}
	if count != 10 {
		t.Fatalf("expected all requests logged, got %d", count)
	}
}
