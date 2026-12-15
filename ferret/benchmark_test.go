package ferret

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

type benchWriter struct {
	header http.Header
}

func (w *benchWriter) Header() http.Header         { return w.header }
func (w *benchWriter) Write(p []byte) (int, error) { return len(p), nil }
func (w *benchWriter) WriteHeader(int)             {}

func BenchmarkServeMux(b *testing.B) {
	sm := http.NewServeMux()
	sm.HandleFunc("GET /users/{id}", func(w http.ResponseWriter, r *http.Request) {})

	benchmarkHandler(b, sm)
}

func BenchmarkGroupHandler(b *testing.B) {
	sm := http.NewServeMux()
	g := NewRootGroup(sm)
	g.Get("/users/{id}", func(w http.ResponseWriter, r *http.Request) {})

	benchmarkHandler(b, g.Handler())
}

func benchmarkHandler(b *testing.B, h http.Handler) {
	b.ReportAllocs()

	req := httptest.NewRequest("GET", "/users/42", nil)
	w := &benchWriter{header: make(http.Header)}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h.ServeHTTP(w, req)
	}
}
