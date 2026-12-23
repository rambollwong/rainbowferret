package middleware

import (
	"log"
	"net/http"
	"runtime/debug"

	"github.com/rambollwong/rainbowferret/httperr"
	"github.com/rambollwong/rainbowferret/render"
)

// Recoverer is middleware that recovers from panics, logs the stack trace,
// and responds with a 500 Internal Server Error. If the panic value is an
// *HTTPError it honours the embedded status code.
//
// Recoverer 是一个从 panic 中恢复的中间件，记录堆栈并响应 500 Internal Server
// Error。若 panic 值为 *HTTPError 则使用其嵌入的状态码。
func Recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				// http.ErrAbortHandler is the standard way to abort a
				// response; it must propagate instead of becoming a 500.
				//
				// http.ErrAbortHandler 是中止响应的标准方式；必须继续传播，
				// 而不是转换成 500。
				if rec == http.ErrAbortHandler {
					panic(rec)
				}
				if httpErr, ok := rec.(*httperr.HTTPError); ok {
					if err := render.WriteJSON(w, httpErr.Code, httpErr); err != nil {
						reportError(r, err)
					}
				} else {
					log.Printf("panic: %v\n%s", rec, debug.Stack())
					if err := render.WriteJSON(w, 500, &httperr.HTTPError{Code: 500, Message: "internal server error"}); err != nil {
						reportError(r, err)
					}
				}
			}
		}()
		next.ServeHTTP(w, r)
	})
}
