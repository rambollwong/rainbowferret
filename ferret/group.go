package ferret

import (
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"

	"github.com/rambollwong/rainbowferret/binder"
	"github.com/rambollwong/rainbowferret/handler"
	"github.com/rambollwong/rainbowferret/render"
)

var _ Router = (*Group)(nil)

// Group is an HTTP routing group that wraps http.ServeMux with middleware
// chaining, sub-grouping, and automatic 404/405 distinction. It implements
// the Router interface. Route registration, Use, NotFound and MethodNotAllowed
// are safe to call concurrently with request serving. The route table and the
// 404/405 handlers are shared by every group in the tree.
//
// Group 是一个 HTTP 路由分组，基于 http.ServeMux 封装了中间件链、子分组、
// 以及自动的 404/405 区分功能。它实现了 Router 接口。路由注册、Use、
// NotFound 与 MethodNotAllowed 可以安全地与请求处理并发调用。路由表与
// 404/405 处理器由整个分组树共享。
type Group struct {
	state       *routeState
	middlewares []Middleware
	binder      handler.Binder
	renderer    handler.Render
	prefix      string

	mu sync.RWMutex
}

// routeState is the routing state shared by a root group and all of its
// children. mu guards routes and the 404/405 handlers; the ServeMux values
// are already safe for concurrent use.
//
// routeState 是根分组与所有子分组共享的路由状态。mu 保护 routes 与 404/405
// 处理器；两个 ServeMux 本身是并发安全的。
type routeState struct {
	sm     *http.ServeMux
	tree   *http.ServeMux
	routes map[string]map[string]struct{}

	mu sync.RWMutex

	notFoundFn         http.HandlerFunc
	methodNotAllowedFn http.HandlerFunc
}

// sentinel is a no-op handler registered on tree for path matching.
//
// sentinel 是一个空操作处理器，注册在 tree 上用于路径匹配。
var sentinel http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})

// NewRootGroup creates a new root Group backed by the given ServeMux. Options
// configure middleware, the request binder and the response renderer; the
// defaults are binder.Bind and render.JSON. The tree and routes are
// initialized fresh and shared with all child groups created via Group().
//
// NewRootGroup 创建一个新的根 Group，使用给定的 ServeMux 作为后端。选项用于
// 配置中间件、请求绑定器与响应渲染器，默认分别为 binder.Bind 与
// render.JSON。tree 和 routes 会被全新初始化，并通过 Group()
// 共享给所有子分组。
func NewRootGroup(sm *http.ServeMux, opts ...GroupOption) *Group {
	g := &Group{
		state: &routeState{
			sm:     sm,
			tree:   http.NewServeMux(),
			routes: make(map[string]map[string]struct{}),
		},
		binder:   binder.Bind,
		renderer: render.JSON,
	}
	g.applyOptions(opts)
	return g
}

// applyOptions applies opts in order; nil options are ignored.
//
// applyOptions 按顺序应用 opts；nil 选项会被忽略。
func (g *Group) applyOptions(opts []GroupOption) {
	for _, opt := range opts {
		if opt != nil {
			opt.apply(g)
		}
	}
}

// Handler returns the http.Handler for this group. Middleware is applied
// per-route at registration time (via handle/Handle/HandleFunc), so the
// returned handler serves as the top-level dispatcher with 404/405 distinction
// using the internal tree and routes.
//
// Handler 返回该分组的 http.Handler。中间件在路由注册时逐个应用
// （通过 handle/Handle/HandleFunc），返回的 handler 作为顶层分发器，
// 通过内部的 tree 和 routes 实现 404/405 区分。
func (g *Group) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, pattern := g.state.sm.Handler(r)
		if pattern != "" {
			g.state.sm.ServeHTTP(w, r)
			return
		}

		// No match on main mux — check if the path itself is registered.
		//
		// 主 mux 未匹配——检查该路径本身是否已注册。
		if _, treePattern := g.state.tree.Handler(r); treePattern != "" {
			if h := g.state.methodNotAllowedHandler(); h != nil {
				h.ServeHTTP(w, r)
				return
			}
			g.writeMethodNotAllowed(w, treePattern)
			return
		}

		if h := g.state.notFoundHandler(); h != nil {
			h.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	})
}

