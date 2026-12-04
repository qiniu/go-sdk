//go:build unit

package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSnapshotRetryAndPagination(t *testing.T) {
	var key, firstBody string
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/sandboxes/sb-1/snapshots":
			calls++
			var body map[string]any
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			encoded, _ := json.Marshal(body)
			if calls == 1 {
				key = r.Header.Get("Idempotency-Key")
				firstBody = string(encoded)
			}
			assert.NotEmpty(t, key)
			assert.Equal(t, key, r.Header.Get("Idempotency-Key"))
			assert.Equal(t, firstBody, string(encoded))
			assert.Equal(t, false, body["memory"])
			if calls == 1 {
				w.WriteHeader(408)
				_, _ = w.Write([]byte(`{"code":408,"error_code":"snapshot_in_progress","message":"retry"}`))
				return
			}
			w.WriteHeader(201)
			_, _ = w.Write([]byte(`{"snapshotID":"snap-1","names":["team/demo:v1"]}`))
		case "/snapshots":
			assert.Equal(t, "sb-1", r.URL.Query().Get("sandboxID"))
			assert.Equal(t, "cursor", r.URL.Query().Get("nextToken"))
			w.Header().Set("X-Next-Token", "next")
			_, _ = w.Write([]byte(`[
				{"snapshotID":"snap-1","names":["team/demo:v1"],"buildID":"00000000-0000-0000-0000-000000000001",
				 "cpuCount":2,"memoryMB":1024,"diskSizeMB":8192,"createdAt":"2026-11-01T10:00:00Z",
				 "capturedAt":"2026-11-02T10:00:00Z","objectStorageBytes":0},
				{"snapshotID":"snap-2","names":[]}
			]`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	c, err := NewClient(&Config{Endpoint: server.URL, RetryBackoff: func(int) time.Duration { return 0 }})
	require.NoError(t, err)
	memory, name := false, "demo:v1"
	snap, err := c.CreateSnapshot(context.Background(), "sb-1", CreateSnapshotParams{Memory: &memory, Name: &name, IdempotencyKey: "capture-1"})
	require.NoError(t, err)
	assert.Equal(t, "snap-1", snap.SnapshotID)
	assert.Nil(t, snap.BuildID)
	assert.Equal(t, 2, calls)
	id, cursor := "sb-1", "cursor"
	page, err := c.ListSnapshots(context.Background(), &ListSnapshotsParams{SandboxID: &id, NextToken: &cursor})
	require.NoError(t, err)
	assert.Equal(t, "next", page.NextToken)
	require.Len(t, page.Items, 2)
	buildID := "00000000-0000-0000-0000-000000000001"
	cpu, memoryMB, diskMB := int32(2), int32(1024), int32(8192)
	createdAt := time.Date(2026, time.November, 1, 10, 0, 0, 0, time.UTC)
	capturedAt := createdAt.Add(24 * time.Hour)
	storageBytes := int64(0)
	assert.Equal(t, SnapshotInfo{
		SnapshotID: "snap-1", Names: []string{"team/demo:v1"}, BuildID: &buildID,
		CPUCount: &cpu, MemoryMB: &memoryMB, DiskSizeMB: &diskMB,
		CreatedAt: &createdAt, CapturedAt: &capturedAt, ObjectStorageBytes: &storageBytes,
	}, page.Items[0])
	assert.Equal(t, SnapshotInfo{SnapshotID: "snap-2", Names: []string{}}, page.Items[1])
}

func TestSandboxCreationSource(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/sandboxes/sb-1":
			_, _ = w.Write([]byte(`{"sandboxID":"sb-1","source":"snapshot"}`))
		case "/v2/sandboxes":
			_, _ = w.Write([]byte(`[{"sandboxID":"sb-1","source":"snapshot"},{"sandboxID":"sb-2","source":"template"},{"sandboxID":"sb-3"}]`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	c, err := NewClient(&Config{Endpoint: server.URL})
	require.NoError(t, err)
	ctx := context.Background()
	info, err := c.GetInfo(ctx, "sb-1")
	require.NoError(t, err)
	snapshot, template := SandboxCreationSourceSnapshot, SandboxCreationSourceTemplate
	assert.Equal(t, &snapshot, info.Source)
	page, err := c.List(ctx, nil)
	require.NoError(t, err)
	require.Len(t, page.Items, 3)
	assert.Equal(t, &snapshot, page.Items[0].Source)
	assert.Equal(t, &template, page.Items[1].Source)
	assert.Nil(t, page.Items[2].Source)
}

func TestEnvironmentVariableInjection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/sandboxes/sb-1/injections":
			_, _ = w.Write([]byte(`{"injections":[{"type":"environment_variable","secret_name":"DEMO_TOKEN","allowed_hosts":["example.com"],"injection_location":{"body":true}}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/sandboxes",
			r.Method == http.MethodPut && r.URL.Path == "/sandboxes/sb-1/injections":
			var body struct {
				Injections []json.RawMessage `json:"injections"`
			}
			if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&body)) || !assert.Len(t, body.Injections, 1) {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if r.Method == http.MethodPost {
				assert.JSONEq(t, `{"type":"environment_variable","secret_name":"DEMO_TOKEN","secret_value":"demo-original","allowed_hosts":["example.com"]}`, string(body.Injections[0]))
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"sandboxID":"sb-1","templateID":"tmpl","clientID":"c","envdAccessToken":"token","envdVersion":"1"}`))
				return
			}
			assert.JSONEq(t, `{"type":"environment_variable","secret_name":"DEMO_TOKEN","secret_value":"demo-rotated","allowed_hosts":["example.com"],"injection_location":{"header":false,"body":true}}`, string(body.Injections[0]))
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	c, err := NewClient(&Config{Endpoint: server.URL})
	require.NoError(t, err)
	ctx := context.Background()
	injection := &VariableInjection{SecretName: "DEMO_TOKEN", SecretValue: "demo-original", AllowedHosts: []string{"example.com"}}
	specs := []SandboxInjectionSpec{{EnvironmentVariable: injection}}
	sb, err := c.Create(ctx, CreateParams{TemplateID: "tmpl", Injections: &specs})
	require.NoError(t, err)

	location := &VariableInjectionLocation{Body: true}
	injection.SecretValue = "demo-rotated"
	injection.InjectionLocation = location
	require.NoError(t, sb.UpdateInjections(ctx, specs))
	got, err := sb.GetInjections(ctx)
	require.NoError(t, err)
	assert.Equal(t, []MaskedSandboxInjection{{EnvironmentVariable: &MaskedVariableInjection{
		SecretName: "DEMO_TOKEN", AllowedHosts: []string{"example.com"}, InjectionLocation: location,
	}}}, got)

	specs[0].HTTP = &HTTPInjection{BaseURL: "https://example.com"}
	require.ErrorContains(t, sb.UpdateInjections(ctx, specs), "exactly one injection type")
}

func TestSemanticAPIErrorWithNumericCode(t *testing.T) {
	e := newAPIError(&http.Response{StatusCode: 503, Header: http.Header{}}, []byte(`{"code":503,"error_code":"api_shutdown","message":"retry later"}`))
	assert.Equal(t, "api_shutdown", e.Code)
	assert.Equal(t, "retry later", e.Message)
}

func TestUpdatedControlPlaneRequests(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var body map[string]any
		if r.Method == http.MethodPost {
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		}
		switch r.URL.Path {
		case "/v2/sandboxes/sb-1/connect":
			assert.Equal(t, map[string]any{"cpuCount": float64(2), "memory": false}, body)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"sandboxID":"sb-1","templateID":"tmpl","clientID":"c","envdAccessToken":"token","envdVersion":"1"}`))
		case "/sandboxes/sb-1/pause":
			assert.Equal(t, map[string]any{"memory": false}, body)
			w.WriteHeader(http.StatusNoContent)
		case "/templates":
			_, _ = w.Write([]byte(`[{"templateID":"tmpl","maxCpuCount":8},{"templateID":"old"}]`))
		case "/templates/tmpl":
			_, _ = w.Write([]byte(`{"templateID":"tmpl","builds":[{"buildID":"00000000-0000-0000-0000-000000000001","maxCpuCount":8}]}`))
		case "/templates/tmpl/tags":
			_, _ = w.Write([]byte(`[{"tag":"v1","buildID":"00000000-0000-0000-0000-000000000001","createdAt":"2026-11-02T00:00:00Z"}]`))
		case "/v3/templates":
			assert.Equal(t, float64(0), body["minFreeDiskMb"])
			assert.Equal(t, float64(8), body["maxCpuCount"])
			assert.NotContains(t, body, "diskSizeMB")
			w.WriteHeader(202)
			_, _ = w.Write([]byte(`{"templateID":"tmpl","buildID":"00000000-0000-0000-0000-000000000001"}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	c, err := NewClient(&Config{Endpoint: server.URL})
	require.NoError(t, err)
	cpuCount, maxCPUCount := int32(2), int32(8)
	memory := false
	sb, err := c.Connect(context.Background(), "sb-1", ConnectParams{CPUCount: &cpuCount, Memory: &memory})
	require.NoError(t, err)
	require.NoError(t, sb.PauseWithParams(context.Background(), PauseParams{Memory: &memory}))
	templates, err := c.ListTemplates(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, templates, 2)
	assert.Equal(t, &maxCPUCount, templates[0].MaxCPUCount)
	assert.Nil(t, templates[1].MaxCPUCount)
	template, err := c.GetTemplate(context.Background(), "tmpl", nil)
	require.NoError(t, err)
	require.Len(t, template.Builds, 1)
	assert.Equal(t, &maxCPUCount, template.Builds[0].MaxCPUCount)
	tags, err := c.ListTemplateTags(context.Background(), "tmpl")
	require.NoError(t, err)
	require.Len(t, tags, 1)
	assert.Equal(t, "v1", tags[0].Tag)
	zero := int32(0)
	_, err = c.CreateTemplate(context.Background(), CreateTemplateParams{MinFreeDiskMB: &zero, MaxCPUCount: &maxCPUCount})
	require.NoError(t, err)
}

func TestConnectDoesNotHideUnconfirmedColdBoot(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			w.Header().Set("Should-Retry", "true")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error_code":"sandbox_filesystem_boot_unconfirmed","message":"cold boot could not be confirmed"}`))
			return
		}
		_, _ = w.Write([]byte(`{"sandboxID":"sb-1","envdAccessToken":"token"}`))
	}))
	defer server.Close()
	retries := 1
	c, err := NewClient(&Config{
		Endpoint: server.URL, RetryMax: &retries, RetryBackoff: func(int) time.Duration { return 0 },
	})
	require.NoError(t, err)
	memory := false
	_, err = c.Connect(context.Background(), "sb-1", ConnectParams{Memory: &memory})
	var apiErr *APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, "sandbox_filesystem_boot_unconfirmed", apiErr.Code)
	assert.Equal(t, 1, calls)
}

