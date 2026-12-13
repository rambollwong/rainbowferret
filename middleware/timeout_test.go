package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestTimeoutNormal(t *testing.T) {
	mw := Timeout(1 * time.Second)
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	}))

	r := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != 200 {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}

func TestTimeoutFires(t *testing.T) {
	mw := Timeout(10 * time.Millisecond)
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Simulate work that respects context cancellation.
		select {
		case <-time.After(100 * time.Millisecond):
			w.Write([]byte("too late"))
		case <-r.Context().Done():
			return
		}
	}))

	r := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != 504 {
		t.Fatalf("expected 504, got %d body=%q", w.Code, w.Body.String())
	}
}

func TestTimeoutHandlerWritesBeforeTimeout(t *testing.T) {
	// Handler writes response before context expires → 200
	mw := Timeout(1 * time.Second)
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		// context expires after, but response already started
		select {
		case <-time.After(100 * time.Millisecond):
		case <-r.Context().Done():
		}
	}))

	r := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != 200 {
		t.Fatalf("expected 200 (already wrote header), got %d", w.Code)
	}
}

// TestTimeoutBlocksWithoutContext verifies that a handler which ignores the
// request context cannot prevent the 504 response: the middleware must not
// wait for the handler to return.
//
// TestTimeoutBlocksWithoutContext 验证：无视请求 context 的 handler 不能阻止
// 504 响应；中间件不应等待 handler 返回。
func TestTimeoutBlocksWithoutContext(t *testing.T) {
	block := make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(block) }) }
	t.Cleanup(release)

	mw := Timeout(20 * time.Millisecond)
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-block
		w.Write([]byte("late"))
	}))

	done := make(chan int, 1)
	go func() {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
		done <- w.Code
	}()

	select {
	case code := <-done:
		if code != http.StatusGatewayTimeout {
			t.Fatalf("expected 504, got %d", code)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("handler blocked past the deadline; Timeout did not return 504")
	}
	release()
}

// TestTimeoutOverridesUnflushedResponse verifies that a response which was
// written but not flushed is discarded when the deadline fires.
//
// TestTimeoutOverridesUnflushedResponse 验证：已写入但尚未 Flush 的响应在截止
// 时间到期时会被丢弃，改为返回 504。
func TestTimeoutOverridesUnflushedResponse(t *testing.T) {
	mw := Timeout(20 * time.Millisecond)
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("too late"))
		<-r.Context().Done()
	}))

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))

	if w.Code != http.StatusGatewayTimeout {
		t.Fatalf("expected 504, got %d body=%q", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "too late") {
		t.Fatalf("buffered response leaked into timeout response: %q", w.Body.String())
	}
}

// TestTimeoutFlushedResponseSurvives verifies that once the handler flushes
// the response, the timeout can no longer replace it.
//
// TestTimeoutFlushedResponseSurvives 验证：handler 一旦 Flush 响应，超时就不再
// 替换已发出的响应。
func TestTimeoutFlushedResponseSurvives(t *testing.T) {
	mw := Timeout(20 * time.Millisecond)
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("early"))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		<-r.Context().Done()
	}))

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for a flushed response, got %d", w.Code)
	}
	if w.Body.String() != "early" {
		t.Fatalf("expected body %q, got %q", "early", w.Body.String())
	}
}

// TestTimeoutLargeBodyStreams verifies that a response larger than
// MaxBodyBytes is streamed through intact.
//
// TestTimeoutLargeBodyStreams 验证：超过 MaxBodyBytes 的响应会完整透传。
func TestTimeoutLargeBodyStreams(t *testing.T) {
	mw := TimeoutWithConfig(TimeoutConfig{
		Timeout:      time.Second,
		MaxBodyBytes: 8,
	})
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("0123456789abcdef"))
	}))

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if w.Body.String() != "0123456789abcdef" {
		t.Fatalf("expected full body, got %q", w.Body.String())
	}
}

