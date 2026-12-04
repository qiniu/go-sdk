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

// CreateSandboxError 表示沙箱已经创建成功，但 SDK 获取 Envd 认证信息失败。
// 调用方可用 SandboxID 调用 [Client.Kill] 清理沙箱。
type CreateSandboxError struct {
	// SandboxID 是已创建的沙箱 ID。
	SandboxID string
	// Err 是获取 Envd 认证信息时的错误。
	Err error
}

// Error 返回包含沙箱 ID 的错误描述。
func (e *CreateSandboxError) Error() string {
	return fmt.Sprintf("create sandbox %s: %v", e.SandboxID, e.Err)
}

// Unwrap 返回获取 Envd 认证信息时的原始错误。
func (e *CreateSandboxError) Unwrap() error {
	return e.Err
}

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
	retryAfter, hasRetryAfter := parseRetryAfter(resp.Header.Get("Retry-After"), time.Now())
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

func parseRetryAfter(value string, now time.Time) (time.Duration, bool) {
	value = strings.TrimSpace(value)
	if value != "" && strings.Trim(value, "0123456789") == "" {
		const maxDelay = time.Duration(1<<63 - 1)
		seconds, err := strconv.ParseUint(value, 10, 64)
		if err != nil || seconds > uint64(maxDelay/time.Second) {
			return maxDelay, true
		}
		return time.Duration(seconds) * time.Second, true
	}
	retryAt, err := http.ParseTime(value)
	if err != nil {
		return 0, false
	}
	return max(0, retryAt.Sub(now)), true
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
