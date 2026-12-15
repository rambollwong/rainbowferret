package middleware

import (
	"log"
	"math/rand/v2"
	"net/http"
	"time"
)

// responseWriter wraps http.ResponseWriter to capture the status code and the
// number of bytes written to the response body.
//
// responseWriter 包装 http.ResponseWriter，用于捕获状态码和写入响应体的字节数。
type responseWriter struct {
	http.ResponseWriter
	status int
	size   int
}

// WriteHeader captures the status code and delegates to the underlying writer.
//
// WriteHeader 捕获状态码并委托给底层 writer。
func (rw *responseWriter) WriteHeader(code int) {
	rw.status = code
	rw.ResponseWriter.WriteHeader(code)
}

// Write captures the number of bytes written. If WriteHeader has not been
// called explicitly it defaults to 200 OK.
//
// Write 捕获写入的字节数。若 WriteHeader 未被显式调用则默认为 200 OK。
func (rw *responseWriter) Write(b []byte) (int, error) {
	if rw.status == 0 {
		rw.status = http.StatusOK
	}
	n, err := rw.ResponseWriter.Write(b)
	rw.size += n
	return n, err
}

// Logger returns middleware that logs every request using the standard log
// package. The log line includes method, path, status code, duration, and
// response body size.
//
// Format: METHOD /path 200 1.234ms 42B
//
// Logger 返回一个使用标准 log 包记录每个请求的中间件。
// 日志行包含方法、路径、状态码、耗时和响应体大小。
//
// 格式: METHOD /path 200 1.234ms 42B
func Logger() func(next http.Handler) http.Handler {
	return LoggerWithConfig(LoggerConfig{})
}

// LogEntry is the structured access-log record passed to LoggerConfig.OnLog.
//
// LogEntry 是传给 LoggerConfig.OnLog 的结构化访问日志记录。
type LogEntry struct {
	Method    string
	Path      string
	Status    int
	Duration  time.Duration
	Bytes     int
	RequestID string
	ClientIP  string
	Slow      bool
}

// LoggerConfig holds the configuration for the Logger middleware.
//
// LoggerConfig 存储 Logger 中间件的配置。
type LoggerConfig struct {
	// Logf is the function used to emit log lines. When nil, log.Printf is used.
	// It is ignored when OnLog is set.
	//
	// Logf 是用于输出日志行的函数。为 nil 时使用 log.Printf。
	// 设置 OnLog 时忽略 Logf。
	Logf func(format string, args ...any)

	// OnLog receives a structured entry for every request. When set, it takes
	// precedence over Logf.
	//
	// OnLog 为每个请求接收结构化记录。设置后优先于 Logf。
	OnLog func(LogEntry)

	// SlowThreshold marks requests at or above this duration as slow in
	// LogEntry.Slow. Zero disables the marker.
	//
	// SlowThreshold 将耗时达到或超过该值的请求标记为慢请求（LogEntry.Slow）。
	// 零值禁用。
	SlowThreshold time.Duration

	// SampleRate samples access-log emission. Values <= 0 or >= 1 log every
	// request; values in (0, 1) log probabilistically. Sampling affects only
	// logging; the request always runs.
	//
	// SampleRate 控制访问日志采样。<= 0 或 >= 1 时记录所有请求；
	// (0, 1) 之间按概率记录。采样只影响日志，请求始终执行。
	SampleRate float64
}

// LoggerWithConfig returns a Logger middleware configured with cfg.
//
// LoggerWithConfig 返回使用 cfg 配置的 Logger 中间件。
func LoggerWithConfig(cfg LoggerConfig) func(next http.Handler) http.Handler {
	logf := cfg.Logf
	if logf == nil {
		logf = log.Printf
	}
	onLog := cfg.OnLog

	sampleRate := cfg.SampleRate
	if sampleRate <= 0 || sampleRate >= 1 {
		sampleRate = 1
	}
	slowThreshold := cfg.SlowThreshold

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if sampleRate < 1 && rand.Float64() >= sampleRate {
				next.ServeHTTP(w, r)
				return
			}

			start := time.Now()
			rw := &responseWriter{ResponseWriter: w}
			next.ServeHTTP(rw, r)

			status := rw.status
			if status == 0 {
				status = http.StatusOK
			}
			duration := time.Since(start).Truncate(time.Microsecond)
			entry := LogEntry{
				Method:    r.Method,
				Path:      r.URL.RequestURI(),
				Status:    status,
				Duration:  duration,
				Bytes:     rw.size,
				RequestID: GetRequestID(r.Context()),
				ClientIP:  GetClientIP(r.Context()),
				Slow:      slowThreshold > 0 && duration >= slowThreshold,
			}
			if onLog != nil {
				onLog(entry)
				return
			}
			if entry.Slow {
				logf("%s %s %d %v %dB slow",
					entry.Method,
					entry.Path,
					entry.Status,
					entry.Duration,
					entry.Bytes,
				)
				return
			}
			logf("%s %s %d %v %dB",
				entry.Method,
				entry.Path,
				entry.Status,
				entry.Duration,
				entry.Bytes,
			)
		})
	}
}
