package ferret

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestGroupRouting(t *testing.T) {
	sm := http.NewServeMux()
	g := NewRootGroup(sm)

	g.Get("/hello", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("get"))
	})
	g.Post("/hello", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("post"))
	})

	h := g.Handler()

	tests := []struct {
		method string
		path   string
		code   int
		body   string
	}{
		{"GET", "/hello", 200, "get"},
		{"POST", "/hello", 200, "post"},
		{"PUT", "/hello", 405, ""},
		{"GET", "/unknown", 404, ""},
	}
	for _, tc := range tests {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.path, nil)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.code {
				t.Fatalf("expected %d, got %d", tc.code, w.Code)
			}
			if tc.body != "" && w.Body.String() != tc.body {
				t.Fatalf("expected body %q, got %q", tc.body, w.Body.String())
			}
		})
	}
}

func TestSubGroup(t *testing.T) {
	sm := http.NewServeMux()
	root := NewRootGroup(sm)
	api := root.Group("/api")

	api.Get("/users", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("users"))
	})
	root.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})

	h := root.Handler()

	r1 := httptest.NewRequest("GET", "/api/users", nil)
	w1 := httptest.NewRecorder()
	h.ServeHTTP(w1, r1)
	if w1.Code != 200 || w1.Body.String() != "users" {
		t.Fatalf("sub-group route failed: %d %s", w1.Code, w1.Body.String())
	}

	r2 := httptest.NewRequest("GET", "/health", nil)
	w2 := httptest.NewRecorder()
	h.ServeHTTP(w2, r2)
	if w2.Code != 200 || w2.Body.String() != "ok" {
		t.Fatalf("root route failed: %d %s", w2.Code, w2.Body.String())
	}
}

func TestMethodNotAllowed(t *testing.T) {
	sm := http.NewServeMux()
	g := NewRootGroup(sm)
	g.Get("/only-get", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	})

	h := g.Handler()

	r := httptest.NewRequest("POST", "/only-get", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 405 {
		t.Fatalf("expected 405, got %d", w.Code)
	}
	allow := w.Header().Get("Allow")
	if allow != "GET" {
		t.Fatalf("expected Allow: GET, got %q", allow)
	}
}

func TestCustomNotFound(t *testing.T) {
	sm := http.NewServeMux()
	g := NewRootGroup(sm)
	g.NotFound(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
		w.Write([]byte("custom not found"))
	})

	h := g.Handler()
	r := httptest.NewRequest("GET", "/nope", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Body.String() != "custom not found" {
		t.Fatalf("expected custom not found, got %q", w.Body.String())
	}
}

func TestCustomMethodNotAllowed(t *testing.T) {
	sm := http.NewServeMux()
	g := NewRootGroup(sm)
	g.Get("/only-get", func(w http.ResponseWriter, r *http.Request) {})
	g.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(405)
		w.Write([]byte("nope"))
	})

	h := g.Handler()
	r := httptest.NewRequest("POST", "/only-get", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Body.String() != "nope" {
		t.Fatalf("expected custom 405 body, got %q", w.Body.String())
	}
}

func TestSubGroupMiddleware(t *testing.T) {
	sm := http.NewServeMux()
	root := NewRootGroup(sm)

	marker := ""
	markMW := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			marker += "A"
			next.ServeHTTP(w, r)
		})
	}

	api := root.Group("/api", WithMiddleware(markMW))
	api.Get("/test", func(w http.ResponseWriter, r *http.Request) {
		marker += "B"
	})

	h := root.Handler()
	r := httptest.NewRequest("GET", "/api/test", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if marker != "AB" {
		t.Fatalf("expected middleware applied, marker=%q", marker)
	}
}

