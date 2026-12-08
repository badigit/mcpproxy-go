package server

import (
	"net/url"

	"github.com/smart-mcp-proxy/mcpproxy-go/internal/config"
	"github.com/smart-mcp-proxy/mcpproxy-go/internal/secret"
)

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
