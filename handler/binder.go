package handler

import "net/http"

// Binder binds a request into a target value.
//
// Binder 将请求绑定到目标值。
type Binder func(r *http.Request, v any) error
