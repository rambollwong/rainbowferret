package util

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/rambollwong/rainbowferret/types"
)

type bindReq struct {
	Name    string   `json:"name" form:"name" xml:"name"`
	Age     int      `json:"age" form:"age" xml:"age"`
	Active  bool     `json:"active" form:"active" xml:"active"`
	Tags    []string `form:"tags"`
	Default string   // no tag, falls back to field name
}

func TestBindJSON(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"ramboll","age":18,"active":true}`))
	r.Header.Set("Content-Type", "application/json")

	var v bindReq
	if err := Bind(r, &v); err != nil {
		t.Fatalf("Bind error: %v", err)
	}
	if v.Name != "ramboll" || v.Age != 18 || !v.Active {
		t.Fatalf("unexpected struct: %+v", v)
	}
}

func TestBindForm(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("name=ramboll&age=18&active=true"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	var v bindReq
	if err := Bind(r, &v); err != nil {
		t.Fatalf("Bind error: %v", err)
	}
	if v.Name != "ramboll" || v.Age != 18 || !v.Active {
		t.Fatalf("unexpected struct: %+v", v)
	}
}

func TestBindQueryFallback(t *testing.T) {
	// No Content-Type: falls back to query/form binding, like Gin.
	r := httptest.NewRequest(http.MethodGet, "/?name=ramboll&age=18&active=true", nil)

	var v bindReq
	if err := Bind(r, &v); err != nil {
		t.Fatalf("Bind error: %v", err)
	}
	if v.Name != "ramboll" || v.Age != 18 || !v.Active {
		t.Fatalf("unexpected struct: %+v", v)
	}
}

func TestBindUnsupportedMediaType(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("plain text"))
	r.Header.Set("Content-Type", "text/plain")

	var v bindReq
	err := Bind(r, &v)
	if err == nil {
		t.Fatal("expected error for unsupported media type")
	}
	he, ok := err.(*types.HTTPError)
	if !ok {
		t.Fatalf("expected *types.HTTPError, got %T", err)
	}
	if he.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415, got %d", he.Code)
	}
}

func TestDecodeFormURLEncoded(t *testing.T) {
	body := "name=ramboll&age=18&active=true&tags=a&tags=b&Default=x"
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	var v bindReq
	if err := DecodeForm(r, &v); err != nil {
		t.Fatalf("DecodeForm error: %v", err)
	}
	if v.Name != "ramboll" || v.Age != 18 || !v.Active {
		t.Fatalf("unexpected struct: %+v", v)
	}
	if len(v.Tags) != 2 || v.Tags[0] != "a" || v.Tags[1] != "b" {
		t.Fatalf("unexpected tags: %v", v.Tags)
	}
	if v.Default != "x" {
		t.Fatalf("unexpected Default: %q", v.Default)
	}
}

func TestDecodeFormMultipart(t *testing.T) {
	body := "--b\r\nContent-Disposition: form-data; name=\"name\"\r\n\r\nramboll\r\n--b\r\nContent-Disposition: form-data; name=\"age\"\r\n\r\n25\r\n--b--\r\n"
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	r.Header.Set("Content-Type", "multipart/form-data; boundary=b")

	var v bindReq
	if err := DecodeForm(r, &v); err != nil {
		t.Fatalf("DecodeForm error: %v", err)
	}
	if v.Name != "ramboll" || v.Age != 25 {
		t.Fatalf("unexpected struct: %+v", v)
	}
}

func TestDecodeFormIntoValues(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("a=1&b=2&b=3"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	var vals url.Values
	if err := DecodeForm(r, &vals); err != nil {
		t.Fatalf("DecodeForm error: %v", err)
	}
	if vals.Get("a") != "1" || len(vals["b"]) != 2 {
		t.Fatalf("unexpected values: %v", vals)
	}
}

func TestDecodeFormRejectsNonForm(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"a":1}`))
	r.Header.Set("Content-Type", "application/json")

	var v bindReq
	err := DecodeForm(r, &v)
	if err == nil {
		t.Fatal("expected error for non-form content type")
	}
	he, ok := err.(*types.HTTPError)
	if !ok {
		t.Fatalf("expected *types.HTTPError, got %T", err)
	}
	if he.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415, got %d", he.Code)
	}
}

func TestBindXML(t *testing.T) {
	body := `<bindReq><name>ramboll</name><age>18</age><active>true</active></bindReq>`
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/xml")

	var v bindReq
	if err := Bind(r, &v); err != nil {
		t.Fatalf("Bind error: %v", err)
	}
	if v.Name != "ramboll" || v.Age != 18 || !v.Active {
		t.Fatalf("unexpected struct: %+v", v)
	}
}

