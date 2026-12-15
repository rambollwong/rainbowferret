package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type benchWriter struct {
	header http.Header
}

func (w *benchWriter) Header() http.Header         { return w.header }
func (w *benchWriter) Write(p []byte) (int, error) { return len(p), nil }
func (w *benchWriter) WriteHeader(int)             {}

// BenchmarkTimeout measures the steady-state cost of the Timeout middleware
// for a small response. The writer and request are reused to isolate the
// middleware's own allocations.
//
// BenchmarkTimeout 测量 Timeout 中间件处理小响应的稳态开销。writer 和 request
// 被复用，以隔离中间件自身的分配。
func BenchmarkTimeout(b *testing.B) {
	mw := Timeout(time.Second)
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	}))

	req := httptest.NewRequest("GET", "/", nil)
	w := &benchWriter{header: make(http.Header)}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h.ServeHTTP(w, req)
	}
}
