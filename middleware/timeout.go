package middleware

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/rambollwong/rainbowferret/httperr"
	"github.com/rambollwong/rainbowferret/render"
)

// Timeout returns middleware that enforces a response deadline. The handler
// runs in its own goroutine and writes into a buffered response; when the
// deadline expires before the handler finishes, the buffered response is
// discarded and the timeout response is written instead.
//
// Handlers should still respect r.Context().Done() so they stop working (and
// release resources) after a timeout; the middleware cannot kill a goroutine
// that ignores the context. Responses larger than MaxBodyBytes, or responses
// that call Flush/Hijack, are streamed through as-is and can no longer be
// replaced by the timeout response.
//
// Timeout 返回一个强制执行响应截止时间的中间件。handler 在独立 goroutine 中
// 运行并写入缓冲响应；若截止时间在 handler 完成前到期，缓冲响应会被丢弃，
// 改为写入超时响应。
//
// handler 仍应监听 r.Context().Done()，以便超时后停止工作并释放资源；
// 中间件无法终止无视 context 的 goroutine。响应体超过 MaxBodyBytes，或调用
// Flush/Hijack 后，响应会直接透传，此时无法再被超时响应替换。
func Timeout(d time.Duration) func(next http.Handler) http.Handler {
	return TimeoutWithConfig(TimeoutConfig{Timeout: d})
}

// TimeoutConfig holds the configuration for the Timeout middleware.
//
// TimeoutConfig 存储 Timeout 中间件的配置。
type TimeoutConfig struct {
	// Timeout is the maximum duration the handler is allowed to run.
	// Defaults to 30 seconds when <= 0.
	//
	// Timeout 是 handler 允许运行的最大时长，<= 0 时默认为 30 秒。
	Timeout time.Duration

	// OnTimeout is called when the timeout fires before the handler finishes.
	// When nil a default 504 JSON response is written.
	//
	// OnTimeout 在 handler 完成前超时触发时调用。为 nil 时写入默认的 504 JSON 响应。
	OnTimeout http.HandlerFunc

	// MaxBodyBytes is the largest response body buffered for timeout handling.
	// Once a response exceeds it, the buffered part is flushed and the rest is
	// streamed through; such a response can no longer be replaced by the
	// timeout response. Defaults to 1 MiB when <= 0.
	//
	// MaxBodyBytes 是为超时处理而缓冲的最大响应体。响应超过该值时，已缓冲部分
	// 会被写出，后续内容直接透传；该响应不再能被超时响应替换。
	// <= 0 时默认为 1 MiB。
	MaxBodyBytes int
}

// TimeoutWithConfig returns a Timeout middleware configured with cfg.
//
// TimeoutWithConfig 返回使用 cfg 配置的 Timeout 中间件。
func TimeoutWithConfig(cfg TimeoutConfig) func(next http.Handler) http.Handler {
	d := cfg.Timeout
	if d <= 0 {
		d = 30 * time.Second
	}
	onTimeout := cfg.OnTimeout
	if onTimeout == nil {
		onTimeout = defaultTimeoutHandler
	}
	maxBody := cfg.MaxBodyBytes
	if maxBody <= 0 {
		maxBody = 1 << 20
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel()

			tw := acquireTimeoutWriter(w, maxBody)

			finished := make(chan any, 1)

			go func() {
				defer func() {
					if p := recover(); p != nil {
						finished <- p
						return
					}
					finished <- nil
				}()
				next.ServeHTTP(tw, r.WithContext(ctx))
			}()

			select {
			case p := <-finished:
				if p != nil {
					releaseTimeoutWriter(tw)
					panic(p)
				}
				// The handler may finish at the same instant the deadline
				// fires; in that case the buffered response is still replaced
				// by the timeout response.
				//
				// handler 可能与截止时间同时结束；此时仍用超时响应替换
				// 已缓冲的响应。
				if ctx.Err() != nil && tw.timeout() {
					releaseTimeoutWriter(tw)
					onTimeout.ServeHTTP(w, r)
					return
				}
				tw.commit()
				releaseTimeoutWriter(tw)
			case <-ctx.Done():
				if tw.timeout() {
					// The handler may still be running and holding tw, so it
					// is intentionally not returned to the pool here.
					//
					// handler 可能仍在运行并持有 tw，因此这里刻意不归还池。
					onTimeout.ServeHTTP(w, r)
					return
				}
				// The response was already streamed. Wait for the handler so
				// that it does not write after ServeHTTP returns.
				//
				// 响应已经开始流式写出，等待 handler 结束，避免其在 ServeHTTP
				// 返回后继续写底层 writer。
				p := <-finished
				releaseTimeoutWriter(tw)
				if p != nil {
					panic(p)
				}
			}
		})
	}
}

