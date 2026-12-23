package handler

import "net/http"

// Render renders a handler result with the given HTTP status code. HandleT
// uses it for every response, so a custom implementation can replace the
// built-in JSON output (for example with XML or protobuf). A returned error is
// reported through the context ErrorHandler (see WithErrorHandler); it cannot
// rewrite a response that was already written.
//
// Render 以给定的 HTTP 状态码渲染处理器返回值。HandleT 的每一种响应都会经过它，
// 因此自定义实现可以替换内置的 JSON 输出（例如改成 XML 或 protobuf）。返回的
// 错误通过 context 中的 ErrorHandler（见 WithErrorHandler）上报，不能改写已经
// 写出的响应。
type Render func(w http.ResponseWriter, code int, v any) error