// TestTimeoutCustomOnTimeout verifies that a custom OnTimeout handler writes
// the timeout response.
//
// TestTimeoutCustomOnTimeout 验证：自定义 OnTimeout 处理器会写入超时响应。
func TestTimeoutCustomOnTimeout(t *testing.T) {
	block := make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(block) }) }
	t.Cleanup(release)

	mw := TimeoutWithConfig(TimeoutConfig{
		Timeout: 20 * time.Millisecond,
		OnTimeout: func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusGatewayTimeout)
			w.Write([]byte("custom timeout"))
		},
	})
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-block
	}))

	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
		done <- w
	}()

	select {
	case w := <-done:
		if w.Code != http.StatusGatewayTimeout {
			t.Fatalf("expected 504, got %d", w.Code)
		}
		if w.Body.String() != "custom timeout" {
			t.Fatalf("expected custom body, got %q", w.Body.String())
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("OnTimeout was not invoked")
	}
	release()
}

// TestTimeoutPanicPropagates verifies that a panic still reaches an outer
// Recoverer when the handler runs in its own goroutine.
//
// TestTimeoutPanicPropagates 验证：handler 在独立 goroutine 中运行时，panic
// 仍能传递给外层 Recoverer。
func TestTimeoutPanicPropagates(t *testing.T) {
	mw := Timeout(time.Second)
	h := Recoverer(mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	})))

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
}

// TestTimeoutWriterPoolReset verifies that a writer taken from the pool is
// clean: no buffered body, no headers, and no state from a previous request.
//
// TestTimeoutWriterPoolReset 验证：从池中取出的 writer 是干净的——没有残留
// 响应体、响应头或上一请求的状态。
func TestTimeoutWriterPoolReset(t *testing.T) {
	tw := acquireTimeoutWriter(httptest.NewRecorder(), 1024)
	tw.Header().Set("X-Test", "one")
	tw.Write([]byte("body"))
	if got := tw.buf.Len(); got != 4 {
		t.Fatalf("expected 4 buffered bytes, got %d", got)
	}
	releaseTimeoutWriter(tw)

	tw2 := acquireTimeoutWriter(httptest.NewRecorder(), 1024)
	defer releaseTimeoutWriter(tw2)

	if got := tw2.buf.Len(); got != 0 {
		t.Fatalf("expected empty buffer, got %d bytes", got)
	}
	if got := tw2.Header().Get("X-Test"); got != "" {
		t.Fatalf("expected empty header, got %q", got)
	}
	if tw2.status != 0 || tw2.wroteHeader || tw2.timedOut || tw2.streamed {
		t.Fatalf("expected zero state, got status=%d wroteHeader=%v timedOut=%v streamed=%v",
			tw2.status, tw2.wroteHeader, tw2.timedOut, tw2.streamed)
	}
}

// TestTimeoutPoolNoDataLeak verifies that two sequential requests do not leak
// body or headers into each other through the pooled writer.
//
// TestTimeoutPoolNoDataLeak 验证：两个顺序请求不会通过池化 writer 互相泄漏
// 响应体或响应头。
func TestTimeoutPoolNoDataLeak(t *testing.T) {
	mw := Timeout(time.Second)

	h1 := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Test", "first")
		w.Write([]byte("first body"))
	}))
	w1 := httptest.NewRecorder()
	h1.ServeHTTP(w1, httptest.NewRequest("GET", "/", nil))
	if got := w1.Body.String(); got != "first body" {
		t.Fatalf("expected first body, got %q", got)
	}

	h2 := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("second body"))
	}))
	w2 := httptest.NewRecorder()
	h2.ServeHTTP(w2, httptest.NewRequest("GET", "/", nil))
	if got := w2.Body.String(); got != "second body" {
		t.Fatalf("expected second body, got %q", got)
	}
	if got := w2.Header().Get("X-Test"); got != "" {
		t.Fatalf("expected no leaked header, got %q", got)
	}
}
