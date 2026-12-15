package middleware

import (
	"context"
	"net/http"
	"time"
)

// TraceSpan ends a traced request.
//
// TraceSpan 结束一次被追踪的请求。
type TraceSpan func(entry LogEntry)

// Tracer starts a trace span for a request. Start may attach tracing context
// to ctx; the returned span is called after the handler completes.
//
// Tracer 为请求启动一个追踪 span。Start 可以在 ctx 上附加追踪上下文；
// 返回的 span 在 handler 完成后调用。
type Tracer interface {
	Start(ctx context.Context, r *http.Request) (context.Context, TraceSpan)
}

// Tracing returns middleware that starts a span via t, runs the handler with
// the returned context, and ends the span with a structured LogEntry.
//
// Tracing 返回中间件：通过 t 启动 span，使用返回的 context 运行 handler，
// 并在结束时用结构化 LogEntry 结束 span。
func Tracing(t Tracer) func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, end := t.Start(r.Context(), r)
			if ctx == nil {
				ctx = r.Context()
			}

			rw := &responseWriter{ResponseWriter: w}
			start := time.Now()
			next.ServeHTTP(rw, r.WithContext(ctx))

			if end == nil {
				return
			}
			status := rw.status
			if status == 0 {
				status = http.StatusOK
			}
			end(LogEntry{
				Method:    r.Method,
				Path:      r.URL.RequestURI(),
				Status:    status,
				Duration:  time.Since(start).Truncate(time.Microsecond),
				Bytes:     rw.size,
				RequestID: GetRequestID(ctx),
				ClientIP:  GetClientIP(ctx),
			})
		})
	}
}
