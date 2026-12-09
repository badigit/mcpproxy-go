package transport

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"

	mcptransport "github.com/mark3labs/mcp-go/client/transport"
	"github.com/mark3labs/mcp-go/mcp"
)

// SafeUpstreamError is the public classification of an untrusted upstream error.
// It never contains the remote response, error text, URL, or credentials.
type SafeUpstreamError struct {
	HTTPStatus int
	RPCCode    *int
}

var upstreamStatusPattern = regexp.MustCompile(`(?:request failed with status |status code |HTTP )(\d{3})(?:\b|$)`)

func ClassifyUpstreamError(err error) SafeUpstreamError {
	var out SafeUpstreamError
	if err == nil {
		return out
	}
	var httpErr *HTTPError
	var rpcErr *JSONRPCError
	if errors.As(err, &rpcErr) {
		code := rpcErr.Code
		out.RPCCode = &code
		if rpcErr.HTTPError != nil {
			out.HTTPStatus = rpcErr.HTTPError.StatusCode
		}
	} else if errors.As(err, &httpErr) {
		out.HTTPStatus = httpErr.StatusCode
	} else {
		for _, entry := range []struct {
			sentinel error
			code     int
		}{
			{mcp.ErrParseError, mcp.PARSE_ERROR}, {mcp.ErrInvalidRequest, mcp.INVALID_REQUEST},
			{mcp.ErrMethodNotFound, mcp.METHOD_NOT_FOUND}, {mcp.ErrInvalidParams, mcp.INVALID_PARAMS},
			{mcp.ErrInternalError, mcp.INTERNAL_ERROR}, {mcp.ErrRequestInterrupted, mcp.REQUEST_INTERRUPTED},
			{mcp.ErrResourceNotFound, mcp.RESOURCE_NOT_FOUND},
		} {
			if errors.Is(err, entry.sentinel) {
				code := entry.code
				out.RPCCode = &code
				break
			}
		}
		if out.RPCCode == nil {
			matches := upstreamStatusPattern.FindStringSubmatch(err.Error())
			if len(matches) == 2 {
				out.HTTPStatus, _ = strconv.Atoi(matches[1])
			} else if errors.Is(err, mcptransport.ErrUnauthorized) {
				out.HTTPStatus = 401
			}
		}
	}
	if out.HTTPStatus < 100 || out.HTTPStatus > 599 {
		out.HTTPStatus = 0
	}
	return out
}

// Message is safe for MCP output, activity records, and logs.
func (e SafeUpstreamError) Message() string {
	message := "Upstream request failed; details withheld"
	if e.HTTPStatus != 0 {
		message += fmt.Sprintf(" (HTTP %d)", e.HTTPStatus)
	}
	if e.RPCCode != nil {
		message += fmt.Sprintf(" (JSON-RPC %d)", *e.RPCCode)
	}
	return message + ". Before retrying a write, verify its outcome or use an idempotency key."
}
