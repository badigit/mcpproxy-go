package server

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	mcptransport "github.com/mark3labs/mcp-go/client/transport"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/smart-mcp-proxy/mcpproxy-go/internal/config"
	"github.com/smart-mcp-proxy/mcpproxy-go/internal/contracts"
	"github.com/smart-mcp-proxy/mcpproxy-go/internal/registries"
	"github.com/smart-mcp-proxy/mcpproxy-go/internal/transport"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestRegistrySearchErrorDoesNotExposeEndpoint(t *testing.T) {
	const canary = "synthetic-registry-secret-782"
	previous := registries.ListRegistries()
	restore := &config.Config{Registries: make([]config.RegistryEntry, len(previous))}
	for i, r := range previous {
		restore.Registries[i] = config.RegistryEntry{ID: r.ID, Name: r.Name, Description: r.Description, URL: r.URL, ServersURL: r.ServersURL, Tags: r.Tags, Protocol: r.Protocol, Count: r.Count}
	}
	t.Cleanup(func() { registries.SetRegistriesFromConfig(restore) })
	registries.SetRegistriesFromConfig(&config.Config{Registries: []config.RegistryEntry{{ID: "synthetic", Name: "synthetic", ServersURL: "http://127.0.0.1:0/?token=" + canary}}})
	proxy := createTestMCPProxyServer(t)
	core, logs := observer.New(zap.DebugLevel)
	proxy.logger = zap.New(core)
	request := mcp.CallToolRequest{}
	request.Params.Arguments = map[string]interface{}{"registry": "synthetic"}
	result, err := proxy.handleSearchServers(context.Background(), request)
	if err != nil || result == nil || !result.IsError {
		t.Fatal("expected a registry search error")
	}
	encoded, err := json.Marshal(result)
	if err != nil || strings.Contains(string(encoded), canary) {
		t.Fatal("registry search result exposed the synthetic endpoint")
	}
	encoded, err = json.Marshal(logs.All())
	if err != nil || strings.Contains(string(encoded), canary) {
		t.Fatal("registry search logs exposed the synthetic endpoint")
	}
}