func TestConnectHonorsRetryHeaders(t *testing.T) {
	for _, tt := range []struct {
		name        string
		status      int
		shouldRetry string
		retryAfter  string
		wantTimeout bool
		wantRetry   bool
	}{
		{name: "explicit stop", shouldRetry: "false"},
		{name: "explicit retry for rate limit", status: http.StatusTooManyRequests, shouldRetry: "true", wantRetry: true},
		{name: "explicit retry for conflict", status: http.StatusConflict, shouldRetry: "true", wantRetry: true},
		{name: "implicit conflict stops", status: http.StatusConflict},
		{name: "delay exceeds limit", retryAfter: "3600"},
		{name: "HTTP date exceeds retry limit", retryAfter: time.Now().UTC().Add(time.Hour).Format(http.TimeFormat)},
		{name: "honor server delay", retryAfter: "2", wantTimeout: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var calls atomic.Int32
			status := tt.status
			if status == 0 {
				status = http.StatusServiceUnavailable
			}
			mux := http.NewServeMux()
			mux.HandleFunc("POST /v2/sandboxes/sb-1/connect", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if calls.Add(1) > 1 {
					_, _ = w.Write([]byte(`{"sandboxID":"sb-1","envdAccessToken":"token"}`))
					return
				}
				w.Header().Set("Should-Retry", tt.shouldRetry)
				w.Header().Set("Retry-After", tt.retryAfter)
				w.WriteHeader(status)
				_, _ = w.Write([]byte(`{"message":"unavailable"}`))
			})
			server := httptest.NewServer(mux)
			defer server.Close()
			retries := 1
			c, err := NewClient(&Config{
				Endpoint: server.URL, RetryMax: &retries, RetryBackoff: func(int) time.Duration { return 0 },
			})
			require.NoError(t, err)
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			_, err = c.Connect(ctx, "sb-1", ConnectParams{})
			if tt.wantRetry {
				require.NoError(t, err)
				assert.EqualValues(t, 2, calls.Load())
				return
			}
			if tt.wantTimeout {
				require.ErrorIs(t, err, context.DeadlineExceeded)
			} else {
				var apiErr *APIError
				require.ErrorAs(t, err, &apiErr)
				assert.Equal(t, status, apiErr.StatusCode)
			}
			assert.EqualValues(t, 1, calls.Load())
		})
	}
}