// Group creates a child group under the given path prefix. Child groups
// inherit the parent's middleware, binder and renderer, and share the same
// ServeMux, tree, routes and 404/405 handlers so that 404/405 detection works
// across the entire group tree. Options can override the inherited middleware,
// binder or renderer. Panics if prefix does not start with '/'.
//
// Group 在给定路径前缀下创建一个子分组。子分组继承父分组的中间件、绑定器与
// 渲染器，并共享同一个 ServeMux、tree、routes 以及 404/405 处理器，使 404/405
// 检测在整个分组树中生效。选项可以覆盖继承来的中间件、绑定器或渲染器。
// 如果 prefix 不以 '/' 开头则会 panic。
func (g *Group) Group(prefix string, opts ...GroupOption) *Group {
	if !strings.HasPrefix(prefix, "/") {
		panic(fmt.Sprintf("ferret: group prefix must begin with '/' in '%s'", prefix))
	}
	prefix = strings.TrimSuffix(prefix, "/")

	g.mu.RLock()
	mws := append([]Middleware(nil), g.middlewares...)
	binder := g.binder
	renderer := g.renderer
	g.mu.RUnlock()

	child := &Group{
		state:       g.state,
		middlewares: mws,
		binder:      binder,
		renderer:    renderer,
		prefix:      g.prefix + prefix,
	}
	child.applyOptions(opts)
	return child
}

// Use appends global middleware to the group. Middleware is executed in the
// order it is added (first in, first executed). Only routes registered after
// the call are affected.
//
// Use 向分组追加全局中间件。中间件按添加顺序执行（先加入的先执行）。
// 仅影响调用之后注册的路由。
func (g *Group) Use(middleware ...Middleware) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.middlewares = append(g.middlewares, middleware...)
}

// Handle registers an http.Handler for the given pattern. The pattern may
// include an optional HTTP method prefix (e.g. "GET /foo") and is prefixed
// with the group's path prefix, like Get/Post. Route-specific middleware runs
// after the global chain. Patterns with a method prefix participate in 405
// detection; patterns without one match every method. Host patterns are
// registered unchanged.
//
// Handle 为指定模式注册一个 http.Handler。模式可包含可选的 HTTP 方法前缀
// （如 "GET /foo"），并会像 Get/Post 一样加上分组路径前缀。特定路由的中间件
// 在全局链之后执行。带方法前缀的模式参与 405 检测；不带方法前缀的模式匹配
// 所有方法。host 模式原样注册。
func (g *Group) Handle(pattern string, h http.Handler, middleware ...Middleware) {
	g.mu.RLock()
	base := append([]Middleware(nil), g.middlewares...)
	g.mu.RUnlock()

	fullPattern := g.fullPattern(pattern)
	middlewareChain := Chain(append(base, middleware...)...)
	g.state.mu.Lock()
	defer g.state.mu.Unlock()
	g.state.sm.Handle(fullPattern, middlewareChain(h))
	g.recordPattern(fullPattern)
}

// HandleFunc is the http.HandlerFunc variant of Handle.
//
// HandleFunc 是 Handle 的 http.HandlerFunc 变体。
func (g *Group) HandleFunc(pattern string, h http.HandlerFunc, middleware ...Middleware) {
	g.mu.RLock()
	base := append([]Middleware(nil), g.middlewares...)
	g.mu.RUnlock()

	fullPattern := g.fullPattern(pattern)
	middlewareChain := Chain(append(base, middleware...)...)
	g.state.mu.Lock()
	defer g.state.mu.Unlock()
	g.state.sm.Handle(fullPattern, middlewareChain(h))
	g.recordPattern(fullPattern)
}

// recordPattern records a method-qualified ServeMux pattern for 405 detection.
// Patterns without a method prefix match every method and are ignored. The
// caller must hold g.state.mu.
//
// recordPattern 记录带方法前缀的 ServeMux 模式，用于 405 检测。
// 不带方法前缀的模式匹配所有方法，因此被忽略。调用方必须持有 g.state.mu。
func (g *Group) recordPattern(pattern string) {
	method, path, ok := splitMethodPattern(pattern)
	if !ok {
		return
	}
	routeKey := canonicalPattern(path)
	if _, exists := g.state.routes[routeKey]; !exists {
		g.state.routes[routeKey] = make(map[string]struct{})
		g.state.tree.Handle(routeKey, sentinel)
	}
	g.state.routes[routeKey][method] = struct{}{}
}

// splitMethodPattern splits a ServeMux pattern into method and path. It
// reports false for patterns without a method prefix or for host patterns.
//
// splitMethodPattern 把 ServeMux 模式拆分为方法和路径。没有方法前缀或属于
// host 模式时返回 false。
func splitMethodPattern(pattern string) (method, path string, ok bool) {
	method, path, found := strings.Cut(pattern, " ")
	if !found {
		return "", "", false
	}
	method = strings.TrimSpace(method)
	path = strings.TrimSpace(path)
	if method == "" || strings.Contains(method, "/") || !strings.HasPrefix(path, "/") {
		return "", "", false
	}
	return method, path, true
}

