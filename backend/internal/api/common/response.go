package common

import (
	"encoding/json"
	"net/http"
	"strconv"
)

// 统一业务错误码常量（与 docs/API_SPEC.md 严格一致）。
const (
	CodeOK                 = 0
	CodeBadRequest         = 40001
	CodeUnauthorized       = 40101
	CodeInsufficientPoints = 40201
	CodeForbidden          = 40301
	CodeNotFound           = 40401
	CodeConflict           = 40901
	CodePayloadTooBig      = 41301
	CodeTooManyReqs        = 42901
	CodeInternal           = 50001
	CodeUpstream           = 50201
	CodeUnavailable        = 50301
)

// Envelope 为全站统一 JSON 响应体。
type Envelope struct {
	Code    int    `json:"code"`
	Data    any    `json:"data"`
	Message string `json:"message"`
}

// PageData 为标准分页数据结构。
type PageData struct {
	Items    any   `json:"items"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
}

// OK 返回成功响应。
func OK(w http.ResponseWriter, data any) {
	WriteJSON(w, http.StatusOK, Envelope{Code: CodeOK, Data: data, Message: "ok"})
}

// Error 返回统一结构化错误响应。
func Error(w http.ResponseWriter, httpStatus, code int, message string) {
	WriteJSON(w, httpStatus, Envelope{Code: code, Data: nil, Message: message})
}

// WriteJSON 输出 JSON 响应体。
func WriteJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// DecodeJSON 安全解析请求 JSON（默认限制 8MB）。
func DecodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 8<<20))
	return dec.Decode(dst)
}

// ParsePagination 从查询参数提取安全的 page 与 page_size。
func ParsePagination(r *http.Request) (int, int) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page <= 0 {
		page = 1
	}
	size, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	if size <= 0 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	return page, size
}

// StubHandler 为等待业务工蜂填充的接口提供标准化 501 契约占位。
func StubHandler(moduleName, endpointDesc string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, http.StatusNotImplemented, Envelope{
			Code: CodeUnavailable,
			Data: map[string]string{
				"module":   moduleName,
				"endpoint": endpointDesc,
				"method":   r.Method,
				"path":     r.URL.Path,
			},
			Message: "接口契约已就绪，待业务模块实现填充",
		})
	}
}