func TestDecodeXMLRejectsNonXML(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"a":1}`))
	r.Header.Set("Content-Type", "application/json")

	var v bindReq
	err := DecodeXML(r, &v)
	if err == nil {
		t.Fatal("expected error for non-xml content type")
	}
	he, ok := err.(*types.HTTPError)
	if !ok {
		t.Fatalf("expected *types.HTTPError, got %T", err)
	}
	if he.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415, got %d", he.Code)
	}
}

// formDecoded implements FormDecoder and carries no struct tags.
//
// formDecoded 实现 FormDecoder，且不带任何结构体 tag。
type formDecoded struct {
	Name string
	Age  string
}

func (f *formDecoded) DecodeForm(r *http.Request) error {
	f.Name = r.FormValue("name")
	f.Age = r.FormValue("age")
	return nil
}

func TestBindFormDecoder(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("name=alice&age=18"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	var v formDecoded
	if err := Bind(r, &v); err != nil {
		t.Fatalf("Bind error: %v", err)
	}
	if v.Name != "alice" || v.Age != "18" {
		t.Fatalf("unexpected struct: %+v", v)
	}
}

func TestDecodeFormWithFormDecoder(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("name=bob"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	var v formDecoded
	if err := DecodeForm(r, &v); err != nil {
		t.Fatalf("DecodeForm error: %v", err)
	}
	if v.Name != "bob" {
		t.Fatalf("expected bob, got %q", v.Name)
	}
}

// paramDecoded implements ParamDecoder and carries no struct tags.
//
// paramDecoded 实现 ParamDecoder，且不带任何结构体 tag。
type paramDecoded struct {
	ID string
}

func (p *paramDecoded) DecodeParam(r *http.Request) error {
	p.ID = r.PathValue("id")
	if p.ID == "" {
		p.ID = r.URL.Query().Get("id")
	}
	return nil
}

func TestBindParamDecoderJSON(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/users/42", strings.NewReader(`{}`))
	r.Header.Set("Content-Type", "application/json")
	r.SetPathValue("id", "42")

	var v paramDecoded
	if err := Bind(r, &v); err != nil {
		t.Fatalf("Bind error: %v", err)
	}
	if v.ID != "42" {
		t.Fatalf("expected 42, got %q", v.ID)
	}
}

// formDecoderWithParamTag implements FormDecoder while keeping a `param` tag
// field, proving the param portion still uses tag filling.
//
// formDecoderWithParamTag 实现 FormDecoder，同时保留 `param` tag 字段，
// 用于验证参数部分仍然走 tag 填充。
type formDecoderWithParamTag struct {
	FromForm  string
	FromParam string `param:"pid"`
}

func (f *formDecoderWithParamTag) DecodeForm(r *http.Request) error {
	f.FromForm = r.FormValue("f")
	return nil
}

func TestBindFormDecoderKeepsParamTag(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("f=hello"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.SetPathValue("pid", "p1")

	var v formDecoderWithParamTag
	if err := Bind(r, &v); err != nil {
		t.Fatalf("Bind error: %v", err)
	}
	if v.FromForm != "hello" {
		t.Fatalf("expected FromForm=hello, got %q", v.FromForm)
	}
	if v.FromParam != "p1" {
		t.Fatalf("expected FromParam=p1 via param tag, got %q", v.FromParam)
	}
}

// bothDecoded implements both decoders.
//
// bothDecoded 同时实现两个接口。
type bothDecoded struct {
	Form  string
	Param string
}

func (b *bothDecoded) DecodeForm(r *http.Request) error {
	b.Form = r.FormValue("f")
	return nil
}

func (b *bothDecoded) DecodeParam(r *http.Request) error {
	b.Param = r.URL.Query().Get("p")
	return nil
}

func TestBindBothDecoders(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/?p=qv", strings.NewReader("f=fv"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	var v bothDecoded
	if err := Bind(r, &v); err != nil {
		t.Fatalf("Bind error: %v", err)
	}
	if v.Form != "fv" || v.Param != "qv" {
		t.Fatalf("unexpected struct: %+v", v)
	}
}

// failFormDecoder always fails, to verify error propagation.
//
// failFormDecoder 总是失败，用于验证错误传播。
type failFormDecoder struct{}

func (failFormDecoder) DecodeForm(r *http.Request) error { return errors.New("form boom") }

func TestBindFormDecoderError(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("a=1"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	var v failFormDecoder
	err := Bind(r, &v)
	if err == nil || !strings.Contains(err.Error(), "form boom") {
		t.Fatalf("expected form boom error, got %v", err)
	}
}

// TestBindURLParamOverridesForm verifies that URL parameters take precedence
// over form values when both target the same field.
//
// TestBindURLParamOverridesForm 验证：同一字段同时命中 URL 参数与表单值时，
// URL 参数优先。
func TestBindURLParamOverridesForm(t *testing.T) {
	type req struct {
		Value string `form:"value" param:"pid"`
	}

	tests := []struct {
		name      string
		target    string
		pathValue string
		body      string
		want      string
	}{
		{"path wins", "/items/x?pid=from-query", "from-path", "value=from-form", "from-path"},
		{"query wins", "/items/x?pid=from-query", "", "value=from-form", "from-query"},
		{"form fallback", "/items/x", "", "value=from-form", "from-form"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, tc.target, strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if tc.pathValue != "" {
				r.SetPathValue("pid", tc.pathValue)
			}

			var got req
			if err := Bind(r, &got); err != nil {
				t.Fatalf("Bind error: %v", err)
			}
			if got.Value != tc.want {
				t.Fatalf("expected %q, got %q", tc.want, got.Value)
			}
		})
	}
}

// TestBindBodyLimit verifies that bodies over MaxBodyBytes produce a 413
// HTTPError.
//
// TestBindBodyLimit 验证：超过 MaxBodyBytes 的请求体返回 413 HTTPError。
func TestBindBodyLimit(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"a very long name that exceeds the limit"}`))
	r.Header.Set("Content-Type", "application/json")

	var v struct {
		Name string `json:"name"`
	}
	err := BindWithConfig(r, &v, BindConfig{MaxBodyBytes: 10})

	var httpErr *types.HTTPError
	if !errors.As(err, &httpErr) || httpErr.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 HTTPError, got %v", err)
	}
}

