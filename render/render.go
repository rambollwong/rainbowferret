// Package render writes JSON, XML, text, empty and streamed HTTP responses.
//
// Package render 写出 JSON、XML、文本、空响应与流式 HTTP 响应。
package render

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"io"
	"net/http"
)

// JSON renders v as JSON with the given HTTP status code and answers a 204
// status with an empty body via WriteNoContent. It is the default
// handler.Render used by HandleT. The request r is unused; it exists to match
// the handler.Render signature. It returns the encoding or write error; an
// encoding failure still writes a 500 response first.
//
// JSON 以给定的 HTTP 状态码将 v 渲染为 JSON，并在状态码为 204 时用
// WriteNoContent 写出空响应体。它是 HandleT 默认使用的 handler.Render。
// 请求参数 r 未使用，仅为匹配 handler.Render 签名。它返回编码或写出错误；
// 编码失败时会先写出 500 响应。
func JSON(w http.ResponseWriter, _ *http.Request, code int, v any) error {
	if code == http.StatusNoContent {
		WriteNoContent(w)
		return nil
	}
	return WriteJSON(w, code, v)
}

// WriteJSON writes a JSON-encoded response with the given status code and
// returns the encoding or write error. The value is encoded before any header
// is written, so an encoding failure can still produce a 500 response instead
// of a truncated success response.
//
// WriteJSON 以给定的状态码写入 JSON 编码的响应，并返回编码或写出错误。编码在
// 任何响应头写出之前完成，因此编码失败仍能返回 500，而不是一个被截断的成功响应。
func WriteJSON(w http.ResponseWriter, code int, v any) error {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(v); err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return err
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	if _, err := w.Write(buf.Bytes()); err != nil {
		return err
	}
	return nil
}

// WriteNoContent writes a 204 No Content response with an empty body.
//
// WriteNoContent 写入一个无内容的 204 响应。
func WriteNoContent(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}

// WriteText writes a plain text response with the given status code and
// returns the write error.
//
// WriteText 以给定的状态码写入纯文本响应，并返回写出错误。
func WriteText(w http.ResponseWriter, code int, text string) error {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(code)
	_, err := io.WriteString(w, text)
	return err
}

// WriteXML writes an XML-encoded response with the given status code and
// returns the encoding or write error. The value is encoded before any header
// is written, so an encoding failure can still produce a 500 response. The XML
// declaration header is automatically prepended to the output.
//
// WriteXML 以给定的状态码写入 XML 编码的响应，并返回编码或写出错误。编码在任何
// 响应头写出之前完成，因此编码失败仍能返回 500。输出中会自动添加 XML 声明头。
func WriteXML(w http.ResponseWriter, code int, v any) error {
	var buf bytes.Buffer
	if err := xml.NewEncoder(&buf).Encode(v); err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return err
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(code)
	if _, err := io.WriteString(w, xml.Header); err != nil {
		return err
	}
	if _, err := w.Write(buf.Bytes()); err != nil {
		return err
	}
	return nil
}

// WriteStream reads from r and writes it to the response body with the given
// status code and Content-Type, returning the copy error. It is suitable for
// streaming large payloads, file downloads, or Server-Sent Events (with
// "text/event-stream").
//
// WriteStream 从 r 中读取数据并写入响应体，使用指定的状态码和 Content-Type，
// 并返回拷贝错误。适用于流式传输大文件、文件下载或 Server-Sent Events
// （配合 "text/event-stream"）。
func WriteStream(w http.ResponseWriter, code int, contentType string, r io.Reader) error {
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(code)
	_, err := io.Copy(w, r)
	return err
}
