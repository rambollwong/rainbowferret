package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandleTUsesCustomBinder(t *testing.T) {
	type req struct{ Name string }

	binder := func(_ *http.Request, v any) error {
		p, ok := v.(*req)
		if !ok {
			return errors.New("unexpected target")
		}
		p.Name = "custom"
		return nil
	}

	h := HandleT(func(_ context.Context, r req) (int, string, error) {
		return 0, r.Name, nil
	}, binder, nil)

	w := httptest.NewRecorder()
	h(w, httptest.NewRequest("POST", "/", nil))

	if !strings.Contains(w.Body.String(), "custom") {
		t.Fatalf("expected custom binder result, got %q", w.Body.String())
	}
}

func TestHandleTNilBinderFallsBackToDefault(t *testing.T) {
	type req struct{ Name string }

	h := HandleT(func(_ context.Context, r req) (int, string, error) {
		return 0, r.Name, nil
	}, nil, nil)

	r := httptest.NewRequest("POST", "/", strings.NewReader(`{"name":"bob"}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h(w, r)

	if !strings.Contains(w.Body.String(), "bob") {
		t.Fatalf("expected default binder to decode json, got %q", w.Body.String())
	}
}

func TestHandleTBinderErrorIsBadRequest(t *testing.T) {
	binder := func(_ *http.Request, _ any) error {
		return errors.New("bad request body")
	}
	h := HandleT(func(_ context.Context, _ struct{}) (int, struct{}, error) {
		return 0, struct{}{}, nil
	}, binder, nil)

	w := httptest.NewRecorder()
	h(w, httptest.NewRequest("POST", "/", nil))

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%q", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "bad request body") {
		t.Fatalf("expected binder error message, got %q", w.Body.String())
	}
}
