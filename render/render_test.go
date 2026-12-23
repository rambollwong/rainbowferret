package render

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteJSON(t *testing.T) {
	w := httptest.NewRecorder()
	if err := WriteJSON(w, 201, map[string]string{"hello": "world"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if w.Code != 201 {
		t.Fatalf("expected 201, got %d", w.Code)
	}
	ct := w.Header().Get("Content-Type")
	if ct != "application/json; charset=utf-8" {
		t.Fatalf("wrong content-type: %q", ct)
	}
	var body map[string]string
	json.NewDecoder(w.Body).Decode(&body)
	if body["hello"] != "world" {
		t.Fatalf("wrong body: %v", body)
	}
}

func TestWriteNoContent(t *testing.T) {
	w := httptest.NewRecorder()
	WriteNoContent(w)

	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", w.Code)
	}
	if w.Body.Len() != 0 {
		t.Fatalf("expected empty body")
	}
}

func TestWriteText(t *testing.T) {
	w := httptest.NewRecorder()
	if err := WriteText(w, 200, "hello"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if w.Body.String() != "hello" {
		t.Fatalf("expected hello, got %q", w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Fatalf("wrong content-type: %q", ct)
	}
}

func TestWriteXML(t *testing.T) {
	type Item struct {
		XMLName struct{} `xml:"item"`
		Value   string   `xml:"value"`
	}
	w := httptest.NewRecorder()
	if err := WriteXML(w, 200, Item{Value: "hello"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if w.Code != 200 {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	ct := w.Header().Get("Content-Type")
	if ct != "application/xml; charset=utf-8" {
		t.Fatalf("wrong content-type: %q", ct)
	}
	expected := xml.Header + "<item><value>hello</value></item>"
	if w.Body.String() != expected {
		t.Fatalf("wrong body: got %q, want %q", w.Body.String(), expected)
	}
}

func TestWriteStream(t *testing.T) {
	w := httptest.NewRecorder()
	if err := WriteStream(w, 200, "text/csv", strings.NewReader("a,b,c")); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if w.Body.String() != "a,b,c" {
		t.Fatalf("wrong body: %q", w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/csv" {
		t.Fatalf("wrong content-type: %q", ct)
	}
}

// TestWriteJSONEncodeError verifies that an encoding failure produces a 500
// response instead of a truncated success response, and returns the error.
//
// TestWriteJSONEncodeError 验证：编码失败会返回 500 而不是被截断的成功响应，
// 并把错误返回给调用方。
func TestWriteJSONEncodeError(t *testing.T) {
	w := httptest.NewRecorder()
	if err := WriteJSON(w, http.StatusOK, make(chan int)); err == nil {
		t.Fatal("expected encode error")
	}

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "internal server error") {
		t.Fatalf("unexpected body: %q", w.Body.String())
	}
}

// TestWriteXMLEncodeError verifies that an encoding failure produces a 500
// response instead of a truncated success response, and returns the error.
//
// TestWriteXMLEncodeError 验证：编码失败会返回 500 而不是被截断的成功响应，
// 并把错误返回给调用方。
func TestWriteXMLEncodeError(t *testing.T) {
	w := httptest.NewRecorder()
	if err := WriteXML(w, http.StatusOK, make(chan int)); err == nil {
		t.Fatal("expected encode error")
	}

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "internal server error") {
		t.Fatalf("unexpected body: %q", w.Body.String())
	}
}

func TestJSON(t *testing.T) {
	w := httptest.NewRecorder()
	if err := JSON(w, httptest.NewRequest(http.MethodGet, "/", nil), http.StatusCreated, map[string]string{"ok": "yes"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("wrong content-type: %q", ct)
	}
	if !strings.Contains(w.Body.String(), `"ok":"yes"`) {
		t.Fatalf("wrong body: %q", w.Body.String())
	}
}

func TestJSONNoContent(t *testing.T) {
	w := httptest.NewRecorder()
	if err := JSON(w, httptest.NewRequest(http.MethodGet, "/", nil), http.StatusNoContent, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", w.Code)
	}
	if w.Body.Len() != 0 {
		t.Fatalf("expected empty body, got %q", w.Body.String())
	}
}

func TestJSONEncodeError(t *testing.T) {
	w := httptest.NewRecorder()
	if err := JSON(w, httptest.NewRequest(http.MethodGet, "/", nil), http.StatusOK, make(chan int)); err == nil {
		t.Fatal("expected encode error")
	}
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
}

// failingWriter is an http.ResponseWriter whose Write always fails.
//
// failingWriter 是一个 Write 总是失败的 http.ResponseWriter。
type failingWriter struct {
	header http.Header
}

func (w *failingWriter) Header() http.Header       { return w.header }
func (w *failingWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }
func (w *failingWriter) WriteHeader(int)           {}

func TestWriteFunctionsReturnWriteError(t *testing.T) {
	type item struct {
		XMLName struct{} `xml:"item"`
		Value   string   `xml:"value"`
	}
	tests := []struct {
		name string
		call func(w http.ResponseWriter) error
	}{
		{"WriteJSON", func(w http.ResponseWriter) error {
			return WriteJSON(w, http.StatusOK, map[string]string{"ok": "yes"})
		}},
		{"WriteText", func(w http.ResponseWriter) error {
			return WriteText(w, http.StatusOK, "hello")
		}},
		{"WriteXML", func(w http.ResponseWriter) error {
			return WriteXML(w, http.StatusOK, item{Value: "hello"})
		}},
		{"WriteStream", func(w http.ResponseWriter) error {
			return WriteStream(w, http.StatusOK, "text/plain", strings.NewReader("hello"))
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := &failingWriter{header: make(http.Header)}
			if err := tc.call(w); err == nil {
				t.Fatal("expected write error")
			}
		})
	}
}
