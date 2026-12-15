package middleware

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// RateLimitConfig configures the RateLimit middleware. Rate is tokens per
// second; Burst is the bucket size. Values <= 0 use 10 rps and a burst of 10.
// The default key is the client IP without the port.
//
// RateLimitConfig 配置 RateLimit 中间件。Rate 是每秒令牌数，Burst 是桶容量。
// <= 0 时使用 10 rps、桶容量 10。默认按去掉端口的客户端 IP 分桶。
type RateLimitConfig struct {
	Rate    float64
	Burst   int
	KeyFunc func(*http.Request) string
	OnLimit http.HandlerFunc
}

type rateBucket struct {
	tokens float64
	last   time.Time
}

type rateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*rateBucket
	rate    float64
	burst   float64
}

// RateLimit returns middleware that enforces a per-key token bucket. Requests
// over the limit receive 429 Too Many Requests with a Retry-After header, or
// are handled by cfg.OnLimit when set.
//
// RateLimit 返回按 key 执行令牌桶限流的中间件。超限请求返回 429 Too Many
// Requests 并带 Retry-After 头；设置 cfg.OnLimit 时改由它处理。
func RateLimit(cfg RateLimitConfig) func(next http.Handler) http.Handler {
	rate := cfg.Rate
	if rate <= 0 {
		rate = 10
	}
	burst := cfg.Burst
	if burst <= 0 {
		burst = int(rate)
		if burst < 1 {
			burst = 1
		}
	}

	keyFunc := cfg.KeyFunc
	if keyFunc == nil {
		keyFunc = func(r *http.Request) string { return stripPort(r.RemoteAddr) }
	}

	onLimit := cfg.OnLimit
	if onLimit == nil {
		onLimit = func(w http.ResponseWriter, r *http.Request) {
			retry := int(math.Ceil(1 / rate))
			if retry < 1 {
				retry = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(retry))
			w.WriteHeader(http.StatusTooManyRequests)
		}
	}

	limiter := &rateLimiter{
		buckets: make(map[string]*rateBucket),
		rate:    rate,
		burst:   float64(burst),
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !limiter.allow(keyFunc(r)) {
				onLimit.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (l *rateLimiter) allow(key string) bool {
	now := time.Now()

	l.mu.Lock()
	defer l.mu.Unlock()

	b, ok := l.buckets[key]
	if !ok {
		b = &rateBucket{tokens: l.burst, last: now}
		l.buckets[key] = b
		if len(l.buckets) > 10000 {
			l.cleanupLocked(now)
		}
	}

	if elapsed := now.Sub(b.last).Seconds(); elapsed > 0 {
		b.tokens += elapsed * l.rate
		if b.tokens > l.burst {
			b.tokens = l.burst
		}
		b.last = now
	}

	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

func (l *rateLimiter) cleanupLocked(now time.Time) {
	for k, b := range l.buckets {
		if now.Sub(b.last) > 10*time.Minute {
			delete(l.buckets, k)
		}
	}
}
