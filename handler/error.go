package handler

import (
	"context"
	"log"
	"net/http"
)

// ErrorHandler receives internal errors that HandleT hides from clients.
// Implementations should log or report err and return quickly; they must not
// write to the response.
//
// ErrorHandler 接收 HandleT 对客户端隐藏的内部错误。实现应记录或上报 err
// 并快速返回；不得写入响应。
type ErrorHandler func(ctx context.Context, r *http.Request, err error)

// errorHandlerKey is the context key for the injected ErrorHandler.
//
// errorHandlerKey 是注入 ErrorHandler 的 context 键。
type errorHandlerKey struct{}

// WithErrorHandler returns a child context carrying h.
//
// WithErrorHandler 返回携带 h 的子 context。
func WithErrorHandler(ctx context.Context, h ErrorHandler) context.Context {
	return context.WithValue(ctx, errorHandlerKey{}, h)
}

// ErrorHandlerFrom returns the ErrorHandler stored in ctx, or nil when none is
// present.
//
// ErrorHandlerFrom 返回 ctx 中存储的 ErrorHandler；不存在时返回 nil。
func ErrorHandlerFrom(ctx context.Context) ErrorHandler {
	h, _ := ctx.Value(errorHandlerKey{}).(ErrorHandler)
	return h
}

// DefaultErrorHandler logs the request and the internal error with the
// standard logger.
//
// DefaultErrorHandler 使用标准日志记录请求与内部错误。
func DefaultErrorHandler(_ context.Context, r *http.Request, err error) {
	log.Printf("handle %s %s: %v", r.Method, r.URL.Path, err)
}

// reportInternalError dispatches err to the injected ErrorHandler, falling
// back to DefaultErrorHandler when none is configured.
//
// reportInternalError 把 err 交给注入的 ErrorHandler；未配置时回退到
// DefaultErrorHandler。
func reportInternalError(ctx context.Context, r *http.Request, err error) {
	h := ErrorHandlerFrom(ctx)
	if h == nil {
		h = DefaultErrorHandler
	}
	h(ctx, r, err)
}