// fullPattern applies the group's path prefix to a Handle/HandleFunc pattern.
// Method-prefixed and plain path patterns are supported; host patterns and
// other forms are registered unchanged.
//
// fullPattern 为 Handle/HandleFunc 的模式应用分组路径前缀。支持带方法前缀的
// 模式和普通路径模式；host 模式等其他形式原样注册。
func (g *Group) fullPattern(pattern string) string {
	if method, path, ok := splitMethodPattern(pattern); ok {
		return method + " " + g.prefix + path
	}
	if strings.HasPrefix(pattern, "/") {
		return g.prefix + pattern
	}
	return pattern
}

// Method registers an http.Handler for the given HTTP method and path pattern.
//
// Method 为指定的 HTTP 方法和路径模式注册一个 http.Handler。
func (g *Group) Method(method, pattern string, handler http.Handler, mws ...Middleware) {
	g.handle(method, pattern, handler.ServeHTTP, mws...)
}

// MethodFunc is the http.HandlerFunc variant of Method.
//
// MethodFunc 是 Method 的 http.HandlerFunc 变体。
func (g *Group) MethodFunc(method, pattern string, handler http.HandlerFunc, mws ...Middleware) {
	g.handle(method, pattern, handler, mws...)
}

// Connect registers a CONNECT handler for the given path.
//
// Connect 为指定路径注册一个 CONNECT 处理器。
func (g *Group) Connect(pattern string, handler http.HandlerFunc, mws ...Middleware) {
	g.handle(http.MethodConnect, pattern, handler, mws...)
}

// Delete registers a DELETE handler for the given path.
//
// Delete 为指定路径注册一个 DELETE 处理器。
func (g *Group) Delete(pattern string, handler http.HandlerFunc, mws ...Middleware) {
	g.handle(http.MethodDelete, pattern, handler, mws...)
}

// Get registers a GET handler for the given path.
//
// Get 为指定路径注册一个 GET 处理器。
func (g *Group) Get(pattern string, handler http.HandlerFunc, mws ...Middleware) {
	g.handle(http.MethodGet, pattern, handler, mws...)
}

// Head registers a HEAD handler for the given path.
//
// Head 为指定路径注册一个 HEAD 处理器。
func (g *Group) Head(pattern string, handler http.HandlerFunc, mws ...Middleware) {
	g.handle(http.MethodHead, pattern, handler, mws...)
}

// Options registers an OPTIONS handler for the given path.
//
// Options 为指定路径注册一个 OPTIONS 处理器。
func (g *Group) Options(pattern string, handler http.HandlerFunc, mws ...Middleware) {
	g.handle(http.MethodOptions, pattern, handler, mws...)
}

// Patch registers a PATCH handler for the given path.
//
// Patch 为指定路径注册一个 PATCH 处理器。
func (g *Group) Patch(pattern string, handler http.HandlerFunc, mws ...Middleware) {
	g.handle(http.MethodPatch, pattern, handler, mws...)
}

// Post registers a POST handler for the given path.
//
// Post 为指定路径注册一个 POST 处理器。
func (g *Group) Post(pattern string, handler http.HandlerFunc, mws ...Middleware) {
	g.handle(http.MethodPost, pattern, handler, mws...)
}

// Put registers a PUT handler for the given path.
//
// Put 为指定路径注册一个 PUT 处理器。
func (g *Group) Put(pattern string, handler http.HandlerFunc, mws ...Middleware) {
	g.handle(http.MethodPut, pattern, handler, mws...)
}

// Trace registers a TRACE handler for the given path.
//
// Trace 为指定路径注册一个 TRACE 处理器。
func (g *Group) Trace(pattern string, handler http.HandlerFunc, mws ...Middleware) {
	g.handle(http.MethodTrace, pattern, handler, mws...)
}

// NotFound sets the handler called when no route matches the request path.
// If not set, http.NotFound is used as the fallback. The handler is shared by
// the whole group tree; the last call wins.
//
// NotFound 设置当请求路径未匹配到任何路由时调用的处理器。若未设置，则使用
// http.NotFound 作为兜底。处理器由整个分组树共享，最后一次设置生效。
func (g *Group) NotFound(handler http.HandlerFunc) {
	g.state.mu.Lock()
	defer g.state.mu.Unlock()
	g.state.notFoundFn = handler
}

