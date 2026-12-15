package middleware

import (
	"compress/gzip"
	"compress/zlib"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCompressGzip(t *testing.T) {
	mw := Compress()
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("hello compress"))
	}))

	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != 200 {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	ce := w.Header().Get("Content-Encoding")
	if ce != "gzip" {
		t.Fatalf("expected gzip, got %q", ce)
	}

	zr, _ := gzip.NewReader(w.Body)
	raw, _ := io.ReadAll(zr)
	zr.Close()
	if string(raw) != "hello compress" {
		t.Fatalf("wrong body: %q", string(raw))
	}
}

func TestCompressDeflate(t *testing.T) {
	mw := Compress()
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("hello deflate"))
	}))

	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Accept-Encoding", "deflate")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	ce := w.Header().Get("Content-Encoding")
	if ce != "deflate" {
		t.Fatalf("expected deflate, got %q", ce)
	}

	zr, _ := zlib.NewReader(w.Body)
	raw, _ := io.ReadAll(zr)
	zr.Close()
	if string(raw) != "hello deflate" {
		t.Fatalf("wrong body: %q", string(raw))
	}
}

func TestCompressNoEncoding(t *testing.T) {
	mw := Compress()
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("plain"))
	}))

	r := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Header().Get("Content-Encoding") != "" {
		t.Fatal("expected no Content-Encoding header")
	}
}

func TestCompressQZero(t *testing.T) {
	mw := Compress()
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("plain"))
	}))

	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Accept-Encoding", "gzip;q=0")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if ce := w.Header().Get("Content-Encoding"); ce != "" {
		t.Fatalf("expected no Content-Encoding, got %q", ce)
	}
	if got := w.Body.String(); got != "plain" {
		t.Fatalf("expected plain body, got %q", got)
	}
}

func TestCompressQWeight(t *testing.T) {
	mw := Compress()
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("weighted"))
	}))

	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Accept-Encoding", "gzip;q=0.1, deflate")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if ce := w.Header().Get("Content-Encoding"); ce != "deflate" {
		t.Fatalf("expected deflate, got %q", ce)
	}
	zr, err := zlib.NewReader(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(zr)
	_ = zr.Close()
	if string(raw) != "weighted" {
		t.Fatalf("wrong body: %q", string(raw))
	}
}

func TestCompressNoContent(t *testing.T) {
	mw := Compress()
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", w.Code)
	}
	if ce := w.Header().Get("Content-Encoding"); ce != "" {
		t.Fatalf("expected no Content-Encoding for 204, got %q", ce)
	}
}

func TestCompressNotModified(t *testing.T) {
	mw := Compress()
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotModified)
	}))

	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != http.StatusNotModified {
		t.Fatalf("expected 304, got %d", w.Code)
	}
	if ce := w.Header().Get("Content-Encoding"); ce != "" {
		t.Fatalf("expected no Content-Encoding for 304, got %q", ce)
	}
}

func TestCompressVary(t *testing.T) {
	mw := Compress()
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("vary"))
	}))

	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if !strings.Contains(w.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("expected Vary: Accept-Encoding, got %q", w.Header().Get("Vary"))
	}
}

// TestCompressQSpaces verifies that q parameters with spaces are parsed
// correctly.
//
// TestCompressQSpaces 验证：带空格的 q 参数能被正确解析。
func TestCompressQSpaces(t *testing.T) {
	mw := Compress()
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("plain"))
	}))

	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Accept-Encoding", "gzip; q = 0")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if ce := w.Header().Get("Content-Encoding"); ce != "" {
		t.Fatalf("expected no Content-Encoding, got %q", ce)
	}
	if got := w.Body.String(); got != "plain" {
		t.Fatalf("expected plain body, got %q", got)
	}
}

// TestCompressIdentityQZeroFallsBack verifies the documented fallback when
// the client rejects identity and no supported encoding is acceptable.
//
// TestCompressIdentityQZeroFallsBack 验证：客户端拒绝 identity 且没有可接受的
// 支持编码时，按文档回退为不压缩。
func TestCompressIdentityQZeroFallsBack(t *testing.T) {
	mw := Compress()
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("plain"))
	}))

	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Accept-Encoding", "identity;q=0")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if ce := w.Header().Get("Content-Encoding"); ce != "" {
		t.Fatalf("expected no Content-Encoding, got %q", ce)
	}
	if got := w.Body.String(); got != "plain" {
		t.Fatalf("expected plain body, got %q", got)
	}
}
