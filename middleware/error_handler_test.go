package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rambollwong/rainbowferret/handler"
)

// TestErrorHandlerMiddlewareReportsHandleTError verifies that the injected
// reporter receives the original error while the client only sees the masked
// 500 response.
//
// TestErrorHandlerMiddlewareReportsHandleTError 验证：注入的上报器收到原始
// 错误，而客户端只看到脱敏后的 500 响应。
func TestErrorHandlerMiddlewareReportsHandleTError(t *testing.T) {
	var reported error
	mw := ErrorHandler(func(_ context.Context, _ *http.Request, err error) {
		reported = err
	})

	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.HandleT(func(_ context.Context, _ struct{}) (int, struct{}, error) {
			return 0, struct{}{}, errors.New("boom")
		}, nil, nil)(w, r)
	}))

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
	if body := w.Body.String(); strings.Contains(body, "boom") {
		t.Fatalf("internal error leaked into response: %q", body)
	}
	if !strings.Contains(w.Body.String(), "internal server error") {
		t.Fatalf("expected masked message, got %q", w.Body.String())
	}
	if reported == nil || reported.Error() != "boom" {
		t.Fatalf("expected reported error, got %v", reported)
	}
}