// MethodNotAllowed sets the handler called when the path matches a registered
// route but the HTTP method is not allowed. If set, it takes precedence over
// the default 405 response (which includes an Allow header). The handler is
// shared by the whole group tree; the last call wins.
//
// MethodNotAllowed 设置当路径匹配到已注册路由但 HTTP 方法不允许时调用的处理器。
// 若设置，它将覆盖默认的 405 响应（默认响应会包含 Allow 头）。处理器由整个
// 分组树共享，最后一次设置生效。
func (g *Group) MethodNotAllowed(handler http.HandlerFunc) {
	g.state.mu.Lock()
	defer g.state.mu.Unlock()
	g.state.methodNotAllowedFn = handler
}

// handle registers a method+path handler on the group. It records the route
// for 405 detection and Allow-header generation. Routes are keyed by their
// canonical path structure, so routes that differ only in wildcard names
// (e.g. /u/{id} and /u/{name}) contribute to the same 405 entry.
//
// handle 在分组上注册一个 method+path 处理器，
// 同时记录路由信息用于 405 检测和 Allow 头生成。路由按规范化的路径结构
// 记录，因此仅通配符名不同的路由（如 /u/{id} 与 /u/{name}）会合并到同一个
// 405 条目。
func (g *Group) handle(method, pattern string, handler http.HandlerFunc, mws ...Middleware) {
	if !strings.HasPrefix(pattern, "/") {
		pattern = "/" + pattern
	}

	fullPath := g.prefix + pattern
	fullPattern := method + " " + fullPath

	g.mu.RLock()
	base := append([]Middleware(nil), g.middlewares...)
	g.mu.RUnlock()

	middlewareChain := Chain(append(base, mws...)...)
	g.state.mu.Lock()
	defer g.state.mu.Unlock()
	g.state.sm.Handle(fullPattern, middlewareChain(handler))

	// Register on the path-only tree for 405 detection (once per path
	// structure). Wildcard names are canonicalized so routes that differ only
	// in wildcard names (e.g. /u/{id} and /u/{name}) share one entry instead
	// of conflicting on the tree.
	//
	// 在纯路径 tree 上注册（每个路径结构仅一次），用于 405 检测。
	// 通配符名会被规范化，因此仅通配符名不同的路由（如 /u/{id} 与
	// /u/{name}）共用一个条目，不会在 tree 上冲突。
	routeKey := canonicalPattern(fullPath)
	if _, exists := g.state.routes[routeKey]; !exists {
		g.state.routes[routeKey] = make(map[string]struct{})
		g.state.tree.Handle(routeKey, sentinel)
	}
	g.state.routes[routeKey][method] = struct{}{}
}

// writeMethodNotAllowed writes a 405 Method Not Allowed response with an Allow
// header listing the methods registered for the matched path pattern.
//
// writeMethodNotAllowed 写入 405 Method Not Allowed 响应，
// 并在 Allow 头中列出该路径模式已注册的所有方法。
func (g *Group) writeMethodNotAllowed(w http.ResponseWriter, pattern string) {
	g.state.mu.RLock()
	methods := g.state.routes[pattern]
	allowed := make([]string, 0, len(methods))
	for m := range methods {
		allowed = append(allowed, m)
	}
	g.state.mu.RUnlock()

	sort.Strings(allowed)
	w.Header().Set("Allow", strings.Join(allowed, ", "))
	w.WriteHeader(http.StatusMethodNotAllowed)
}

// methodNotAllowedHandler returns the custom 405 handler, or nil when unset.
// It takes the read lock because MethodNotAllowed may run concurrently.
//
// methodNotAllowedHandler 返回自定义 405 处理器，未设置时返回 nil。
// MethodNotAllowed 可能并发调用，因此这里获取读锁。
func (s *routeState) methodNotAllowedHandler() http.HandlerFunc {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.methodNotAllowedFn
}

// notFoundHandler returns the custom 404 handler, or nil when unset. It takes
// the read lock because NotFound may run concurrently.
//
// notFoundHandler 返回自定义 404 处理器，未设置时返回 nil。
// NotFound 可能并发调用，因此这里获取读锁。
func (s *routeState) notFoundHandler() http.HandlerFunc {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.notFoundFn
}

