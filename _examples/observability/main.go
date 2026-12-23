// Example: access logging, slow-request marking and tracing hooks.
//
// 示例：访问日志、慢请求标记与追踪钩子。
//
//	go run _examples/observability/main.go
package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/rambollwong/rainbowferret/ferret"
	"github.com/rambollwong/rainbowferret/middleware"
)

type logTracer struct{}

func (logTracer) Start(ctx context.Context, _ *http.Request) (context.Context, middleware.TraceSpan) {
	start := time.Now()
	return ctx, func(e middleware.LogEntry) {
		log.Printf("trace %s %s status=%d duration=%v",
			e.Method, e.Path, e.Status, time.Since(start).Truncate(time.Microsecond))
	}
}

func main() {
	sm := http.NewServeMux()
	root := ferret.NewRootGroup(sm, ferret.WithMiddleware(
		middleware.RequestID(),
		middleware.ClientIP(),
		middleware.LoggerWithConfig(middleware.LoggerConfig{
			SlowThreshold: 50 * time.Millisecond,
			OnLog: func(e middleware.LogEntry) {
				log.Printf("access %s %s status=%d duration=%v slow=%v request_id=%s",
					e.Method, e.Path, e.Status, e.Duration, e.Slow, e.RequestID)
			},
		}),
		middleware.Tracing(logTracer{}),
	))

	root.Get("/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})

	http.ListenAndServe(":8080", root.Handler())
}
