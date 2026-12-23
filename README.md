# RainbowFerret

A lightweight, idiomatic HTTP framework for Go, built directly on the enhanced
[`net/http.ServeMux`](https://pkg.go.dev/net/http#ServeMux) introduced in Go 1.22+.
It brings middleware chaining, sub-group nesting, automatic 404/405 distinction,
generic handlers, and a set of built-in middleware — all without pulling in a
third-party router.

[![CI](https://github.com/rambollwong/rainbowferret/actions/workflows/ci.yml/badge.svg)](https://github.com/rambollwong/rainbowferret/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/badge/Go-1.22%2B-00ADD8?logo=go)](https://go.dev/)
[![License](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

[[中文文档](README.zh_cn.md)]

## Features

- **Zero router dependency** — sits on top of `net/http.ServeMux` and uses its
  native method-prefixed patterns (`GET /path`, `POST /path`) and path wildcards
  (`{id}`).
- **Generic handlers** — `HandlerFunc[T, R]` functions receive a typed request
  struct, return a status code, a typed response and an error; the framework
  handles JSON decoding/encoding automatically.
- **Middleware chain** — `Middleware` is the familiar `func(http.Handler)
http.Handler`. Use `Chain` to compose multiple middleware or attach them
  per-group / per-route.
- **Sub-groups with prefix inheritance** — `Group("/prefix")` creates a child
  group that inherits the parent's middleware and shares the underlying mux, so
  cross-group middleware ordering is predictable.
- **404 vs 405 distinction** — the framework tracks registered paths separately
  from method mappings. A request to a known path with an unrecognised method
  receives a `405 Method Not Allowed` with a populated `Allow` header; a truly
  unknown path gets `404 Not Found`. Routes that share the same path structure
  may use different wildcard names across methods (e.g. `GET /u/{id}` and
  `POST /u/{name}`). Patterns registered through `Handle`/`HandleFunc` with a
  method prefix also participate in 405 detection; `Handle`/`HandleFunc` apply
  the group prefix like `Get`/`Post`. `NotFound`/`MethodNotAllowed` handlers set
  on any group are shared by the whole tree; the last call wins.
- **Param binding** — `Bind` automatically unmarshals JSON, XML, and form
  data into Go structs (similar to Gin's `ShouldBind`), while `PathParam` /
  `QueryParam` helpers provide easy access to URL parameters.
- **Response rendering** — convenience functions for JSON, XML, plain text, and
  streaming output.

## Installation

```bash
go get github.com/rambollwong/rainbowferret@main
```

The package layout below reflects the `main` branch; switch to `@latest` after
the next tagged release. Requires **Go 1.22 or later**.

## Quick Start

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

### Sub-groups

```go
root := ferret.NewRootGroup(sm, ferret.WithMiddleware(middleware.Logger()))
api  := root.Group("/api", ferret.WithMiddleware(middleware.Timeout(5*time.Second)))
v1   := api.Group("/v1")

v1.Get("/users", func(w http.ResponseWriter, r *http.Request) {
    w.Write([]byte("[user1, user2]"))
})
// Registered as: GET /api/v1/users
```

### Generic handlers

```go
type CreateReq struct {
    Name  string `json:"name"`
    Email string `json:"email"`
}

ferret.PostHandler(v1, "/users", func(ctx context.Context, req CreateReq) (int, map[string]string, error) {
    // req is auto-decoded from JSON body, response auto-encoded
    return 0, map[string]string{"id": "42", "name": req.Name}, nil
})
```

### Static files

```go
// Local directory
root.Static("/assets", "./public")

// Embed with //go:embed
//go:embed dist
var distFS embed.FS
sub, _ := fs.Sub(distFS, "dist")
root.StaticFS("/", sub)
```

## Core Concepts

### Router interface

`ferret.Router` is the central abstraction. It declares methods for registering
handlers by HTTP verb (`Get`, `Post`, `Put`, `Delete`, …), attaching middleware
(`Use`), creating sub-groups (`Group`), and customising 404/405 handlers
(`NotFound`, `MethodNotAllowed`). The single concrete implementation is `*Group`.

### Group

A `Group` wraps a `http.ServeMux` and manages:

- **Middleware stack** — group-level middleware is prepended to routes
  registered after the middleware is added; `Use` does not affect routes that
  were already registered.
- **Prefix** — child groups created via `Group("/v1")` automatically prepend
  `"/v1"` to all their routes.
- **Shared mux, route tree and 404/405 handlers** — all groups derived from the
  same root share one underlying mux, a path-only tree for 405 detection, and
  the `NotFound`/`MethodNotAllowed` handlers.

Create a root group with `ferret.NewRootGroup(sm, opts...)`, then call
`root.Group("/prefix", opts...)` to create a child. Options configure
middleware (`WithMiddleware`), the request binder (`WithBinder`) and the
response renderer (`WithRender`); child groups inherit all three unless an
option overrides them.

### Middleware

```go
type Middleware func(next http.Handler) http.Handler
```

Middleware is applied in FIFO order (first added = outermost, runs first on the
way in and last on the way out). `Use` only affects routes registered after the
call, and a sub-group snapshots its parent's middleware when it is created. Use
`ferret.Chain(ms...)` to compose multiple middleware into a single
`Middleware` value. Middleware can be attached at three levels:

1. **Root group** — applies to every route in the application.
2. **Sub-group** — applies to all routes under that prefix.
3. **Per-route** — the final argument to `Get`/`Post`/etc., runs after group
   middleware.

### Generic handlers

The generic handler function type uses separate request (T) and response (R)
type parameters and only needs Go 1.18+; the framework itself requires Go 1.22+:

```go
type HandlerFunc[T, R any] func(ctx context.Context, req T) (code int, res R, err error)
```

It encapsulates a three-step flow: **decode → handle → encode**. The framework
decodes the request body into `T`, calls your handler, and writes the result as
JSON. The returned `code` becomes the response status; a zero code falls back
to `200 OK`, or to `204 No Content` when the result is nil (detected via
`handler.IsNil`). When the handler returns an error, `code` is ignored.

Registration has two forms:

```go
// Package-level function — works on every Go version (1.18+).
ferret.GetHandler(api, "/users/{id}", getUser)     // func(ctx, struct{}) (int, UserResp, error)
ferret.PostHandler(api, "/users", createUser)

// Method-style on *Group — Go 1.27+ only (uses generic methods).
api.GetHandler("/users/{id}", getUser)             // accepts handler.HandlerFunc[T, R]
api.PostHandler("/users", createUser)
```

Groups use `binder.Bind` for request binding and `render.JSON` for
response rendering by default. Set a group's binder or renderer with
`ferret.WithBinder` / `ferret.WithRender`; child groups inherit them unless
overridden. For example, the `ext` module's YAML-capable binder can replace the
built-in one:

```go
import extbinding "github.com/rambollwong/rainbowferret_ext/binding"

root := ferret.NewRootGroup(sm, ferret.WithBinder(extbinding.Bind))
```

## Built-in Middleware

| Middleware          | Signature                                         | Description                                                                                                                                                         |
| ------------------- | ------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Recoverer**       | `middleware.Recoverer`                            | Recovers from panics, logs the stack trace, and responds with `500` (or the code carried by `*httperr.HTTPError`).                                                    |
| **BaseAuth**        | `middleware.BaseAuth(cfg)`                        | Authenticates requests via `Authorization` schemes or an API key header. API key fallback is disabled unless `APIKeyHeader` is set.                                  |
| **ErrorHandler**    | `middleware.ErrorHandler(h)`                      | Injects an internal-error reporter for `handler.HandleT`; clients still receive the masked `500` response.                                                                |
| **Logger**          | `middleware.Logger()`                             | Logs every request: method, path, status, duration, body size. `LoggerWithConfig` supports `OnLog`, `SlowThreshold` and `SampleRate`.                                  |
| **RequestID**       | `middleware.RequestID()`                          | Ensures a unique request ID on every request. Reuses a client-supplied ID only when it is 1-128 visible ASCII characters; otherwise generates one with a hostname prefix. |
| **Timeout**         | `middleware.Timeout(d)`                           | Runs the handler in its own goroutine and buffers the response; sends `504 Gateway Timeout` when the deadline fires. Oversized or flushed responses stream through and can no longer be replaced. |
| **CORS**            | `middleware.CORS(cfg)`                            | Applies CORS headers and answers preflight requests; an empty `AllowedOrigins` means `*`.                                                                            |
| **RateLimit**       | `middleware.RateLimit(cfg)`                       | Token-bucket rate limiting per key (default: client IP); over-limit requests get `429` with `Retry-After`.                                                          |
| **Tracing**         | `middleware.Tracing(t)`                           | Starts and ends a trace span through a user-provided `Tracer`; the end callback receives a `LogEntry`.                                                              |
| **ClientIP**        | `middleware.ClientIP()`                           | Resolves the client IP from `RemoteAddr`, with optional proxy-header support (`TrustProxy`).                                                                        |
| **ContentType**     | `middleware.ContentType("application/json", ...)` | Rejects requests whose `Content-Type` is not in the allowed list with `415`. Skips body-less methods (GET, HEAD, …).                                                |
| **ContentCharset**  | `middleware.ContentCharset("utf-8")`              | Rejects requests with an unsupported charset parameter in `Content-Type`.                                                                                           |
| **ContentEncoding** | `middleware.ContentEncoding("identity")`          | Rejects requests with an unsupported `Content-Encoding` header.                                                                                                     |
| **Compress**        | `middleware.Compress(level ...)`                  | Compresses response bodies with gzip or deflate, choosing the highest q-value from `Accept-Encoding`. 204/304 responses are not compressed. If identity is rejected and no supported encoding is acceptable, the response is sent uncompressed. |

All middleware follow the standard `func(http.Handler) http.Handler` signature
and can be combined freely with `ferret.Chain`.

## Support Packages

| Package    | Function / Type | Description |
| ---------- | --------------- | ----------- |
| `binder`  | `Bind(r, &v)` | Auto-binds the request body based on `Content-Type` (JSON, XML, form). URL parameters take precedence over form values. The body is limited to 1 MiB; use `BindWithConfig` to change it. |
| `binder`  | `BindWithConfig(r, &v, cfg)` | Same as `Bind` with a configurable `MaxBodyBytes`; oversized bodies return 413. |
| `binder`  | `DecodeJSON / DecodeXML / DecodeForm` | Decode the request body for JSON, XML, or form data. |
| `binder`  | `PathParam / QueryParam` | Read path wildcards and query parameters with typed variants (`Int`, `Float`, `Bool`, `Int64`). |
| `binder`  | `Validator` | If the bound struct implements `Validate() error`, it is called automatically after binding. |
| `binder`  | `FormDecoder / ParamDecoder` | Let a type take over form or URL-param binding (useful for generated types without struct tags). |
| `render`   | `WriteJSON / WriteXML / WriteText / WriteNoContent` | Write common response formats. The writers return the encoding/write error; `WriteNoContent` has no error. |
| `render`   | `JSON` | The default renderer used by `HandleT`: writes JSON, answers 204 with an empty body, and returns encoding/write errors. It accepts the request only to match `handler.Render`. |
| `render`   | `WriteStream(w, code, contentType, reader)` | Stream arbitrary data (file downloads or SSE) and return the copy error. |
| `handler`  | `Render` | Response renderer function type (`func(w, r, code, v) error`) used by `HandleT`; it receives the request for format negotiation and custom implementations replace the built-in JSON output. Returned errors are reported through the context ErrorHandler. |
| `handler`  | `HandleT(handlerFn, binder, renderer)` | Wraps a `HandlerFunc[T, R]` into an `http.HandlerFunc`, binding with `binder` and rendering with `renderer`. |
| `handler`  | `IsNil(v)` | Reports whether `v` is nil, including typed nils (pointer, slice, map, chan, func, interface). |
| `handler`  | `WithErrorHandler / ErrorHandlerFrom / DefaultErrorHandler` | Inject and use the internal-error reporter for `HandleT`. |
| `handler`  | `Binder` | Request binding function type used by `HandleT`; the default is `binder.Bind`. |
| `handler`  | `HandlerFunc[T, R]` | Generic handler function type with separate request/response types. |
| `httperr`  | `HTTPError` | A standard error carrying an HTTP status code. |
| `httperr`  | `BadRequest / NotFound / Internal / …` | Factory functions for common `HTTPError` status codes. |

`binder.FormDecoder` / `binder.ParamDecoder` let generated types (e.g. protobuf's `.pb.go`) take part in binding without struct tags:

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

Detection is at the target-type level: implementing an interface fully takes over that portion (its tags are not filled). The other portion still uses tags unless its interface is implemented too.

## Examples

| Example                        | Command                                 |
| ------------------------------ | --------------------------------------- |
| Hello World                    | `go run _examples/hello-world/main.go`  |
| Static files                   | `go run _examples/static-files/main.go` |
| Sub-groups & middleware        | `go run _examples/sub-group/main.go`    |
| Middleware combo               | `go run _examples/middleware/main.go`   |
| REST API with generic handlers | `go run _examples/rest-api/main.go`     |
| Graceful shutdown              | `go run _examples/graceful-shutdown/main.go` |
| Logging, slow requests & tracing | `go run _examples/observability/main.go` |

The **hello-world** example shows minimal usage: a root group with two GET
routes and standard `http.HandlerFunc` handlers.

The **sub-group** example shows sub-group nesting with inherited
middleware (Logger → Timeout → RequestID).

The **middleware** example combines several built-in middleware into a single
service.

The **rest-api** example demonstrates middleware (`Logger`, `RequestID`,
`ContentType`), sub-groups (`/api/v1`), and generic `HandlerFunc` handlers that
automatically decode JSON requests and encode JSON responses.

## License

[MIT](LICENSE)
