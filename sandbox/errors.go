package sandbox

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"connectrpc.com/connect"
)

// APIError 表示 API 返回的非预期 HTTP 响应。
type APIError struct {
	StatusCode int
	Body       []byte

	// Reqid 是从响应头 X-Reqid 中提取的请求 ID，用于链路追踪和日志排查。
	Reqid string
	// Code 是从响应 body 中解析出的错误码（如果有）。
	Code string
	// Message 是从响应 body 中解析出的错误消息（如果有）。
	Message string

	retryAfter    time.Duration
	hasRetryAfter bool
	shouldRetry   *bool
}

// Error 实现 error 接口。
func (e *APIError) Error() string {
	prefix := fmt.Sprintf("api error: status %d", e.StatusCode)
	if e.Reqid != "" {
		prefix += ", reqid: " + e.Reqid
	}
	if e.Message != "" {
		return prefix + ": " + e.Message
	}
	if len(e.Body) > 0 {
		return prefix + ", body: " + string(e.Body)
	}
	return prefix
}

// newAPIError 从 HTTP 响应创建 APIError，提取 X-Reqid 头并解析 JSON body。
func newAPIError(resp *http.Response, body []byte) *APIError {
	retryAfter, hasRetryAfter := parseRetryAfter(resp.Header.Get("Retry-After"))
	e := &APIError{
		StatusCode:    resp.StatusCode,
		Body:          body,
		Reqid:         resp.Header.Get("X-Reqid"),
		retryAfter:    retryAfter,
		hasRetryAfter: hasRetryAfter,
	}
	if retry, err := strconv.ParseBool(resp.Header.Get("Should-Retry")); err == nil {
		e.shouldRetry = &retry
	}
	e.Code, e.Message = parseAPIErrorBody(body)
	return e
}

func apiRetryAfter(err error) (time.Duration, bool) {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.retryAfter, apiErr.hasRetryAfter
	}
	return 0, false
}

func parseRetryAfter(value string) (time.Duration, bool) {
	seconds, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || seconds < 0 || seconds > int64((1<<63-1)/int64(time.Second)) {
		return 0, false
	}
	return time.Duration(seconds) * time.Second, true
}

// parseAPIErrorBody 尝试从 JSON body 中解析 code 和 message 字段。
func parseAPIErrorBody(body []byte) (code, message string) {
	if len(body) == 0 {
		return "", ""
	}
	var parsed struct {
		Code      json.RawMessage `json:"code"`
		ErrorCode string          `json:"error_code"`
		Message   string          `json:"message"`
	}
	if json.Unmarshal(body, &parsed) == nil {
		var legacyCode string
		_ = json.Unmarshal(parsed.Code, &legacyCode)
		return cmp.Or(parsed.ErrorCode, legacyCode), parsed.Message
	}
	return "", ""
}

// isNotFoundError 判断错误是否为"未找到"类型。
func isNotFoundError(err error) bool {
	if apiErr, ok := err.(*APIError); ok {
		return apiErr.StatusCode == http.StatusNotFound
	}
	if connect.CodeOf(err) == connect.CodeNotFound {
		return true
	}
	return false
}
