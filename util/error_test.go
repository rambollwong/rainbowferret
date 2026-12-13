package util

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestErrorHandlerContext(t *testing.T) {
	called := false
	h := func(_ context.Context, _ *http.Request, _ error) { called = true }

	ctx := WithErrorHandler(context.Background(), h)
	got := ErrorHandlerFrom(ctx)
	if got == nil {
		t.Fatal("expected handler in context")
	}
	got(ctx, httptest.NewRequest("GET", "/", nil), nil)
	if !called {
		t.Fatal("expected handler to be called")
	}
}

func TestErrorHandlerFromMissing(t *testing.T) {
	if h := ErrorHandlerFrom(context.Background()); h != nil {
		t.Fatal("expected nil handler")
	}
}