// Static serves static files from a local directory. The pattern is
// automatically suffixed with "/" for subtree matching. The handler is
// registered as a GET route so it participates in middleware chaining
// and 405 detection.
//
// Static 从本地目录提供静态文件服务。pattern 自动添加 "/" 后缀以匹配子树。
// handler 注册为 GET 路由，参与中间件链和 405 检测。
func (g *Group) Static(pattern, dir string) {
	g.StaticFS(pattern, os.DirFS(dir))
}

// StaticFS serves static files from an fs.FS (e.g. embed.FS, os.DirFS).
// The handler is registered as a GET route so it participates in middleware
// chaining and 405 detection.
//
// StaticFS 从 fs.FS（如 embed.FS、os.DirFS）提供静态文件服务。
// handler 注册为 GET 路由，参与中间件链和 405 检测。
func (g *Group) StaticFS(pattern string, fsys fs.FS) {
	if !strings.HasSuffix(pattern, "/") {
		pattern += "/"
	}
	fullPath := g.prefix + pattern
	handler := http.StripPrefix(fullPath, http.FileServerFS(fsys))
	g.handle(http.MethodGet, pattern, handler.ServeHTTP)
}

// The package-level *Handler functions below accept a handler.HandlerFunc[T, R]
// and work on every Go version (1.18+). On Go 1.27+ you may instead prefer the
// method-style (g *Group) GetHandler[T, R](...) in group_go1.27.go.
//
// 以下包级 *Handler 函数接收 handler.HandlerFunc[T, R]，在所有 Go 版本（1.18+）
// 均可用。Go 1.27+ 亦可优先使用 group_go1.27.go 中的方法式 (g *Group)
// GetHandler[T, R](...)。

// GetHandler registers a GET handler backed by a generic HandlerFunc.
//
// GetHandler 注册一个由泛型 HandlerFunc 支持的 GET 处理器。
func GetHandler[T, R any](g *Group, pattern string, handlerFn handler.HandlerFunc[T, R], mws ...Middleware) {
	g.Get(pattern, handler.HandleT(handlerFn, g.binder, g.renderer), mws...)
}

// PostHandler registers a POST handler backed by a generic HandlerFunc.
//
// PostHandler 注册一个由泛型 HandlerFunc 支持的 POST 处理器。
func PostHandler[T, R any](g *Group, pattern string, handlerFn handler.HandlerFunc[T, R], mws ...Middleware) {
	g.Post(pattern, handler.HandleT(handlerFn, g.binder, g.renderer), mws...)
}

// DeleteHandler registers a DELETE handler backed by a generic HandlerFunc.
//
// DeleteHandler 注册一个由泛型 HandlerFunc 支持的 DELETE 处理器。
func DeleteHandler[T, R any](g *Group, pattern string, handlerFn handler.HandlerFunc[T, R], mws ...Middleware) {
	g.Delete(pattern, handler.HandleT(handlerFn, g.binder, g.renderer), mws...)
}

// OptionsHandler registers an OPTIONS handler backed by a generic HandlerFunc.
//
// OptionsHandler 注册一个由泛型 HandlerFunc 支持的 OPTIONS 处理器。
func OptionsHandler[T, R any](g *Group, pattern string, handlerFn handler.HandlerFunc[T, R], mws ...Middleware) {
	g.Options(pattern, handler.HandleT(handlerFn, g.binder, g.renderer), mws...)
}

// PatchHandler registers a PATCH handler backed by a generic HandlerFunc.
//
// PatchHandler 注册一个由泛型 HandlerFunc 支持的 PATCH 处理器。
func PatchHandler[T, R any](g *Group, pattern string, handlerFn handler.HandlerFunc[T, R], mws ...Middleware) {
	g.Patch(pattern, handler.HandleT(handlerFn, g.binder, g.renderer), mws...)
}

// PutHandler registers a PUT handler backed by a generic HandlerFunc.
//
// PutHandler 注册一个由泛型 HandlerFunc 支持的 PUT 处理器。
func PutHandler[T, R any](g *Group, pattern string, handlerFn handler.HandlerFunc[T, R], mws ...Middleware) {
	g.Put(pattern, handler.HandleT(handlerFn, g.binder, g.renderer), mws...)
}

// MethodHandler registers a handler for the given HTTP method, backed by a
// generic HandlerFunc.
//
// MethodHandler 为指定 HTTP 方法注册一个由泛型 HandlerFunc 支持的处理器。
func MethodHandler[T, R any](g *Group, method, pattern string, handlerFn handler.HandlerFunc[T, R], mws ...Middleware) {
	g.MethodFunc(method, pattern, handler.HandleT(handlerFn, g.binder, g.renderer), mws...)
}
