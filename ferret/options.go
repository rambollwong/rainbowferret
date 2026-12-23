package ferret

import (
	"github.com/rambollwong/rainbowferret/handler"
)

// GroupOption configures a Group when it is created by NewRootGroup or Group.
// Options are applied in the order they are passed.
//
// GroupOption 在 NewRootGroup 或 Group 创建分组时配置 Group。选项按传入顺序
// 应用。
type GroupOption interface {
	apply(g *Group)
}

// optionFunc adapts a plain function to GroupOption.
//
// optionFunc 将普通函数适配为 GroupOption。
type optionFunc func(g *Group)

func (f optionFunc) apply(g *Group) { f(g) }

// WithMiddleware returns an option that appends middleware to the group.
//
// WithMiddleware 返回一个向分组追加中间件的选项。
func WithMiddleware(middleware ...Middleware) GroupOption {
	return optionFunc(func(g *Group) {
		g.middlewares = append(g.middlewares, middleware...)
	})
}

// WithBinder returns an option that sets the request binder used by the
// group's generic handlers. A nil binder leaves the group's binder unchanged.
//
// WithBinder 返回一个设置分组泛型处理器请求绑定器的选项。binder 为 nil 时
// 不改变分组原有的绑定器。
func WithBinder(binder handler.Binder) GroupOption {
	return optionFunc(func(g *Group) {
		if binder != nil {
			g.binder = binder
		}
	})
}

// WithRender returns an option that sets the response renderer used by the
// group's generic handlers. A nil renderer leaves the group's renderer
// unchanged.
//
// WithRender 返回一个设置分组泛型处理器响应渲染器的选项。renderer 为 nil 时
// 不改变分组原有的渲染器。
func WithRender(renderer handler.Render) GroupOption {
	return optionFunc(func(g *Group) {
		if renderer != nil {
			g.renderer = renderer
		}
	})
}