// TestMethodNotAllowedDifferentWildcardNames verifies that routes sharing the
// same path structure but using different wildcard names do not make the
// 405-detection tree panic, and that both methods are reported in Allow.
//
// TestMethodNotAllowedDifferentWildcardNames 验证：路径结构相同但通配符名不同的
// 路由不会让 405 检测 tree panic，且 Allow 会合并两个方法。
func TestMethodNotAllowedDifferentWildcardNames(t *testing.T) {
	sm := http.NewServeMux()
	g := NewRootGroup(sm)
	g.Get("/u/{id}", func(w http.ResponseWriter, r *http.Request) {})
	g.Post("/u/{name}", func(w http.ResponseWriter, r *http.Request) {})

	h := g.Handler()

	r := httptest.NewRequest("PUT", "/u/42", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", w.Code)
	}
	if allow := w.Header().Get("Allow"); allow != "GET, POST" {
		t.Fatalf("expected Allow %q, got %q", "GET, POST", allow)
	}
}

// TestMethodNotAllowedMixedShapes verifies 405 detection keeps working when
// different methods register different path shapes.
//
// TestMethodNotAllowedMixedShapes 验证：不同方法注册不同路径结构时，
// 405 检测仍按各自的结构工作。
func TestMethodNotAllowedMixedShapes(t *testing.T) {
	sm := http.NewServeMux()
	g := NewRootGroup(sm)
	g.Get("/u/{id}", func(w http.ResponseWriter, r *http.Request) {})
	g.Post("/u/{name}/posts", func(w http.ResponseWriter, r *http.Request) {})

	h := g.Handler()

	tests := []struct {
		path      string
		wantAllow string
	}{
		{"/u/42", "GET"},
		{"/u/42/posts", "POST"},
	}
	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			r := httptest.NewRequest("PUT", tc.path, nil)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)

			if w.Code != http.StatusMethodNotAllowed {
				t.Fatalf("expected 405, got %d", w.Code)
			}
			if allow := w.Header().Get("Allow"); allow != tc.wantAllow {
				t.Fatalf("expected Allow %q, got %q", tc.wantAllow, allow)
			}
		})
	}
}

// TestMethodNotAllowedSameMethodDifferentWildcardNames verifies that two
// routes with the same method and path structure still panic, and that the
// panic comes from the original-pattern registration (not the canonicalized
// 405 tree).
//
// TestMethodNotAllowedSameMethodDifferentWildcardNames 验证：同方法、同路径结构
// 的重复路由仍然 panic，且 panic 来自原始模式注册（而非规范化后的 405 tree）。
func TestMethodNotAllowedSameMethodDifferentWildcardNames(t *testing.T) {
	sm := http.NewServeMux()
	g := NewRootGroup(sm)

	defer func() {
		rec := recover()
		if rec == nil {
			t.Fatal("expected a duplicate-route panic from ServeMux")
		}
		msg := fmt.Sprint(rec)
		if !strings.Contains(msg, "/u/{id}") || !strings.Contains(msg, "/u/{name}") {
			t.Fatalf("panic should come from the original pattern registration, got: %v", rec)
		}
	}()

	g.Get("/u/{id}", func(w http.ResponseWriter, r *http.Request) {})
	g.Get("/u/{name}", func(w http.ResponseWriter, r *http.Request) {})
}

// TestConcurrentRegistrationAndDispatch verifies that registering routes,
// setting 404/405 handlers, and serving requests can run concurrently. The
// route table, the 404 handler and the 405 handler are all read on the
// request path, so the test is meaningful under -race.
//
// TestConcurrentRegistrationAndDispatch 验证：注册路由、设置 404/405 处理器
// 与服务请求可以并发执行。路由表与 404/405 处理器都在请求路径上被读取，
// 因此该测试在 -race 下有意义。
func TestConcurrentRegistrationAndDispatch(t *testing.T) {
	sm := http.NewServeMux()
	g := NewRootGroup(sm)
	g.Get("/r0", func(w http.ResponseWriter, r *http.Request) {})

	h := g.Handler()

	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		for i := 1; i <= 100; i++ {
			g.Get(fmt.Sprintf("/r%d", i), func(w http.ResponseWriter, r *http.Request) {})
		}
		g.NotFound(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		})
		g.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusMethodNotAllowed)
		})
	}()

	go func() {
		defer wg.Done()
		for i := 0; i < 500; i++ {
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/r0", nil))
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/missing", nil))
		}
	}()

	wg.Wait()
}