func TestConnectWithEmptyEnvdTokenChecksSandboxDetails(t *testing.T) {
	token := "fallback-token"
	for _, tt := range []struct {
		name, detail string
		wantToken    *string
	}{
		{name: "secure sandbox", detail: `{"sandboxID":"sb-1","envdAccessToken":"fallback-token"}`, wantToken: &token},
		{name: "sandbox without Envd authentication", detail: `{"sandboxID":"sb-1"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var lookups atomic.Int32
			mux := http.NewServeMux()
			mux.HandleFunc("POST /v2/sandboxes/sb-1/connect", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"sandboxID":"sb-1","envdAccessToken":""}`))
			})
			mux.HandleFunc("GET /sandboxes/sb-1", func(w http.ResponseWriter, r *http.Request) {
				lookups.Add(1)
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tt.detail))
			})
			server := httptest.NewServer(mux)
			defer server.Close()
			c, err := NewClient(&Config{Endpoint: server.URL})
			require.NoError(t, err)
			sb, err := c.Connect(context.Background(), "sb-1", ConnectParams{})
			require.NoError(t, err)
			assert.Equal(t, tt.wantToken, sb.envdAccessToken)
			assert.EqualValues(t, 1, lookups.Load())
		})
	}
}

func TestInvalidEnvironmentVariableInjectionIsRejectedBeforeSending(t *testing.T) {
	for _, tt := range []struct {
		name string
		edit func(*VariableInjection)
		want string
	}{
		{name: "no secret name", edit: func(v *VariableInjection) { v.SecretName = "" }, want: "SecretName and SecretValue"},
		{name: "no secret value", edit: func(v *VariableInjection) { v.SecretValue = "" }, want: "SecretName and SecretValue"},
		{name: "no domains", edit: func(v *VariableInjection) { v.AllowedHosts = nil }, want: "at least one AllowedHosts entry"},
		{name: "URL instead of domain", edit: func(v *VariableInjection) { v.AllowedHosts = []string{"https://example.com"} }, want: "exact domain names"},
		{name: "port", edit: func(v *VariableInjection) { v.AllowedHosts = []string{"example.com:443"} }, want: "exact domain names"},
		{name: "wildcard", edit: func(v *VariableInjection) { v.AllowedHosts = []string{"*.example.com"} }, want: "exact domain names"},
		{name: "both locations disabled", edit: func(v *VariableInjection) { v.InjectionLocation = &VariableInjectionLocation{} }, want: "Header or Body"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				t.Error("invalid injections must not reach the server")
				w.WriteHeader(http.StatusBadRequest)
			}))
			defer server.Close()
			c, err := NewClient(&Config{Endpoint: server.URL})
			require.NoError(t, err)
			variable := &VariableInjection{SecretName: "DEMO_TOKEN", SecretValue: "example-secret", AllowedHosts: []string{"example.com"}}
			tt.edit(variable)
			injections := []SandboxInjectionSpec{{EnvironmentVariable: variable}}
			_, err = c.CreateV2(context.Background(), CreateParams{TemplateID: "base", Injections: &injections})
			require.ErrorContains(t, err, tt.want)
			require.ErrorContains(t, c.UpdateInjections(context.Background(), "sb-1", injections), tt.want)
		})
	}
}

