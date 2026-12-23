package handler

import "net/http"

// Render renders a handler result with the given HTTP status code. HandleT
// passes the originating request so a custom implementation can inspect it
// (for example Accept headers) when choosing the output format. A returned
// error is reported through the context ErrorHandler (see WithErrorHandler);
// it cannot rewrite a response that was already written.
//
// Render 以给定的 HTTP 状态码渲染处理器返回值。HandleT 会把原始请求一并传入，
// 以便自定义实现在选择输出格式时读取请求信息（例如 Accept 头）。返回的错误通过
// context 中的 ErrorHandler（见 WithErrorHandler）上报，不能改写已经写出的响应。
type Render func(w http.ResponseWriter, r *http.Request, code int, v any) error