// TestMethodNotAllowedHandle verifies that a method-qualified pattern
// registered through Handle participates in 405 detection.
//
// TestMethodNotAllowedHandle 验证：通过 Handle 注册的带方法前缀模式参与
// 405 检测。
func TestMethodNotAllowedHandle(t *testing.T) {
	sm := http.NewServeMux()
	g := NewRootGroup(sm)
	g.Handle("GET /h", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	w := httptest.NewRecorder()
	g.Handler().ServeHTTP(w, httptest.NewRequest("POST", "/h", nil))

	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", w.Code)
	}
	if allow := w.Header().Get("Allow"); allow != "GET" {
		t.Fatalf("expected Allow GET, got %q", allow)
	}
}

// TestHandleWithoutMethodMatchesAllMethods verifies that a pattern without a
// method prefix is not treated as a 405 candidate.
//
// TestHandleWithoutMethodMatchesAllMethods 验证：不带方法前缀的模式不会被当作
// 405 候选。
func TestHandleWithoutMethodMatchesAllMethods(t *testing.T) {
	sm := http.NewServeMux()
	g := NewRootGroup(sm)
	g.Handle("/all", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	w := httptest.NewRecorder()
	g.Handler().ServeHTTP(w, httptest.NewRequest("POST", "/all", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}

// TestHandleAppliesGroupPrefix verifies that Handle applies the group's path
// prefix, like Get/Post.
//
// TestHandleAppliesGroupPrefix 验证：Handle 会像 Get/Post 一样应用分组路径前缀。
func TestHandleAppliesGroupPrefix(t *testing.T) {
	sm := http.NewServeMux()
	root := NewRootGroup(sm)
	api := root.Group("/api")
	api.Handle("GET /h", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	w := httptest.NewRecorder()
	root.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/h", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 at /api/h, got %d", w.Code)
	}

	w2 := httptest.NewRecorder()
	root.Handler().ServeHTTP(w2, httptest.NewRequest("GET", "/h", nil))
	if w2.Code != http.StatusNotFound {
		t.Fatalf("expected 404 at /h, got %d", w2.Code)
	}

	w3 := httptest.NewRecorder()
	root.Handler().ServeHTTP(w3, httptest.NewRequest("POST", "/api/h", nil))
	if w3.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 at /api/h, got %d", w3.Code)
	}
}

// TestSubGroupNotFoundShared verifies that a NotFound handler set on a
// sub-group is visible from the root handler.
//
// TestSubGroupNotFoundShared 验证：在子分组设置的 NotFound 对根 handler 生效。
func TestSubGroupNotFoundShared(t *testing.T) {
	sm := http.NewServeMux()
	root := NewRootGroup(sm)
	child := root.Group("/c")
	child.NotFound(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})

	w := httptest.NewRecorder()
	root.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/missing", nil))

	if w.Code != http.StatusTeapot {
		t.Fatalf("expected 418 from sub-group NotFound, got %d", w.Code)
	}
}

// TestSubGroupMethodNotAllowedShared verifies that a MethodNotAllowed handler
// set on a sub-group is visible from the root handler.
//
// TestSubGroupMethodNotAllowedShared 验证：在子分组设置的 MethodNotAllowed
// 对根 handler 生效。
func TestSubGroupMethodNotAllowedShared(t *testing.T) {
	sm := http.NewServeMux()
	root := NewRootGroup(sm)
	root.Get("/only-get", func(w http.ResponseWriter, r *http.Request) {})
	child := root.Group("/c")
	child.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})

	w := httptest.NewRecorder()
	root.Handler().ServeHTTP(w, httptest.NewRequest("POST", "/only-get", nil))

	if w.Code != http.StatusTeapot {
		t.Fatalf("expected 418 from sub-group MethodNotAllowed, got %d", w.Code)
	}
}

// TestConcurrentSubGroupRegistrationAndDispatch verifies that sub-group route
// registration can run concurrently with request dispatch. The route table is
// shared by all groups, so it must be protected by a shared lock.
//
// TestConcurrentSubGroupRegistrationAndDispatch 验证：子分组注册可以与请求分发
// 并发执行。路由表由所有分组共享，因此必须用共享锁保护。
func TestConcurrentSubGroupRegistrationAndDispatch(t *testing.T) {
	sm := http.NewServeMux()
	root := NewRootGroup(sm)
	root.Get("/r0", func(w http.ResponseWriter, r *http.Request) {})
	child := root.Group("/c")
	h := root.Handler()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			child.Get(fmt.Sprintf("/r%d", i), func(w http.ResponseWriter, r *http.Request) {})
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 2000; i++ {
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/r0", nil))
		}
	}()
	wg.Wait()
}