func TestNewCreateAndInjectionFields(t *testing.T) {
	memory := false
	body, err := (&CreateParams{TemplateID: "tmpl", AutoPauseMemory: &memory, AutoResume: &AutoResumeConfig{Enabled: false}}).toAPI()
	require.NoError(t, err)
	data, err := json.Marshal(body)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"autoPauseMemory":false`)
	assert.Contains(t, string(data), `"autoResume":{"enabled":false}`)
	conditions, secrets := map[string]string{"model": "demo"}, map[string]string{"api_key": "secret"}
	spec := &HTTPInjection{BaseURL: "https://example.com", IfBody: &conditions, Body: &secrets}
	saved, err := injectionSpecToAPI(InjectionSpec{HTTP: spec})
	require.NoError(t, err)
	data, err = json.Marshal(saved)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"body":{"api_key":"secret"}`)
	runtime, err := sandboxInjectionSpecToAPI(SandboxInjectionSpec{HTTP: spec})
	require.NoError(t, err)
	data, err = json.Marshal(runtime)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"if_body":{"model":"demo"}`)
	assert.Contains(t, string(data), `"body":{"api_key":"secret"}`)
}

func TestSnapshotRequiresIdempotencyKey(t *testing.T) {
	c := &Client{}
	_, err := c.CreateSnapshot(context.Background(), "sb-1", CreateSnapshotParams{})
	require.ErrorContains(t, err, "IdempotencyKey")
}

func TestSnapshotResumeAfterUnknownOutcome(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		assert.Equal(t, "capture-unknown", r.Header.Get("Idempotency-Key"))
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "demo", body["name"])
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			w.WriteHeader(408)
			_, _ = w.Write([]byte(`{"code":408,"message":"still processing"}`))
			return
		}
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"snapshotID":"original-snapshot","names":["demo"]}`))
	}))
	defer server.Close()
	retries := 0
	c, err := NewClient(&Config{Endpoint: server.URL, RetryMax: &retries})
	require.NoError(t, err)
	name := "demo"
	params := CreateSnapshotParams{Name: &name, IdempotencyKey: "capture-unknown"}
	snapshot, err := c.CreateSnapshot(context.Background(), "sb-1", params)
	require.Nil(t, snapshot)
	var apiErr *APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, 408, apiErr.StatusCode)
	snapshot, err = c.CreateSnapshot(context.Background(), "sb-1", params)
	require.NoError(t, err)
	assert.Equal(t, "original-snapshot", snapshot.SnapshotID)
	assert.Equal(t, 2, calls)
}

