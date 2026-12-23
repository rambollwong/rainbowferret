# RainbowFerret

RainbowFerret 是一个轻量级的 Go HTTP 框架，直接构建在 Go 1.22+ 增强版
[`net/http.ServeMux`](https://pkg.go.dev/net/http#ServeMux) 之上。它提供了
中间件链、子分组嵌套、自动 404/405 区分、泛型业务处理器，以及一组内置中间件
——无需引入任何第三方路由库。

[![CI](https://github.com/rambollwong/rainbowferret/actions/workflows/ci.yml/badge.svg)](https://github.com/rambollwong/rainbowferret/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/badge/Go-1.22%2B-00ADD8?logo=go)](https://go.dev/)
[![License](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

[[English](README.md)]

## 特性

- **零路由依赖** — 基于标准库 `net/http.ServeMux`，直接使用原生的方法前缀模式
  （`GET /path`、`POST /path`）和路径通配符（`{id}`）。
- **泛型处理器** — `HandlerFunc[T, R]` 函数接收一个类型化的请求结构体，返回状态码、响应
  和错误；框架自动完成 JSON 解码与编码。
- **中间件链** — `Middleware` 即经典的 `func(http.Handler) http.Handler` 模式。
  通过 `Chain` 组合多个中间件，或按分组/路由单独挂载。
- **前缀子分组** — `Group("/prefix")` 创建子分组，继承父分组的中间件并共享底层
  mux，中间件执行顺序在分组树中可预测。
- **404 与 405 区分** — 框架分别记录已注册的路径和方法映射。对已知路径使用未注册
  方法发起的请求返回 `405 Method Not Allowed`（含 `Allow` 头）；真正未知的路径
  返回 `404 Not Found`。同一路径结构在不同方法下可以使用不同的通配符名
  （如 `GET /u/{id}` 与 `POST /u/{name}`）。通过 `Handle`/`HandleFunc` 注册且
  带方法前缀的模式也参与 405 检测；`Handle`/`HandleFunc` 会像 `Get`/`Post` 一样
  应用分组前缀。任意分组设置的 `NotFound`/`MethodNotAllowed` 由整个分组树共享，
  最后一次设置生效。
- **参数绑定** — `Bind` 根据 `Content-Type` 自动将 JSON、XML 和表单数据
  反序列化为 Go 结构体（类似 Gin 的 `ShouldBind`）；`PathParam` / `QueryParam`
  系列辅助函数便捷读取 URL 参数。
- **响应渲染** — 提供 JSON、XML、纯文本以及流式输出的便捷函数。

## 安装

```bash
go get github.com/rambollwong/rainbowferret@main
```

下文描述的是 `main` 分支的包结构；发布下一个 tag 后可改用 `@latest`。
需要 **Go 1.22 及以上**版本。

## 快速开始

```go
package main

import (
    "net/http"

    "github.com/rambollwong/rainbowferret/ferret"
)

func main() {
    sm := http.NewServeMux()
    root := ferret.NewRootGroup(sm)

    root.Get("/", func(w http.ResponseWriter, r *http.Request) {
        w.Write([]byte("Hello, World!"))
    })

    root.Get("/hello/{name}", func(w http.ResponseWriter, r *http.Request) {
        name := r.PathValue("name")
        w.Write([]byte("Hello, " + name + "!"))
    })

    http.ListenAndServe(":8080", root.Handler())
}
```

### 子分组

```go
root := ferret.NewRootGroup(sm, ferret.WithMiddleware(middleware.Logger()))
api  := root.Group("/api", ferret.WithMiddleware(middleware.Timeout(5*time.Second)))
v1   := api.Group("/v1")

v1.Get("/users", func(w http.ResponseWriter, r *http.Request) {
    w.Write([]byte("[user1, user2]"))
})
// 注册路径为: GET /api/v1/users
```

### 泛型处理器

```go
type CreateReq struct {
    Name  string `json:"name"`
    Email string `json:"email"`
}

ferret.PostHandler(v1, "/users", func(ctx context.Context, req CreateReq) (int, map[string]string, error) {
    // 请求体自动解码为 CreateReq，响应自动 JSON 编码
    return 0, map[string]string{"id": "42", "name": req.Name}, nil
})
```

### 静态文件

```go
// 本地目录
root.Static("/assets", "./public")

// embed 嵌入 (//go:embed)
//go:embed dist
var distFS embed.FS
sub, _ := fs.Sub(distFS, "dist")
root.StaticFS("/", sub)
```

## 核心概念

### Router 接口

`ferret.Router` 是框架的核心抽象，声明了按 HTTP 动词注册处理器（`Get`、`Post`、
`Put`、`Delete` 等）、挂载中间件（`Use`）、创建子分组（`Group`）以及自定义
404/405 处理器（`NotFound`、`MethodNotAllowed`）等方法。唯一的实现类型是 `*Group`。

### Group（分组）

`Group` 封装了 `http.ServeMux`，管理以下内容：

- **中间件栈** — 分组级中间件会追加到调用之后注册的路由前面；`Use` 不影响
  已经注册的路由。
- **路径前缀** — 通过 `Group("/v1")` 创建的子分组会自动为其所有路由添加 `"/v1"` 前缀。
- **共享 mux、路由树与 404/405 处理器** — 同根派生的所有分组共享同一个底层
  mux、用于 405 检测的纯路径树，以及 `NotFound`/`MethodNotAllowed` 处理器。

使用 `ferret.NewRootGroup(sm, opts...)` 创建根分组，再通过
`root.Group("/prefix", opts...)` 创建子分组。选项可为 `WithMiddleware`（中间件）、
`WithBinder`（请求绑定器）与 `WithRender`（响应渲染器）；子分组会继承这三项，
除非选项将其覆盖。

### 中间件

```go
type Middleware func(next http.Handler) http.Handler
```

中间件按 FIFO 顺序执行（先添加的最外层，请求进入时最先执行、响应返回时最后执行）。
`Use` 只影响调用之后注册的路由；子分组创建时会快照父分组的中间件。使用
`ferret.Chain(ms...)` 将多个中间件组合为一个。中间件可在三个层级挂载：

1. **根分组** — 作用于应用中的所有路由。
2. **子分组** — 作用于该前缀下的所有路由。
3. **单条路由** — 作为 `Get`/`Post` 等的最后一个参数，在分组中间件之后执行。

### 泛型处理器

泛型处理器函数类型使用分离的请求（T）与响应（R）类型参数，本身只需要 Go 1.18+；
框架整体要求 Go 1.22+：

```go
type HandlerFunc[T, R any] func(ctx context.Context, req T) (code int, res R, err error)
```

处理器函数封装了 **解码 → 处理 → 编码** 三步流程：框架将请求体解码为 `T`，
调用处理器，最后将结果以 JSON 写入响应。返回的 `code` 作为响应状态码；`code`
为 0 时回退为 `200 OK`，结果为 nil 时回退为 `204 No Content`（通过
`handler.IsNil` 检测）。处理器返回错误时忽略 `code`。

注册有两种形式：

```go
// 包级函数 — 在所有 Go 版本（1.18+）均可用。
ferret.GetHandler(api, "/users/{id}", getUser)     // func(ctx, struct{}) (int, UserResp, error)
ferret.PostHandler(api, "/users", createUser)

// *Group 上的方法式调用 — 仅 Go 1.27+（使用泛型方法）。
api.GetHandler("/users/{id}", getUser)             // 接收 handler.HandlerFunc[T, R]
api.PostHandler("/users", createUser)
```

分组默认使用 `binder.Bind` 绑定请求、`render.JSON` 渲染响应。可通过
`ferret.WithBinder` / `ferret.WithRender` 设置分组的绑定器或渲染器，子分组会
继承它们，也可用选项覆盖。例如，可以用 `ext` 模块支持 YAML 的绑定器替换内置
实现：

```go
import extbinding "github.com/rambollwong/rainbowferret_ext/binding"

root := ferret.NewRootGroup(sm, ferret.WithBinder(extbinding.Bind))
```

## 内置中间件

| 中间件              | 签名                                              | 说明                                                                                                                 |
| ------------------- | ------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------- |
| **Recoverer**       | `middleware.Recoverer`                            | 从 panic 中恢复，记录堆栈，返回 `500`（若 panic 值为 `*httperr.HTTPError` 则使用其状态码）。                           |
| **BaseAuth**        | `middleware.BaseAuth(cfg)`                        | 通过 `Authorization` 方案或 API key 头鉴权；仅当设置 `APIKeyHeader` 时启用 API key 回退。                              |
| **ErrorHandler**    | `middleware.ErrorHandler(h)`                      | 为 `handler.HandleT` 注入内部错误上报器；客户端仍收到脱敏后的 `500` 响应。                                                |
| **Logger**          | `middleware.Logger()`                             | 记录每个请求的日志：方法、路径、状态码、耗时、响应体大小。`LoggerWithConfig` 支持 `OnLog`、`SlowThreshold` 与 `SampleRate`。 |
| **RequestID**       | `middleware.RequestID()`                          | 为每个请求确保唯一 ID。客户端传入的 ID 仅在 1-128 个可见 ASCII 字符时复用，否则生成带主机名前缀的新 ID。 |
| **Timeout**         | `middleware.Timeout(d)`                           | 在独立 goroutine 中运行 handler 并缓冲响应；超时后丢弃未 Flush 的响应并返回 `504 Gateway Timeout`。超大或已流式写出的响应直接透传，不再被超时替换。 |
| **CORS**            | `middleware.CORS(cfg)`                            | 设置 CORS 头并处理预检请求；`AllowedOrigins` 为空表示 `*`。                                                          |
| **RateLimit**       | `middleware.RateLimit(cfg)`                       | 按 key（默认客户端 IP）执行令牌桶限流；超限返回 `429` 与 `Retry-After`。                                             |
| **Tracing**         | `middleware.Tracing(t)`                           | 通过用户提供的 `Tracer` 启动/结束追踪 span，结束回调收到 `LogEntry`。                                                |
| **ClientIP**        | `middleware.ClientIP()`                           | 从 `RemoteAddr` 解析客户端 IP，可开启 `TrustProxy` 支持代理头。                                                      |
| **ContentType**     | `middleware.ContentType("application/json", ...)` | 拒绝 `Content-Type` 不在允许列表中的请求，返回 `415`。跳过无请求体的方法（GET、HEAD 等）。                           |
| **ContentCharset**  | `middleware.ContentCharset("utf-8")`              | 拒绝 `Content-Type` 中 charset 参数不合规的请求。                                                                    |
| **ContentEncoding** | `middleware.ContentEncoding("identity")`          | 拒绝 `Content-Encoding` 头不合规的请求。                                                                             |
| **Compress**        | `middleware.Compress(level ...)`                  | 按 `Accept-Encoding` 的 q 值选择 gzip 或 deflate 压缩响应体；204/304 响应不压缩。客户端拒绝 identity 且没有可接受的编码时，回退为不压缩。 |

所有中间件均遵循标准的 `func(http.Handler) http.Handler` 签名，可通过
`ferret.Chain` 自由组合。

## 支撑包

| 包 | 函数 / 类型 | 说明 |
| --- | --- | --- |
| `binder` | `Bind(r, &v)` | 根据 `Content-Type` 自动绑定 JSON、XML、表单。URL 参数优先于表单值；请求体默认限制 1 MiB，可用 `BindWithConfig` 调整。 |
| `binder` | `BindWithConfig(r, &v, cfg)` | 与 `Bind` 相同，可通过 `MaxBodyBytes` 调整请求体上限；超限返回 413。 |
| `binder` | `DecodeJSON / DecodeXML / DecodeForm` | 解码 JSON、XML 或表单请求体。 |
| `binder` | `PathParam / QueryParam` | 读取路径通配符与查询参数，提供 `Int`、`Float`、`Bool`、`Int64` 等类型变体。 |
| `binder` | `Validator` | 若绑定结构体实现 `Validate() error`，绑定后自动调用。 |
| `binder` | `FormDecoder / ParamDecoder` | 让类型自行接管表单或 URL 参数绑定（适用于无法携带 tag 的生成代码）。 |
| `render` | `WriteJSON / WriteXML / WriteText / WriteNoContent` | 写入常见格式的响应。写函数返回编码/写出错误（`WriteNoContent` 无返回值）。 |
| `render` | `JSON` | `HandleT` 默认使用的渲染器：写出 JSON，以空响应体回答 204，并返回编码或写出错误。接收请求参数仅为匹配 `handler.Render` 签名。 |
| `render` | `WriteStream(w, code, contentType, reader)` | 流式输出响应（适用于文件下载或 SSE），并返回拷贝错误。 |
| `handler` | `Render` | `HandleT` 使用的响应渲染函数类型（`func(w, r, code, v) error`）；接收原始请求以便做格式协商，自定义实现可替换内置 JSON 输出。返回的错误通过 context 中的 ErrorHandler 上报。 |
| `handler` | `HandleT(handlerFn, binder, renderer)` | 将 `HandlerFunc[T, R]` 包装为 `http.HandlerFunc`，用 `binder` 绑定请求、用 `renderer` 渲染响应。 |
| `handler` | `IsNil(v)` | 判断是否为 nil，包括带类型 nil（指针、slice、map、chan、func、interface）。 |
| `handler` | `WithErrorHandler / ErrorHandlerFrom / DefaultErrorHandler` | 注入并使用 `HandleT` 的内部错误上报器。 |
| `handler` | `Binder` | `HandleT` 使用的请求绑定函数类型；默认是 `binder.Bind`。 |
| `handler` | `HandlerFunc[T, R]` | 泛型处理器函数类型，请求/响应类型分离。 |
| `httperr` | `HTTPError` | 携带 HTTP 状态码的标准错误类型。 |
| `httperr` | `BadRequest / NotFound / Internal / …` | 常用 `HTTPError` 的工厂函数。 |

`binder.FormDecoder` / `binder.ParamDecoder` 让无法携带结构体 tag 的生成代码（如 protobuf 的 `.pb.go`）也能参与绑定：

```go
func (u *User) DecodeForm(r *http.Request) error {
    u.Name = r.FormValue("name")
    return nil
}

func (u *User) DecodeParam(r *http.Request) error {
    u.ID = r.PathValue("id")
    return nil
}
```

检测发生在目标类型层面：实现某接口即完全接管该部分绑定（对应 tag 不再填充）。未实现接口的另一部分仍走 tag 填充。

## 示例

| 示例                       | 运行命令                                |
| -------------------------- | --------------------------------------- |
| Hello World                | `go run _examples/hello-world/main.go`  |
| 静态文件                   | `go run _examples/static-files/main.go` |
| 子分组与中间件             | `go run _examples/sub-group/main.go`    |
| 中间件组合                 | `go run _examples/middleware/main.go`   |
| REST API（使用泛型处理器） | `go run _examples/rest-api/main.go`     |
| 优雅关闭                   | `go run _examples/graceful-shutdown/main.go` |
| 日志、慢请求与追踪         | `go run _examples/observability/main.go` |

**hello-world** 示例展示了最简用法：一个根分组配两条 GET 路由，使用标准
`http.HandlerFunc` 处理器。

**sub-group** 示例展示了子分组嵌套和中间件继承（Logger → Timeout → RequestID）。

**middleware** 示例组合了多个内置中间件。

**rest-api** 示例展示了中间件（`Logger`、`RequestID`、`ContentType`）、
子分组（`/api/v1`）以及泛型 `HandlerFunc` 处理器 — 请求体自动解码为 JSON，
响应自动 JSON 编码。

## 开源协议

[MIT](LICENSE)