// timeoutWriter buffers a handler response so that it can be replaced by the
// timeout response. All methods are safe for concurrent use.
//
// timeoutWriter 缓冲 handler 的响应，使其可以被超时响应替换。
// 所有方法均可并发调用。
type timeoutWriter struct {
	w       http.ResponseWriter
	header  http.Header
	maxBody int

	mu          sync.Mutex
	buf         bytes.Buffer
	status      int
	wroteHeader bool
	timedOut    bool
	streamed    bool
}

// maxPooledBufferBytes bounds the buffer capacity kept in the pool. Larger
// buffers are dropped so the pool does not retain memory for big responses.
//
// maxPooledBufferBytes 限制池中保留的 buffer 容量。更大的 buffer 会被丢弃，
// 避免池长期占用大响应内存。
const maxPooledBufferBytes = 64 << 10

var timeoutWriterPool = sync.Pool{
	New: func() any { return &timeoutWriter{} },
}

// acquireTimeoutWriter returns a reset writer from the pool bound to w.
//
// acquireTimeoutWriter 从池中取出一个已重置、绑定到 w 的 writer。
func acquireTimeoutWriter(w http.ResponseWriter, maxBody int) *timeoutWriter {
	tw := timeoutWriterPool.Get().(*timeoutWriter)
	tw.w = w
	tw.maxBody = maxBody
	tw.buf.Reset()
	clear(tw.header)
	tw.status = 0
	tw.wroteHeader = false
	tw.timedOut = false
	tw.streamed = false
	return tw
}

// releaseTimeoutWriter resets tw and returns it to the pool. It must only be
// called after the handler goroutine has finished using tw (or when the
// handler is known to be done).
//
// releaseTimeoutWriter 重置 tw 并归还池。只能在 handler goroutine 不再使用
// tw（或已确认 handler 结束）时调用。
func releaseTimeoutWriter(tw *timeoutWriter) {
	tw.w = nil
	if tw.buf.Cap() > maxPooledBufferBytes {
		tw.buf = bytes.Buffer{}
	} else {
		tw.buf.Reset()
	}
	clear(tw.header)
	tw.status = 0
	tw.wroteHeader = false
	tw.timedOut = false
	tw.streamed = false
	timeoutWriterPool.Put(tw)
}

// Header returns the buffered response header map, creating it lazily.
//
// Header 返回缓冲区中的响应头，首次调用时创建。
func (tw *timeoutWriter) Header() http.Header {
	if tw.header == nil {
		tw.header = make(http.Header)
	}
	return tw.header
}

// WriteHeader records the status code, or forwards informational (1xx)
// responses immediately. Once the response is streamed, the call is forwarded
// to the underlying writer; once it has timed out, it is ignored.
//
// WriteHeader 记录状态码；信息性响应（1xx）立即透传。响应已流式写出时，
// 调用会透传给底层 writer；已超时时则忽略。
func (tw *timeoutWriter) WriteHeader(code int) {
	tw.mu.Lock()
	defer tw.mu.Unlock()

	if tw.streamed {
		tw.w.WriteHeader(code)
		return
	}
	if tw.timedOut || tw.wroteHeader {
		return
	}
	if code >= 100 && code < 200 {
		tw.w.WriteHeader(code)
		return
	}
	tw.wroteHeader = true
	tw.status = code
}

// Write buffers the body, switching to pass-through mode when MaxBodyBytes is
// exceeded. After a timeout it returns http.ErrHandlerTimeout so the handler
// can stop writing.
//
// Write 缓冲响应体；超过 MaxBodyBytes 时切换为透传模式。超时后返回
// http.ErrHandlerTimeout，提示 handler 停止写入。
func (tw *timeoutWriter) Write(p []byte) (int, error) {
	tw.mu.Lock()
	defer tw.mu.Unlock()

	if tw.timedOut {
		return 0, http.ErrHandlerTimeout
	}
	if tw.streamed {
		return tw.w.Write(p)
	}
	if !tw.wroteHeader {
		tw.wroteHeader = true
		tw.status = http.StatusOK
	}
	if tw.maxBody > 0 && tw.buf.Len()+len(p) > tw.maxBody {
		tw.streamLocked()
		return tw.w.Write(p)
	}
	if tw.buf.Len() == 0 && tw.buf.Cap() == 0 {
		if n := declaredContentLength(tw.header); n > 0 && (tw.maxBody <= 0 || n <= tw.maxBody) {
			tw.buf.Grow(n)
		}
	}
	return tw.buf.Write(p)
}

