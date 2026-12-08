package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/smart-mcp-proxy/mcpproxy-go/internal/config"
)

func TestCatalogRedactsOpaqueCredentials(t *testing.T) {
	proxy := createTestMCPProxyServer(t)
	const canary = "synthetic-catalog-canary-23972"
	srv := &config.ServerConfig{
		Name: "redaction-check", Protocol: "http", Enabled: false,
		URL:     "https://user:" + canary + "@example.test/" + canary + "?token=" + canary,
		Args:    []string{canary},
		Headers: map[string]string{"Authorization": "Bearer " + canary, "X-Custom": canary, "X-Ref": "${env:EXAMPLE}"},
		Env:     map[string]string{"CUSTOM": canary, "REF": "${env:EXAMPLE}"},
	}
	if err := proxy.storage.SaveUpstreamServer(srv); err != nil {
		t.Fatal("could not save synthetic fixture")
	}
	result, err := proxy.handleListUpstreams(context.Background())
	if err != nil || result == nil || result.IsError {
		t.Fatal("catalog request failed")
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal("could not serialize catalog result")
	}
	if strings.Contains(string(encoded), canary) || strings.Contains(string(encoded), "${env:EXAMPLE}") {
		t.Fatal("catalog result exposed fixture credentials")
	}
	for _, want := range []string{"redaction-check", "Authorization", "X-Custom", "secret reference", "connection_status"} {
		if !strings.Contains(string(encoded), want) {
			t.Fatal("catalog result lost required metadata")
		}
	}
	if srv.Headers["X-Custom"] != canary {
		t.Fatal("redaction changed the stored input")
	}
}

func TestPatchUpstreamRedactsResponseAndKeepsStoredValues(t *testing.T) {
	proxy := createTestMCPProxyServer(t)
	const oldValue = "synthetic-old-credential-859"
	const newValue = "synthetic-new-credential-741"
	err := proxy.storage.SaveUpstreamServer(&config.ServerConfig{
		Name: "patch-check", Protocol: "http", Enabled: false,
		Headers: map[string]string{"X-Custom": oldValue},
	})
	if err != nil {
		t.Fatal("could not save synthetic fixture")
	}
	request := mcp.CallToolRequest{}
	request.Params.Arguments = map[string]interface{}{
		"name": "patch-check", "headers_json": `{"X-Custom":"` + newValue + `"}`,
	}
	result, err := proxy.handlePatchUpstream(context.Background(), request)
	if err != nil || result == nil || result.IsError {
		t.Fatal("patch request failed")
	}
	encoded, err := json.Marshal(result)
	if err != nil || strings.Contains(string(encoded), oldValue) || strings.Contains(string(encoded), newValue) {
		t.Fatal("patch response exposed fixture credentials")
	}
	stored, err := proxy.storage.GetUpstreamServer("patch-check")
	if err != nil || stored.Headers["X-Custom"] != newValue {
		t.Fatal("patch did not preserve the requested configuration")
	}
}

func TestCatalogDiffDoesNotExposeCredentials(t *testing.T) {
	const canary = "synthetic-diff-canary-18263"
	changes := map[string]config.FieldChange{
		"headers": {Path: "headers", From: map[string]string{"X-Custom": canary}, To: canary},
		"oauth":   {Path: "oauth", From: canary, To: canary},
		"url":     {Path: "url", From: canary, To: canary},
		"enabled": {Path: "enabled", From: false, To: true},
	}
	output, err := json.Marshal(redactConfigDiff(changes))
	if err != nil || strings.Contains(string(output), canary) {
		t.Fatal("redacted diff exposed fixture credentials")
	}
	if !strings.Contains(string(output), `"to":true`) {
		t.Fatal("redacted diff lost safe change metadata")
	}
}
