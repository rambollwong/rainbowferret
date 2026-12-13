package handler

import (
	"net/http"
	"reflect"

	"github.com/rambollwong/rainbowferret/binding"
	"github.com/rambollwong/rainbowferret/httperr"
	"github.com/rambollwong/rainbowferret/render"
)

// HandleT wraps a generic HandlerFunc into a standard http.HandlerFunc.
// It automatically decodes the request body into T, invokes the handler
// function, and writes the result as JSON. When the handler function returns
// a nil value it responds with 204 No Content instead of a JSON null body.
//
// When the response implements SuccessStatuser, its SuccessStatus() code
// is used instead of the default 200 OK (e.g. 201 Created).
//
// Errors returned by handlerFn: a *httperr.HTTPError is written as-is; any other
// error is reported through the context ErrorHandler (see WithErrorHandler) and
// answered with a fixed 500 response, so internal details are not exposed.
//
// HandleT 将泛型 HandlerFunc 包装为标准 http.HandlerFunc。
// 它自动将请求体解码为 T，调用处理函数，并将结果写为 JSON。
// 当处理函数返回 nil 值时，返回 204 No Content 而非 JSON null 响应体。
//
// 当响应实现了 SuccessStatuser 时，会使用其 SuccessStatus() 返回的
// 状态码替代默认的 200 OK（如 201 Created）。
//
// handlerFn 返回的错误：*httperr.HTTPError 原样写出；其他错误通过 context 中的
// ErrorHandler（见 WithErrorHandler）上报，并返回固定的 500 响应，避免内部
// 细节泄露给客户端。
func HandleT[T, R any](handlerFn HandlerFunc[T, R]) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		var req T
		if err := bindRequest(r, &req); err != nil {
			e, ok := err.(*httperr.HTTPError)
			if !ok {
				e = httperr.BadRequest(err.Error())
			}
			render.WriteJSON(w, e.Code, e)
			return
		}
		// do something with req
		ctx := r.Context()
		res, err := handlerFn(ctx, req)
		if err != nil {
			if e, ok := err.(*httperr.HTTPError); ok {
				render.WriteJSON(w, e.Code, e)
			} else {
				reportInternalError(ctx, r, err)
				render.WriteJSON(w, http.StatusInternalServerError, httperr.Internal("internal server error"))
			}
			return
		}
		// then write response to w
		if IsNil(res) {
			render.WriteNoContent(w)
		} else {
			code := http.StatusOK
			if ss, ok := any(res).(SuccessStatuser); ok {
				code = ss.SuccessStatus()
			}
			render.WriteJSON(w, code, res)
		}
	}
}

// bindRequest binds the request into target. When T is a pointer type it first
// allocates the pointed-to zero value so Bind receives a pointer to a struct
// (not a pointer to a pointer), which Bind's form/param filling requires.
//
// bindRequest 将请求绑定到 target。当 T 是指针类型时，先分配其指向的零值，
// 使 Bind 接收到指向结构体的指针（而非指向指针的指针），满足 Bind 的表单/
// 参数填充要求。
func bindRequest[T any](r *http.Request, target *T) error {
	rv := reflect.ValueOf(target)
	if rv.Kind() == reflect.Pointer && !rv.IsNil() {
		elem := rv.Elem()
		if elem.Kind() == reflect.Pointer {
			if elem.IsNil() {
				elem.Set(reflect.New(elem.Type().Elem()))
			}
			return binding.Bind(r, elem.Interface())
		}
	}
	return binding.Bind(r, target)
}