func TestIsSnapshotRetryable(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "408", err: &APIError{StatusCode: http.StatusRequestTimeout}, want: true},
		{name: "502", err: &APIError{StatusCode: http.StatusBadGateway}, want: true},
		{name: "504", err: &APIError{StatusCode: http.StatusGatewayTimeout}, want: true},
		{name: "api_shutdown 503", err: &APIError{StatusCode: http.StatusServiceUnavailable, Code: "api_shutdown"}, want: true},
		{name: "other 503", err: &APIError{StatusCode: http.StatusServiceUnavailable, Code: "unavailable"}},
		{name: "503 without error code", err: &APIError{StatusCode: http.StatusServiceUnavailable}},
		{name: "500", err: &APIError{StatusCode: http.StatusInternalServerError}},
		{name: "400", err: &APIError{StatusCode: http.StatusBadRequest}},
		{name: "409", err: &APIError{StatusCode: http.StatusConflict}},
		{name: "network", err: errors.New("connection reset by peer"), want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, isSnapshotRetryable(tt.err))
		})
	}
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2015, time.October, 21, 7, 28, 0, 0, time.UTC)
	tests := []struct {
		name  string
		value string
		want  time.Duration
		ok    bool
	}{
		{name: "missing"},
		{name: "zero", value: "0", ok: true},
		{name: "seconds", value: "7", want: 7 * time.Second, ok: true},
		{name: "negative", value: "-1"},
		{name: "future HTTP date", value: now.Add(7 * time.Second).Format(http.TimeFormat), want: 7 * time.Second, ok: true},
		{name: "past HTTP date", value: now.Add(-time.Second).Format(http.TimeFormat), ok: true},
		{name: "invalid HTTP date", value: "invalid date"},
		{name: "overflow", value: strings.Repeat("9", 100), want: time.Duration(1<<63 - 1), ok: true},
		{name: "malformed overflow", value: strings.Repeat("9", 100) + "x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseRetryAfter(tt.value, now)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestRetryAfterFromAPIError(t *testing.T) {
	header := make(http.Header)
	header.Set("Retry-After", "12")
	err := newAPIError(&http.Response{StatusCode: http.StatusRequestTimeout, Header: header}, nil)
	delay, ok := apiRetryAfter(err)
	assert.True(t, ok)
	assert.Equal(t, 12*time.Second, delay)

	_, ok = apiRetryAfter(errors.New("connection reset"))
	assert.False(t, ok)
}

func TestSnapshotRetryAfterBounds(t *testing.T) {
	for _, tt := range []struct {
		name, retryAfter string
		backoff          time.Duration
		wantAPIError     bool
	}{
		{name: "honor server delay", retryAfter: "2"},
		{name: "zero preserves backoff", retryAfter: "0", backoff: 2 * time.Second},
		{name: "past date preserves backoff", retryAfter: "Wed, 21 Oct 2015 07:28:00 GMT", backoff: 2 * time.Second},
		{name: "shorter delay preserves backoff", retryAfter: "1", backoff: 2 * time.Second},
		{name: "far future date returns original error", retryAfter: time.Now().UTC().Add(time.Hour).Format(http.TimeFormat), wantAPIError: true},
		{name: "overflow returns original error", retryAfter: strings.Repeat("9", 100), wantAPIError: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var calls atomic.Int32
			mux := http.NewServeMux()
			mux.HandleFunc("POST /sandboxes/sb-1/snapshots", func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Retry-After", tt.retryAfter)
				w.WriteHeader(http.StatusRequestTimeout)
				_, _ = w.Write([]byte(`{"code":408,"error_code":"snapshot_in_progress","message":"retry"}`))
			})
			server := httptest.NewServer(mux)
			defer server.Close()
			retries := 1
			c, err := NewClient(&Config{
				Endpoint: server.URL, RetryMax: &retries, RetryBackoff: func(int) time.Duration { return tt.backoff },
			})
			require.NoError(t, err)
			ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
			defer cancel()
			_, err = c.CreateSnapshot(ctx, "sb-1", CreateSnapshotParams{IdempotencyKey: "snapshot-1"})
			if tt.wantAPIError {
				var apiErr *APIError
				require.ErrorAs(t, err, &apiErr)
				assert.Equal(t, "snapshot_in_progress", apiErr.Code)
			} else {
				require.ErrorIs(t, err, context.DeadlineExceeded)
			}
			assert.EqualValues(t, 1, calls.Load())
		})
	}
}
