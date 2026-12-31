//go:build unit

package storage

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/qiniu/go-sdk/v7/auth"
	"github.com/qiniu/go-sdk/v7/client"
	"github.com/qiniu/go-sdk/v7/storagev2/resolver"
	"github.com/stretchr/testify/require"
)

type corsTransport func(*http.Request) (*http.Response, error)

func (f corsTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	defer req.Body.Close()
	return f(req)
}

func TestAddCorsRules(t *testing.T) {
	rules := []CorsRule{
		{AllowedOrigin: []string{"https://a.example", "https://b.example"}, AllowedMethod: []string{"GET", "POST"},
			AllowedHeader: []string{"*"}, ExposedHeader: []string{"X-Qn-Meta"}, MaxAge: 60},
		{AllowedOrigin: []string{"https://c.example"}, AllowedMethod: []string{"PUT"}},
	}
	var body []byte
	transport := corsTransport(func(req *http.Request) (*http.Response, error) {
		require.Equal(t, http.MethodPost, req.Method)
		require.Equal(t, "/corsRules/set/testbucket", req.URL.RequestURI())
		var err error
		body, err = io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"X-Reqid": {"test"}}, Body: io.NopCloser(strings.NewReader("{}")), Request: req}, nil
	})
	c := &client.Client{Client: &http.Client{Transport: transport}}
	manager := NewBucketManagerExWithOptions(auth.New("fake-ak", "fake-sk"), &Config{}, c, BucketManagerOptions{Resolver: resolver.NewEmptyResolver()})
	require.NoError(t, manager.AddCorsRules("testbucket", rules))
	require.JSONEq(t, `[
   {"allowed_origin":["https://a.example","https://b.example"],"allowed_method":["GET","POST"],
    "allowed_header":["*"],"exposed_header":["X-Qn-Meta"],"max_age":60},
   {"allowed_origin":["https://c.example"],"allowed_method":["PUT"]}
 ]`, string(body))
}