// TestBindWithConfigAllowsBody verifies that a larger configured limit accepts
// the body normally.
//
// TestBindWithConfigAllowsBody 验证：调大配置上限后请求体可正常绑定。
func TestBindWithConfigAllowsBody(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"alice"}`))
	r.Header.Set("Content-Type", "application/json")

	var v struct {
		Name string `json:"name"`
	}
	if err := BindWithConfig(r, &v, BindConfig{MaxBodyBytes: 1024}); err != nil {
		t.Fatalf("Bind error: %v", err)
	}
	if v.Name != "alice" {
		t.Fatalf("expected alice, got %q", v.Name)
	}
}

func TestSetScalar(t *testing.T) {
	tests := []struct {
		name    string
		dst     any
		in      string
		want    any
		wantErr bool
	}{
		{"string", new(string), "x", "x", false},
		{"bool", new(bool), "true", true, false},
		{"bool error", new(bool), "nope", false, true},
		{"int", new(int), "-3", -3, false},
		{"int error", new(int), "x", 0, true},
		{"uint", new(uint), "3", uint(3), false},
		{"uint error", new(uint), "-1", uint(0), true},
		{"float", new(float64), "1.5", 1.5, false},
		{"float error", new(float64), "x", 0.0, true},
		{"unsupported", new(struct{}), "x", struct{}{}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v := reflect.ValueOf(tc.dst).Elem()
			err := setScalar(v, tc.in)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if !tc.wantErr && !reflect.DeepEqual(v.Interface(), tc.want) {
				t.Fatalf("got %v, want %v", v.Interface(), tc.want)
			}
		})
	}
}

func TestFillFromValuesTargets(t *testing.T) {
	values := url.Values{"a": {"1"}}

	var uv url.Values
	if err := fillFromValues(values, &uv); err != nil {
		t.Fatal(err)
	}
	if uv.Get("a") != "1" {
		t.Fatalf("unexpected values: %v", uv)
	}

	var m map[string][]string
	if err := fillFromValues(values, &m); err != nil {
		t.Fatal(err)
	}
	if len(m["a"]) != 1 || m["a"][0] != "1" {
		t.Fatalf("unexpected map: %v", m)
	}

	if err := fillFromValues(values, 42); err == nil {
		t.Fatal("expected non-pointer error")
	}
	if err := fillFromValues(values, new(int)); err == nil {
		t.Fatal("expected non-struct error")
	}
}

func TestFillFromParamsPathAndQuery(t *testing.T) {
	type req struct {
		ID   int    `param:"id"`
		Name string `param:"name"`
	}

	r := httptest.NewRequest("GET", "/?name=alice&id=bad", nil)
	r.SetPathValue("id", "42")

	var v req
	if err := fillFromParams(r, &v); err != nil {
		t.Fatalf("fill error: %v", err)
	}
	if v.ID != 42 || v.Name != "alice" {
		t.Fatalf("unexpected value: %+v", v)
	}

	r2 := httptest.NewRequest("GET", "/?id=bad", nil)
	var v2 req
	if err := fillFromParams(r2, &v2); err == nil {
		t.Fatal("expected parse error")
	}
}

func TestHandleTBindError(t *testing.T) {
	h := HandleT(func(_ context.Context, _ struct{}) (struct{}, error) {
		return struct{}{}, nil
	})

	r := httptest.NewRequest("POST", "/", strings.NewReader(`{bad`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h(w, r)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestHandleTNoContent(t *testing.T) {
	type req struct{}
	type res struct{}

	h := HandleT(func(_ context.Context, _ req) (*res, error) {
		return nil, nil
	})

	w := httptest.NewRecorder()
	h(w, httptest.NewRequest("GET", "/", nil))

	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", w.Code)
	}
}
