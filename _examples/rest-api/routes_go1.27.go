// This file registers routes using the Go 1.27+ method-style API on *Group,
// where each handler is a handler.HandlerFunc[T, R] with a concrete request
// (T) and response (R) type.
//
// 本文件使用 Go 1.27+ 的 *Group 方法式 API 注册路由，
// 每个处理器是 handler.HandlerFunc[T, R]，请求（T）与响应（R）均为具体类型。
//
//go:build go1.27

package main

import (
	"context"
	"net/http"

	"github.com/rambollwong/rainbowferret/ferret"
)

func getUser(ctx context.Context, _ struct{}) (int, UserResp, error) {
	return http.StatusOK, UserResp{ID: "42", Name: "alice", Email: "alice@example.com"}, nil
}

func createUser(ctx context.Context, req CreateUserReq) (int, UserResp, error) {
	return http.StatusCreated, UserResp{ID: "42", Name: req.Name, Email: req.Email}, nil
}

func deleteUser(ctx context.Context, _ struct{}) (int, *UserResp, error) {
	// Returning a nil response with a zero code produces 204 No Content.
	//
	// 返回 nil 响应且 code 为 0 时产生 204 No Content。
	return 0, nil, nil
}

// registerRoutes wires the handlers onto the group using method-style calls.
//
// registerRoutes 通过方法式调用将处理器注册到分组上。
func registerRoutes(api *ferret.Group) {
	api.GetHandler("/users/{id}", getUser)
	api.PostHandler("/users", createUser)
	api.DeleteHandler("/users/{id}", deleteUser)
}
