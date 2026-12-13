package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rambollwong/rainbowferret/httperr"
)

func TestHandleTPointerRequest(t *testing.T) {
	type userReq struct {
		Name string `json:"name"`
	}

	h := HandleT(
		HandlerFunc[*userReq, map[string]string](
			func(ctx context.Context, req *userReq) (map[string]string, error) {
				if req == nil {
					t.Error("req should not be nil")
					return nil, nil
				}
				return map[string]string{"name": req.Name}, nil
			},
		),
	)

	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"alice"}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%q", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "alice") {
		t.Fatalf("expected body to contain alice, got %q", w.Body.String())
	}
}

func TestHandleTValueRequest(t *testing.T) {
	type userReq struct {
		Name string `json:"name"`
	}

	h := HandleT[userReq, map[string]string](
		func(ctx context.Context, req userReq) (map[string]string, error) {
			return map[string]string{"name": req.Name}, nil
		},
	)

	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"bob"}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%q", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "bob") {
		t.Fatalf("expected body to contain bob, got %q", w.Body.String())
	}
}

// createdResp implements SuccessStatuser, returning 201 Created.
//
// createdResp 实现 SuccessStatuser，返回 201 Created。
type createdResp struct {
	ID string `json:"id"`
}

func (createdResp) SuccessStatus() int { return http.StatusCreated }

func TestHandleTSuccessStatus(t *testing.T) {
	type createReq struct {
		Name string `json:"name"`
	}
	h := HandleT[createReq, createdResp](
		func(ctx context.Context, req createReq) (createdResp, error) {
			return createdResp{ID: "1"}, nil
		},
	)

	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"alice"}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h(w, r)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d body=%q", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"id":"1"`) {
		t.Fatalf("expected body to contain id, got %q", w.Body.String())
	}
}

// TestHandleTInternalErrorIsMasked verifies that a non-HTTPError result is
// reported through the context ErrorHandler and never reaches the client.
//
// TestHandleTInternalErrorIsMasked 验证：非 HTTPError 的错误通过 context 中的
// ErrorHandler 上报，且不会出现在客户端响应中。
func TestHandleTInternalErrorIsMasked(t *testing.T) {
	var reported error
	ctx := WithErrorHandler(context.Background(), func(_ context.Context, _ *http.Request, err error) {
		reported = err
	})

	h := HandleT(func(_ context.Context, _ struct{}) (struct{}, error) {
		return struct{}{}, errors.New("dial tcp 10.0.0.5:5432: password=secret")
	})

	w := httptest.NewRecorder()
	h(w, httptest.NewRequest("GET", "/leak", nil).WithContext(ctx))

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
	body := w.Body.String()
	if strings.Contains(body, "password") || strings.Contains(body, "10.0.0.5") {
		t.Fatalf("internal error leaked into response: %q", body)
	}
	if !strings.Contains(body, "internal server error") {
		t.Fatalf("expected masked message, got %q", body)
	}
	if reported == nil || !strings.Contains(reported.Error(), "password=secret") {
		t.Fatalf("expected original error to be reported, got %v", reported)
	}
}

// TestHandleTHTTPErrorExposed verifies that an explicit HTTPError keeps its
// status code and message.
//
// TestHandleTHTTPErrorExposed 验证：显式返回的 HTTPError 保留状态码与消息。
func TestHandleTHTTPErrorExposed(t *testing.T) {
	h := HandleT(func(_ context.Context, _ struct{}) (struct{}, error) {
		return struct{}{}, httperr.BadRequest("invalid user id")
	})

	w := httptest.NewRecorder()
	h(w, httptest.NewRequest("GET", "/", nil))

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "invalid user id") {
		t.Fatalf("expected HTTPError message, got %q", w.Body.String())
	}
}

func TestHandleTBindError(t *testing.T) {
	h := HandleT(func(_ context.Context, _ struct{}) (struct{}, error) {
		return struct{}{}, nil
	})

	r := httptest.NewRequest("POST", "/", strings.NewReader(`{bad`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h(w, r)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestHandleTNoContent(t *testing.T) {
	type req struct{}
	type res struct{}

	h := HandleT(func(_ context.Context, _ req) (*res, error) {
		return nil, nil
	})

	w := httptest.NewRecorder()
	h(w, httptest.NewRequest("GET", "/", nil))

	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", w.Code)
	}
}