// Flush switches to pass-through mode and flushes the underlying writer.
//
// Flush 切换为透传模式并刷新底层 writer。
func (tw *timeoutWriter) Flush() {
	tw.mu.Lock()
	defer tw.mu.Unlock()

	if tw.timedOut {
		return
	}
	if tw.streamed {
		if f, ok := tw.w.(http.Flusher); ok {
			f.Flush()
		}
		return
	}
	if tw.status == 0 {
		tw.status = http.StatusOK
		tw.wroteHeader = true
	}
	tw.streamLocked()
	if f, ok := tw.w.(http.Flusher); ok {
		f.Flush()
	}
}

// Hijack switches to pass-through mode and delegates to the underlying
// ResponseWriter when it supports hijacking.
//
// Hijack 切换为透传模式，并在底层 ResponseWriter 支持时委托给它。
func (tw *timeoutWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	tw.mu.Lock()
	defer tw.mu.Unlock()

	if tw.timedOut {
		return nil, nil, http.ErrHandlerTimeout
	}
	h, ok := tw.w.(http.Hijacker)
	if !ok {
		return nil, nil, fmt.Errorf("timeout: underlying ResponseWriter does not support hijacking")
	}
	tw.streamed = true
	tw.buf.Reset()
	return h.Hijack()
}

// streamLocked flushes the buffered header and body to the underlying writer
// and switches to pass-through mode. tw.mu must be held.
//
// streamLocked 把已缓冲的响应头和响应体写到底层 writer，并切换为透传模式。
// 调用方必须持有 tw.mu。
func (tw *timeoutWriter) streamLocked() {
	if tw.streamed {
		return
	}
	tw.streamed = true
	copyHeader(tw.w.Header(), tw.header)
	tw.w.WriteHeader(tw.status)
	if tw.buf.Len() > 0 {
		_, _ = tw.w.Write(tw.buf.Bytes())
		tw.buf.Reset()
	}
}

// commit writes the buffered response to the underlying writer. It is a no-op
// when the response was already streamed or timed out.
//
// commit 把缓冲响应写到底层 writer。响应已流式写出或已超时时不做任何操作。
func (tw *timeoutWriter) commit() {
	tw.mu.Lock()
	defer tw.mu.Unlock()

	if tw.streamed || tw.timedOut {
		return
	}
	copyHeader(tw.w.Header(), tw.header)
	if tw.status == 0 {
		tw.status = http.StatusOK
	}
	tw.w.WriteHeader(tw.status)
	if tw.buf.Len() > 0 {
		_, _ = tw.w.Write(tw.buf.Bytes())
	}
}

// timeout marks the response as timed out. It reports false when the response
// was already streamed (and therefore can no longer be replaced).
//
// timeout 把响应标记为已超时。响应已流式写出（无法再被替换）时返回 false。
func (tw *timeoutWriter) timeout() bool {
	tw.mu.Lock()
	defer tw.mu.Unlock()

	if tw.timedOut || tw.streamed {
		return false
	}
	tw.timedOut = true
	return true
}

// copyHeader copies src into dst, replacing existing values. The value slices
// are shared because src is discarded after the copy.
//
// copyHeader 把 src 复制到 dst，覆盖同名头。复制后 src 即被丢弃，因此共享
// value 切片，不再逐项分配。
func copyHeader(dst, src http.Header) {
	for k, vv := range src {
		dst[k] = vv
	}
}

// declaredContentLength returns the Content-Length declared in h, or 0 when it
// is absent or invalid.
//
// declaredContentLength 返回 h 中声明的 Content-Length；缺失或非法时返回 0。
func declaredContentLength(h http.Header) int {
	v := h.Get("Content-Length")
	if v == "" {
		return 0
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

var defaultTimeoutHandler http.HandlerFunc = func(w http.ResponseWriter, r *http.Request) {
	if err := render.WriteJSON(w, http.StatusGatewayTimeout, &httperr.HTTPError{
		Code:    http.StatusGatewayTimeout,
		Message: http.StatusText(http.StatusGatewayTimeout),
	}); err != nil {
		reportError(r, err)
	}
}
