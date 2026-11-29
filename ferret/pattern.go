package ferret

import (
	"strconv"
	"strings"
	"unicode"
)

// canonicalPattern returns a method-independent key for a route path pattern,
// with every named wildcard replaced by a generated name ("{p0}", "{p1}", ...).
// The "$" wildcard and the "..." suffix are preserved, as are all literal
// segments, the prefix and any trailing slash. Routes that differ only in
// wildcard names therefore share one key, which is what the 405-detection
// tree needs.
//
// Malformed patterns (unclosed braces or invalid wildcard names) are returned
// unchanged; the caller registers the original pattern on the main ServeMux
// first, so ServeMux reports the syntax error before this function matters.
//
// canonicalPattern 返回与方法无关的路由路径模式 key，把每个命名通配符替换为
// 生成的名称（"{p0}"、"{p1}" ……）。保留 "$" 通配符、尾部 "..."、所有字面量
// 段、前缀以及结尾斜杠。因此仅通配符名不同的路由会共用一个 key，这正是
// 405 检测 tree 所需要的。
//
// 非法模式（大括号未闭合或通配符名非法）原样返回；调用方会先在主 ServeMux
// 上注册原始模式，因此 ServeMux 会先于本函数报告语法错误。
func canonicalPattern(path string) string {
	var b strings.Builder
	b.Grow(len(path))

	n := 0
	for i := 0; i < len(path); {
		if path[i] != '{' {
			b.WriteByte(path[i])
			i++
			continue
		}

		end := strings.IndexByte(path[i:], '}')
		if end < 0 {
			// Unclosed wildcard: leave the remainder untouched.
			//
			// 通配符未闭合：原样保留剩余部分。
			b.WriteString(path[i:])
			return b.String()
		}
		end += i

		inner := path[i+1 : end]
		if inner == "$" {
			b.WriteString("{$}")
			i = end + 1
			continue
		}

		multi := strings.HasSuffix(inner, "...")
		name := strings.TrimSuffix(inner, "...")
		if !isValidWildcardName(name) {
			// Invalid wildcard: return the original pattern so that ServeMux
			// reports the error.
			//
			// 通配符非法：返回原始模式，由 ServeMux 报告错误。
			return path
		}

		b.WriteByte('{')
		b.WriteByte('p')
		b.WriteString(strconv.Itoa(n))
		if multi {
			b.WriteString("...")
		}
		b.WriteByte('}')
		n++
		i = end + 1
	}
	return b.String()
}

// isValidWildcardName reports whether name is a valid ServeMux wildcard name:
// a non-empty Go identifier (letters, digits, underscore; no leading digit).
//
// isValidWildcardName 判断 name 是否为合法的 ServeMux 通配符名：
// 非空 Go 标识符（字母、数字、下划线；不能以数字开头）。
func isValidWildcardName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		switch {
		case r == '_' || unicode.IsLetter(r):
		case i > 0 && unicode.IsDigit(r):
		default:
			return false
		}
	}
	return true
}
