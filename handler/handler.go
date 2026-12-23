// Package handler defines typed request/response handler functions, the
// HandleT adapter, nil detection helpers and the internal-error reporting hook.
//
// Package handler 定义类型化请求/响应处理器函数、HandleT 适配器、nil 判断辅助
// 以及内部错误上报钩子。
package handler

import "context"

// HandlerFunc is the function type for generic request/response handlers with
// separate request (T) and response (R) type parameters. It returns the HTTP
// status code to write, the response value and an error. A zero code falls
// back to the default status: 204 No Content when the response is nil,
// otherwise 200 OK.
//
// HandlerFunc 是泛型请求/响应处理器函数类型，请求（T）与响应（R）类型参数分离。
// 它返回要写出的 HTTP 状态码、响应值与错误。code 为 0 时回退默认状态码：
// 响应为 nil 时为 204 No Content，否则为 200 OK。
type HandlerFunc[T, R any] func(ctx context.Context, req T) (code int, res R, err error)
