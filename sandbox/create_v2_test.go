//go:build unit

package sandbox

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateV2RetryUsesSameRequest(t *testing.T) {
	tests := []struct {
		name        string
		status      int
		shouldRetry string
		retryAfter  string
		wantRetry   bool
	}{
		{"request in flight", http.StatusConflict, "true", "", true},
		{"concurrency limit", http.StatusTooManyRequests, "true", "", true},
		{"retryable capacity refusal", http.StatusServiceUnavailable, "true", "", true},
		{"retry delay exceeds limit", http.StatusServiceUnavailable, "true", "3600", false},
		{"HTTP date exceeds retry limit", http.StatusServiceUnavailable, "true", time.Now().UTC().Add(time.Hour).Format(http.TimeFormat), false},
		{"terminal service error", http.StatusServiceUnavailable, "false", "", false},
		{"service error without retry guidance", http.StatusServiceUnavailable, "", "", false},
		{"different request", http.StatusConflict, "false", "", false},
		{"unknown outcome", http.StatusUnprocessableEntity, "false", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			var key, firstBody string
			mux := http.NewServeMux()
			mux.HandleFunc("POST /v2/sandboxes", func(w http.ResponseWriter, r *http.Request) {
				calls++
				body, err := io.ReadAll(r.Body)
				assert.NoError(t, err)
				w.Header().Set("Content-Type", "application/json")
				if calls == 1 {
					firstBody = string(body)
					key = r.Header.Get("Idempotency-Key")
					assert.NotEmpty(t, key)
					assert.JSONEq(t, `{
						"templateID":"base","cpuCount":2,"mcp":{"demo":{}},
						"network":{"allowPublicTraffic":false},
						"injections":[{"type":"environment_variable","secret_name":"TOKEN","secret_value":"demo","allowed_hosts":["example.com"]}]
					}`, firstBody)
					if tt.shouldRetry != "" {
						w.Header().Set("Should-Retry", tt.shouldRetry)
					}
					if tt.retryAfter != "" {
						w.Header().Set("Retry-After", tt.retryAfter)
					}
					w.WriteHeader(tt.status)
					_, _ = io.WriteString(w, `{"message":"not ready"}`)
					return
				}
				assert.Equal(t, key, r.Header.Get("Idempotency-Key"))
				assert.Equal(t, firstBody, string(body))
				w.WriteHeader(http.StatusCreated)
				_, _ = io.WriteString(w, `{"sandboxID":"sb-1","envdAccessToken":"token"}`)
			})
			server := httptest.NewServer(mux)
			defer server.Close()
			retries := 1
			cpu, publicTraffic, secure := int32(2), false, true
			mcp := map[string]any{"demo": map[string]any{}}
			c, err := NewClient(&Config{
				Endpoint: server.URL, RetryMax: &retries,
				RetryBackoff: func(int) time.Duration {
					cpu = 4
					mcp["changed"] = true
					return 0
				},
			})
			require.NoError(t, err)
			injections := []SandboxInjectionSpec{{EnvironmentVariable: &VariableInjection{
				SecretName: "TOKEN", SecretValue: "demo", AllowedHosts: []string{"example.com"},
			}}}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			sb, err := c.CreateV2(ctx, CreateParams{
				TemplateID: "base", CPUCount: &cpu, Secure: &secure, MCP: mcp, Injections: &injections,
				Network: &NetworkConfig{AllowPublicTraffic: &publicTraffic},
			})
			if tt.wantRetry {
				require.NoError(t, err)
				assert.Equal(t, "sb-1", sb.ID())
				assert.Equal(t, 2, calls)
			} else {
				var apiErr *APIError
				require.ErrorAs(t, err, &apiErr)
				assert.Equal(t, tt.status, apiErr.StatusCode)
				assert.Equal(t, 1, calls)
			}
		})
	}
}

func TestCreateV2DoesNotReplayLostResponse(t *testing.T) {
	var calls atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /v2/sandboxes", func(w http.ResponseWriter, r *http.Request) {
		_, err := io.Copy(io.Discard, r.Body)
		assert.NoError(t, err)
		if calls.Add(1) == 1 {
			conn, _, err := http.NewResponseController(w).Hijack()
			if assert.NoError(t, err) {
				assert.NoError(t, conn.Close())
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"sandboxID":"sb-2","envdAccessToken":"token"}`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	httpClient := server.Client()
	resp, err := httpClient.Get(server.URL)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	retries := 1
	c, err := NewClient(&Config{
		Endpoint:     server.URL,
		HTTPClient:   httpClient,
		RetryMax:     &retries,
		RetryBackoff: func(int) time.Duration { return 0 },
	})
	require.NoError(t, err)

	var reused atomic.Bool
	ctx := httptrace.WithClientTrace(context.Background(), &httptrace.ClientTrace{
		GotConn: func(info httptrace.GotConnInfo) {
			if info.Reused {
				reused.Store(true)
			}
		},
	})
	sb, err := c.CreateV2(ctx, CreateParams{TemplateID: "base"})
	require.True(t, reused.Load(), "creation must use the warmed HTTP connection")
	require.ErrorIs(t, err, io.EOF)
	assert.Nil(t, sb)
	assert.EqualValues(t, 1, calls.Load())
}

func TestCreateV2RequiresEnvdAuthentication(t *testing.T) {
	mux := http.NewServeMux()
	var lookups atomic.Int32
	mux.HandleFunc("POST /v2/sandboxes", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"sandboxID":"sb-1"}`)
	})
	mux.HandleFunc("GET /sandboxes/sb-1", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if lookups.Add(1) == 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, `{"message":"detail unavailable"}`)
			return
		}
		_, _ = io.WriteString(w, `{"sandboxID":"sb-1"}`)
	})
	mux.HandleFunc("DELETE /sandboxes/sb-1", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	c, err := NewClient(&Config{Endpoint: server.URL})
	require.NoError(t, err)

	secure := false
	_, err = c.CreateV2(context.Background(), CreateParams{TemplateID: "base", Secure: &secure})
	require.ErrorContains(t, err, "Secure cannot be false")
	sb, err := c.CreateV2(context.Background(), CreateParams{TemplateID: "base"})
	assert.Nil(t, sb)
	require.ErrorContains(t, err, "sb-1: missing Envd access token")
	var createErr *CreateSandboxError
	require.ErrorAs(t, err, &createErr)
	assert.Equal(t, "sb-1", createErr.SandboxID)
	require.NoError(t, c.Kill(context.Background(), createErr.SandboxID))

	_, err = c.CreateV2(context.Background(), CreateParams{TemplateID: "base"})
	require.ErrorAs(t, err, &createErr)
	assert.Equal(t, "sb-1", createErr.SandboxID)
	var apiErr *APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusServiceUnavailable, apiErr.StatusCode)
}
