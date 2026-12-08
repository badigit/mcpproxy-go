package server

import (
	"net/url"

	"github.com/smart-mcp-proxy/mcpproxy-go/internal/config"
	"github.com/smart-mcp-proxy/mcpproxy-go/internal/contracts"
	"github.com/smart-mcp-proxy/mcpproxy-go/internal/secret"
)

func redactDockerConfig(cfg *config.DockerIsolationConfig) *config.DockerIsolationConfig {
	if cfg == nil {
		return nil
	}
	copy := *cfg
	copy.ExtraArgs = redactCatalogArgs(cfg.ExtraArgs)
	return &copy
}

func catalogConnectionMessage(status, message string) string {
	if status == statusError || status == statusTimeout {
		return catalogError(message)
	}
	return message
}

func redactDiagnostics(diag *contracts.Diagnostics) *contracts.Diagnostics {
	if diag == nil {
		return nil
	}
	result := *diag
	result.UpstreamErrors = append([]contracts.UpstreamError(nil), diag.UpstreamErrors...)
	for i := range result.UpstreamErrors {
		result.UpstreamErrors[i].ErrorMessage = catalogError(result.UpstreamErrors[i].ErrorMessage)
	}
	result.OAuthRequired = append([]contracts.OAuthRequirement(nil), diag.OAuthRequired...)
	for i := range result.OAuthRequired {
		result.OAuthRequired[i].Message = catalogError(result.OAuthRequired[i].Message)
	}
	result.OAuthIssues = append([]contracts.OAuthIssue(nil), diag.OAuthIssues...)
	for i := range result.OAuthIssues {
		result.OAuthIssues[i].Error = catalogError(result.OAuthIssues[i].Error)
		result.OAuthIssues[i].Issue = catalogError(result.OAuthIssues[i].Issue)
		result.OAuthIssues[i].Resolution = catalogError(result.OAuthIssues[i].Resolution)
		result.OAuthIssues[i].DocumentationURL = redactCatalogURL(result.OAuthIssues[i].DocumentationURL)
	}
	result.RuntimeWarnings = redactCatalogArgs(diag.RuntimeWarnings)
	if diag.DockerStatus != nil {
		docker := *diag.DockerStatus
		docker.Error = catalogError(docker.Error)
		result.DockerStatus = &docker
	}
	return &result
}

func redactCatalogArgs(args []string) []string {
	if args == nil {
		return nil
	}
	result := make([]string, len(args))
	for i := range args {
		result[i] = "[redacted]"
	}
	return result
}

func redactCatalogURL(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "[redacted]"
	}
	return (&url.URL{Scheme: u.Scheme, Host: u.Host}).String() + "/[redacted]"
}

func catalogError(message string) string {
	if message == "" {
		return ""
	}
	return "Connection details withheld from MCP catalog"
}

func redactConnectionStatus(status map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{}, len(status))
	for _, key := range []string{"state", "connected", "connecting", "should_retry", "retry_count", "server_name", "last_retry_time"} {
		if value, ok := status[key]; ok {
			result[key] = value
		}
	}
	if _, ok := status["last_error"]; ok {
		result["last_error"] = "Connection details withheld from MCP catalog"
	}
	return result
}

// Catalog values are opaque: arbitrary header and environment names can carry credentials.
func redactCatalogValues(values map[string]string) map[string]string {
	if values == nil {
		return nil
	}
	result := make(map[string]string, len(values))
	for key, value := range values {
		result[key] = "[redacted]"
		if secret.IsSecretRef(value) {
			result[key] = "[secret reference]"
		}
	}
	return result
}

// Configuration diffs are exposed to MCP clients and logs. Only preserve values
// for fields whose types cannot carry arbitrary credentials.
func redactConfigDiff(changes map[string]config.FieldChange) map[string]config.FieldChange {
	result := make(map[string]config.FieldChange, len(changes))
	for key, change := range changes {
		switch key {
		case "enabled", "quarantined", "protocol":
		default:
			change.From = "[redacted]"
			change.To = "[redacted]"
		}
		result[key] = change
	}
	return result
}
