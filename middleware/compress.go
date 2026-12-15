package middleware

import (
	"bufio"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// Compress returns middleware that compresses the response body using one of
// the supported encodings. The encoding is negotiated from the request's
// Accept-Encoding header; when the client does not accept any supported
// encoding the response is passed through uncompressed.
//
// An optional compression level may be passed (0-9, or the gzip package
// constants NoCompression / BestSpeed / DefaultCompression / BestCompression).
// When omitted, DefaultCompression (-1) is used.
//
// Supported encodings (all from the standard library):
//   - gzip   (compress/gzip)
//   - deflate (compress/zlib per RFC 2616)
//
// Compress 返回一个压缩响应体的中间件。编码通过请求的 Accept-Encoding 头协商；
// 当客户端不接受任何支持的编码时，响应不压缩。
//
// 可指定可选的压缩级别（0-9，或 gzip 包的常量和
// NoCompression / BestSpeed / DefaultCompression / BestCompression）。
// 省略时使用 DefaultCompression (-1)。
//
// 支持的编码（均来自标准库）：
//   - gzip    (compress/gzip)
//   - deflate (compress/zlib，遵循 RFC 2616)
func Compress(level ...int) func(next http.Handler) http.Handler {
	lvl := flate.DefaultCompression
	if len(level) > 0 {
		lvl = level[0]
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			enc := negotiateEncoding(r.Header.Get("Accept-Encoding"))
			if enc == "" {
				next.ServeHTTP(w, r)
				return
			}

			cw := &compressResponseWriter{
				ResponseWriter: w,
				encoding:       enc,
				level:          lvl,
			}
			defer func() { _ = cw.Close() }()

			next.ServeHTTP(cw, r)
		})
	}
}

// --- encoding negotiation ---------------------------------------------------

// negotiateEncoding picks the supported encoding with the highest q-value in
// the Accept-Encoding header. Encodings with q=0 are rejected; identity is the
// implicit no-compression default and is never selected. Returns "" when no
// supported encoding is acceptable.
//
// negotiateEncoding 选择 Accept-Encoding 中 q 值最高且受支持的编码。q=0 的编码
// 被拒绝；identity 是隐式的不压缩默认值，不会被选中。没有可接受的受支持编码
// 时返回 ""。
func negotiateEncoding(ae string) string {
	best := ""
	bestQ := 0.0

	for _, part := range strings.Split(ae, ",") {
		fields := strings.Split(part, ";")
		enc := strings.ToLower(strings.TrimSpace(fields[0]))
		q := 1.0
		for _, param := range fields[1:] {
			key, value, found := strings.Cut(param, "=")
			if !found || !strings.EqualFold(strings.TrimSpace(key), "q") {
				continue
			}
			v, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil {
				v = 0
			}
			q = v
		}

		if q <= 0 {
			continue
		}
		switch enc {
		case "gzip", "deflate":
			if q > bestQ {
				best = enc
				bestQ = q
			}
		}
	}
	return best
}

// --- response writer wrapper ------------------------------------------------

type compressResponseWriter struct {
	http.ResponseWriter
	encoding string
	level    int
	writer   io.WriteCloser
	buf      *bufio.Writer
	skip     bool
	once     sync.Once
}

func (cw *compressResponseWriter) WriteHeader(code int) {
	// 204/304 carry no body; do not advertise an encoding.
	//
	// 204/304 没有响应体，不应声明内容编码。
	if code == http.StatusNoContent || code == http.StatusNotModified {
		cw.skip = true
		cw.ResponseWriter.WriteHeader(code)
		return
	}
	// Informational responses are forwarded without starting compression.
	//
	// 信息性响应直接透传，不启动压缩。
	if code >= 100 && code < 200 {
		cw.ResponseWriter.WriteHeader(code)
		return
	}
	cw.prepareHeaders()
	cw.ResponseWriter.WriteHeader(code)
}

func (cw *compressResponseWriter) prepareHeaders() {
	cw.once.Do(func() {
		cw.ResponseWriter.Header().Del("Content-Length")
		cw.ResponseWriter.Header().Set("Content-Encoding", cw.encoding)
		cw.ResponseWriter.Header().Add("Vary", "Accept-Encoding")
	})
}

func (cw *compressResponseWriter) initWriter() {
	switch cw.encoding {
	case "gzip":
		cw.writer, _ = gzip.NewWriterLevel(cw.ResponseWriter, cw.level)
	case "deflate":
		cw.writer, _ = zlib.NewWriterLevel(cw.ResponseWriter, cw.level)
	}
	cw.buf = bufio.NewWriterSize(cw.writer, 4096)
}

func (cw *compressResponseWriter) Write(b []byte) (int, error) {
	if cw.skip {
		return cw.ResponseWriter.Write(b)
	}
	cw.prepareHeaders()
	if cw.buf == nil {
		cw.initWriter()
	}
	return cw.buf.Write(b)
}

func (cw *compressResponseWriter) Flush() {
	if cw.skip {
		if f, ok := cw.ResponseWriter.(http.Flusher); ok {
			f.Flush()
		}
		return
	}
	if cw.buf == nil {
		return
	}
	_ = cw.buf.Flush()
	if gw, ok := cw.writer.(*gzip.Writer); ok {
		_ = gw.Flush()
	}
	if f, ok := cw.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (cw *compressResponseWriter) Close() error {
	if cw.skip || cw.buf == nil {
		return nil
	}
	if err := cw.buf.Flush(); err != nil {
		return err
	}
	return cw.writer.Close()
}
