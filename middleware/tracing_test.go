package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

type testTracer struct {
	started bool
	entry   *LogEntry
}

func (tr *testTracer) Start(ctx context.Context, r *http.Request) (context.Context, TraceSpan) {
	tr.started = true
	return ctx, func(e LogEntry) { tr.entry = &e }
}

func TestTracing(t *testing.T) {
	tr := &testTracer{}
	h := RequestID()(Tracing(tr)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte("ok"))
	})))

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/x", nil))

	if !tr.started {
		t.Fatal("expected tracer to start")
	}
	if tr.entry == nil {
		t.Fatal("expected tracer to end")
	}
	if tr.entry.Status != http.StatusCreated || tr.entry.Bytes != 2 {
		t.Fatalf("unexpected entry: %+v", tr.entry)
	}
	if tr.entry.RequestID == "" {
		t.Fatal("expected request ID in trace entry")
	}
}

type nilTracer struct{}

func (nilTracer) Start(ctx context.Context, r *http.Request) (context.Context, TraceSpan) {
	return nil, nil
}

func TestTracingNilSafe(t *testing.T) {
	h := Tracing(nilTracer{})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))

	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", w.Code)
	}
}
