package middleware

import (
	"net/http"

	"github.com/rambollwong/rainbowferret/handler"
)

// ErrorHandler returns middleware that injects h into the request context so
// that handler.HandleT can report internal errors after hiding them from clients.
// It does not change the client-facing response.
//
// ErrorHandler 返回中间件：把 h 注入请求 context，供 handler.HandleT 在向客户端
// 隐藏内部错误后上报。它不改变返回给客户端的响应。
func ErrorHandler(h handler.ErrorHandler) func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(handler.WithErrorHandler(r.Context(), h)))
		})
	}
}

// reportError sends err to the ErrorHandler stored in r's context, falling
// back to handler.DefaultErrorHandler when none is set.
//
// reportError 把 err 交给 r 的 context 中存储的 ErrorHandler；未设置时回退到
// handler.DefaultErrorHandler。
func reportError(r *http.Request, err error) {
	h := handler.ErrorHandlerFrom(r.Context())
	if h == nil {
		h = handler.DefaultErrorHandler
	}
	h(r.Context(), r, err)
}