// TestConcurrentGroupAndUse verifies that Use and Group can run concurrently.
//
// TestConcurrentGroupAndUse 验证：Use 与 Group 可以并发执行。
func TestConcurrentGroupAndUse(t *testing.T) {
	sm := http.NewServeMux()
	root := NewRootGroup(sm)
	mw := func(next http.Handler) http.Handler { return next }

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 500; i++ {
			root.Use(mw)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 500; i++ {
			root.Group(fmt.Sprintf("/g%d", i))
		}
	}()
	wg.Wait()
}

// optionTestRender captures the code and value passed by HandleT.
//
// optionTestRender 记录 HandleT 传入的状态码与渲染值。
type optionTestRender struct {
	code int
	v    any
}

func (rr *optionTestRender) Render(w http.ResponseWriter, _ *http.Request, code int, v any) error {
	rr.code, rr.v = code, v
	w.WriteHeader(code)
	return nil
}

func TestGroupOptionBinderAndRender(t *testing.T) {
	sm := http.NewServeMux()
	type req struct{ Name string }
	bound := false
	binder := func(_ *http.Request, v any) error {
		bound = true
		if p, ok := v.(*req); ok {
			p.Name = "custom"
		}
		return nil
	}
	rr := &optionTestRender{}
	root := NewRootGroup(sm, WithBinder(binder), WithRender(rr.Render))

	GetHandler(root, "/x", func(_ context.Context, r req) (int, string, error) {
		return 0, r.Name, nil
	})

	w := httptest.NewRecorder()
	root.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/x", nil))

	if !bound {
		t.Fatal("expected custom binder to be used")
	}
	if got, ok := rr.v.(string); !ok || got != "custom" {
		t.Fatalf("expected renderer value custom, got %#v", rr.v)
	}
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}

func TestSubGroupInheritsBinderAndRender(t *testing.T) {
	sm := http.NewServeMux()
	type req struct{ Src string }
	binder := func(_ *http.Request, v any) error {
		if p, ok := v.(*req); ok {
			p.Src = "root"
		}
		return nil
	}
	rr := &optionTestRender{}
	root := NewRootGroup(sm, WithBinder(binder), WithRender(rr.Render))
	child := root.Group("/child")

	GetHandler(child, "/x", func(_ context.Context, r req) (int, string, error) {
		return 0, r.Src, nil
	})

	w := httptest.NewRecorder()
	root.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/child/x", nil))

	if got, ok := rr.v.(string); !ok || got != "root" {
		t.Fatalf("expected inherited binder value root, got %#v", rr.v)
	}
	if rr.code != http.StatusOK {
		t.Fatalf("expected renderer code 200, got %d", rr.code)
	}
}

func TestSubGroupOverridesBinder(t *testing.T) {
	sm := http.NewServeMux()
	type req struct{ Src string }
	rootBinder := func(_ *http.Request, v any) error {
		if p, ok := v.(*req); ok {
			p.Src = "root"
		}
		return nil
	}
	childBinder := func(_ *http.Request, v any) error {
		if p, ok := v.(*req); ok {
			p.Src = "child"
		}
		return nil
	}

	root := NewRootGroup(sm, WithBinder(rootBinder))
	child := root.Group("/child", WithBinder(childBinder))

	GetHandler(root, "/root", func(_ context.Context, r req) (int, string, error) {
		return 0, r.Src, nil
	})
	GetHandler(child, "/x", func(_ context.Context, r req) (int, string, error) {
		return 0, r.Src, nil
	})

	h := root.Handler()
	tests := []struct {
		path string
		body string
	}{
		{"/root", `"root"`},
		{"/child/x", `"child"`},
	}
	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
			if !strings.Contains(w.Body.String(), tc.body) {
				t.Fatalf("expected %s, got %q", tc.body, w.Body.String())
			}
		})
	}
}
