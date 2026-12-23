package handler

import (
	"net/http"
	"reflect"

	"github.com/rambollwong/rainbowferret/binder"
	"github.com/rambollwong/rainbowferret/httperr"
	"github.com/rambollwong/rainbowferret/render"
)

// HandleT wraps a generic HandlerFunc into a standard http.HandlerFunc. It
// binds the request into T with bind and renders every response with
// renderer. A nil bind falls back to binder.Bind; a nil renderer falls back to
// render.JSON. The code returned by the handler is used as the response
// status; a zero code falls back to 204 No Content when the response is nil
// and 200 OK otherwise. An error returned by the renderer is reported through
// the context ErrorHandler (see WithErrorHandler).
//
// Errors returned by handlerFn: the returned code is ignored, a
// *httperr.HTTPError is rendered as-is; any other error is reported through
// the context ErrorHandler (see WithErrorHandler) and rendered as a fixed 500
// response, so internal details are not exposed.
//
// HandleT 将泛型 HandlerFunc 包装为标准 http.HandlerFunc。
// 它用 bind 将请求绑定为 T，并用 renderer 渲染每一种响应。bind 为 nil 时
// 回退到 binder.Bind；renderer 为 nil 时回退到 render.JSON。处理器返回的 code
// 用作响应状态码；code 为 0 时，响应为 nil 则回退为 204 No Content，否则回退为
// 200 OK。renderer 返回的错误通过 context 中的 ErrorHandler（见 WithErrorHandler）
// 上报。
//
// handlerFn 返回的错误：忽略其返回的 code，*httperr.HTTPError 原样渲染；
// 其他错误通过 context 中的 ErrorHandler（见 WithErrorHandler）上报，并渲染为
// 固定的 500 响应，避免内部细节泄露给客户端。
func HandleT[T, R any](handlerFn HandlerFunc[T, R], bind Binder, renderer Render) func(w http.ResponseWriter, r *http.Request) {
	if bind == nil {
		bind = binder.Bind
	}
	if renderer == nil {
		renderer = render.JSON
	}
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		write := func(code int, v any) {
			if err := renderer(w, r, code, v); err != nil {
				reportInternalError(ctx, r, err)
			}
		}

		var req T
		if err := bindRequest(r, &req, bind); err != nil {
			e, ok := err.(*httperr.HTTPError)
			if !ok {
				e = httperr.BadRequest(err.Error())
			}
			write(e.Code, e)
			return
		}
		// do something with req
		code, res, err := handlerFn(ctx, req)
		if err != nil {
			if e, ok := err.(*httperr.HTTPError); ok {
				write(e.Code, e)
			} else {
				reportInternalError(ctx, r, err)
				write(http.StatusInternalServerError, httperr.Internal("internal server error"))
			}
			return
		}
		// then write response to w
		if IsNil(res) {
			if code == 0 {
				code = http.StatusNoContent
			}
			write(code, nil)
			return
		}
		if code == 0 {
			code = http.StatusOK
		}
		write(code, res)
	}
}

// bindRequest binds the request into target using bind. When T is a pointer
// type it first allocates the pointed-to zero value so the binder receives a
// pointer to a struct (not a pointer to a pointer), which form/param filling
// requires.
//
// bindRequest 使用 bind 将请求绑定到 target。当 T 是指针类型时，先分配其
// 指向的零值，使 binder 接收到指向结构体的指针（而非指向指针的指针），满足
// 表单/参数填充要求。
func bindRequest[T any](r *http.Request, target *T, bind Binder) error {
	rv := reflect.ValueOf(target)
	if rv.Kind() == reflect.Pointer && !rv.IsNil() {
		elem := rv.Elem()
		if elem.Kind() == reflect.Pointer {
			if elem.IsNil() {
				elem.Set(reflect.New(elem.Type().Elem()))
			}
			return bind(r, elem.Interface())
		}
	}
	return bind(r, target)
}