func TestCatalogRedactsOpaqueCredentials(t *testing.T) {
	proxy := createTestMCPProxyServer(t)
	const canary = "synthetic-catalog-canary-23972"
	proxy.config.DockerIsolation.ExtraArgs = []string{canary}
	srv := &config.ServerConfig{
		Name: "redaction-check", Protocol: "http", Command: "runner", Enabled: false,
		URL:       "https://user:" + canary + "@example.test/" + canary + "?token=" + canary,
		Args:      []string{canary},
		Headers:   map[string]string{"Authorization": "Bearer " + canary, "X-Custom": canary, "X-Ref": "${env:EXAMPLE}"},
		Env:       map[string]string{"CUSTOM": canary, "REF": "${env:EXAMPLE}"},
		Isolation: &config.IsolationConfig{ExtraArgs: []string{canary}},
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

func TestTransportErrorsAndConnectionStatusDoNotDiscloseCredentials(t *testing.T) {
	proxy := createTestMCPProxyServer(t)
	const canary = "synthetic-transport-secret-1963"
	httpErr := &transport.HTTPError{StatusCode: 401, Body: canary, URL: "https://u:" + canary + "@example.test/" + canary + "?key=" + canary, Method: canary}
	jsonErr := &transport.JSONRPCError{Code: -32001, Message: canary, Data: map[string]string{"detail": canary}, HTTPError: httpErr}
	for _, err := range []error{httpErr, jsonErr, errors.New("HTTP 502 " + canary), errors.New(canary)} {
		result := proxy.createDetailedErrorResponse(err, "example", "lookup")
		encoded, marshalErr := json.Marshal(result)
		if marshalErr != nil || strings.Contains(string(encoded), canary) || !result.IsError {
			t.Fatal("transport error exposed fixture credentials or lost error status")
		}
	}
	encodedHTTP, err := json.Marshal(proxy.createDetailedErrorResponse(httpErr, "example", "lookup"))
	if err != nil || !strings.Contains(string(encodedHTTP), "401") || !strings.Contains(string(encodedHTTP), "Authentication required") {
		t.Fatal("HTTP error lost its status code or safe troubleshooting advice")
	}
	encodedRPC, err := json.Marshal(proxy.createDetailedErrorResponse(jsonErr, "example", "lookup"))
	if err != nil || !strings.Contains(string(encodedRPC), "-32001") {
		t.Fatal("JSON-RPC error lost its error code")
	}
	encoded, err := json.Marshal(redactConnectionStatus(map[string]interface{}{"state": "error", "last_error": canary, "unexpected": canary}))
	if err != nil || strings.Contains(string(encoded), canary) || !strings.Contains(string(encoded), `"state":"error"`) {
		t.Fatal("connection status exposed fixture credentials or lost state")
	}
}

func TestDetailedErrorRealSDKForms(t *testing.T) {
	proxy := createTestMCPProxyServer(t)
	const canary = "synthetic-sdk-error-secret-589"
	cases := []struct {
		err  error
		want string
	}{
		{errors.New("request failed with status 502: " + canary), "502"},
		{mcptransport.ErrUnauthorized, "401"},
		{(&mcp.JSONRPCErrorDetails{Code: mcp.INVALID_PARAMS, Message: canary}).AsError(), "-32602"},
	}
	for _, tc := range cases {
		result := proxy.createDetailedErrorResponse(tc.err, "example", "lookup")
		encoded, err := json.Marshal(result)
		if err != nil || !result.IsError || strings.Contains(string(encoded), canary) || !strings.Contains(string(encoded), tc.want) {
			t.Fatal("SDK error leaked or lost classification")
		}
	}
}

func TestNestedCallRecordRedactsUpstreamError(t *testing.T) {
	const canary = "synthetic-nested-call-secret-877"
	caller := &upstreamToolCaller{}
	caller.recordToolCall("example", "lookup", time.Now(), time.Second, false, errors.New("request failed with status 502: "+canary))
	encoded, err := json.Marshal(caller.getToolCalls())
	if err != nil || strings.Contains(string(encoded), canary) || !strings.Contains(string(encoded), "502") {
		t.Fatal("nested call record leaked or lost status")
	}
}

func TestQuarantineCatalogDoesNotSerializeConfigSecrets(t *testing.T) {
	proxy := createTestMCPProxyServer(t)
	const canary = "synthetic-quarantine-credential-374"
	err := proxy.storage.SaveUpstreamServer(&config.ServerConfig{
		Name: "quarantined-test", Quarantined: true, URL: "https://example.test/" + canary,
		Headers: map[string]string{"X-Custom": canary}, Env: map[string]string{"VAR": canary},
	})
	if err != nil {
		t.Fatal("could not save synthetic fixture")
	}
	result, err := proxy.handleListQuarantinedUpstreams(context.Background())
	if err != nil || result == nil || result.IsError {
		t.Fatal("quarantine catalog request failed")
	}
	encoded, err := json.Marshal(result)
	if err != nil || strings.Contains(string(encoded), canary) {
		t.Fatal("quarantine catalog exposed fixture credentials")
	}
	if !strings.Contains(string(encoded), "quarantined-test") || !strings.Contains(string(encoded), "X-Custom") {
		t.Fatal("quarantine catalog lost required metadata")
	}
}

func TestDiagnosticsAndIsolationRedactErrorAndArguments(t *testing.T) {
	const canary = "synthetic-diagnostics-credential-486"
	diag := &contracts.Diagnostics{
		UpstreamErrors:  []contracts.UpstreamError{{ServerName: "example", ErrorMessage: canary}},
		OAuthRequired:   []contracts.OAuthRequirement{{ServerName: "example", Message: canary}},
		OAuthIssues:     []contracts.OAuthIssue{{ServerName: "example", Error: canary, Issue: canary, Resolution: canary}},
		RuntimeWarnings: []string{canary}, DockerStatus: &contracts.DockerStatus{Error: canary},
	}
	docker := &config.DockerIsolationConfig{ExtraArgs: []string{canary}}
	encoded, err := json.Marshal([]interface{}{redactDiagnostics(diag), redactDockerConfig(docker), catalogConnectionMessage(statusError, canary), redactCatalogArgs([]string{canary})})
	if err != nil || strings.Contains(string(encoded), canary) {
		t.Fatal("sanitized output exposed fixture credentials")
	}
	if diag.UpstreamErrors[0].ErrorMessage != canary || docker.ExtraArgs[0] != canary {
		t.Fatal("redaction mutated original diagnostics or config")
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
