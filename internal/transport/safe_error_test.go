package transport

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	mcptransport "github.com/mark3labs/mcp-go/client/transport"
	"github.com/mark3labs/mcp-go/mcp"
)

func TestSafeUpstreamErrorRealSDKForms(t *testing.T) {
	const canary = "synthetic-safe-error-canary-235"
	cases := []struct {
		name   string
		err    error
		status int
		rpc    int
	}{
		{"http502", fmt.Errorf("CallTool failed: request failed with status 502: %s", canary), 502, 0},
		{"http429", fmt.Errorf("request failed with status 429: %s", canary), 429, 0},
		{"unauthorized", fmt.Errorf("CallTool failed: %w", mcptransport.ErrUnauthorized), 401, 0},
		{"rpc-invalid", fmt.Errorf("call failed: %w", (&mcp.JSONRPCErrorDetails{Code: mcp.INVALID_PARAMS, Message: canary}).AsError()), 0, mcp.INVALID_PARAMS},
		{"unknown", errors.New(canary), 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ClassifyUpstreamError(tc.err)
			if got.HTTPStatus != tc.status || (tc.rpc != 0 && (got.RPCCode == nil || *got.RPCCode != tc.rpc)) {
				t.Fatal("wrong error classification")
			}
			if strings.Contains(got.Message(), canary) || !strings.Contains(got.Message(), "verify its outcome") {
				t.Fatal("unsafe classification or missing write retry guidance")
			}
		})
	}
}

func TestSafeUpstreamErrorFromRealSDKTransport(t *testing.T) {
	const canary = "synthetic-http-transport-secret-801"
	for _, status := range []int{401, 502} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
				_, _ = w.Write([]byte(canary))
			}))
			defer server.Close()
			client, err := mcptransport.NewStreamableHTTP(server.URL)
			if err != nil {
				t.Fatal("could not create synthetic SDK transport")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_, err = client.SendRequest(ctx, mcptransport.JSONRPCRequest{Method: "tools/call"})
			if err == nil {
				t.Fatal("SDK transport unexpectedly succeeded")
			}
			got := ClassifyUpstreamError(err)
			if got.HTTPStatus != status || strings.Contains(got.Message(), canary) {
				t.Fatal("SDK error classification unsafe or incorrect")
			}
		})
	}
}
