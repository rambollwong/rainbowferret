// Package handler defines typed request/response handler functions, the
// HandleT adapter, nil detection helpers and the internal-error reporting hook.
//
// Package handler 定义类型化请求/响应处理器函数、HandleT 适配器、nil 判断辅助
// 以及内部错误上报钩子。
package handler

import "context"

// HandlerFunc is the function type for generic request/response handlers with
// separate request (T) and response (R) type parameters.
//
// HandlerFunc 是泛型请求/响应处理器函数类型，请求（T）与响应（R）类型参数分离。
type HandlerFunc[T, R any] func(ctx context.Context, req T) (res R, err error)

// SuccessStatuser is implemented by response types that want to control the
// success HTTP status code written by HandleT. When the response implements
// it, its return value replaces the default 200 OK (e.g. 201 Created).
//
// SuccessStatuser 由希望控制 HandleT 写出的成功状态码的响应类型实现。
// 当响应实现该接口时，其返回值替代默认的 200 OK（如 201 Created）。
type SuccessStatuser interface {
	SuccessStatus() int
}
