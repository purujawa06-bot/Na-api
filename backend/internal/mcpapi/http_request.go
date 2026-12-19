package mcpapi

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type httpRequestInput struct {
	URL     string            `json:"url" jsonschema:"The HTTP or HTTPS URL to request"`
	Method  string            `json:"method,omitempty" jsonschema:"HTTP method: GET, POST, PUT, PATCH, DELETE, HEAD, or OPTIONS (default: GET)"`
	Headers map[string]string `json:"headers,omitempty" jsonschema:"Request headers to set, as a JSON object of name/value strings (default: none)"`
	Body    string            `json:"body,omitempty" jsonschema:"Raw request body to send, for example JSON text (default: empty)"`
}

type httpRequestOutput struct {
	URL       string            `json:"url"`
	Method    string            `json:"method"`
	Status    int               `json:"status"`
	OK        bool              `json:"ok"`
	Headers   map[string]string `json:"headers"`
	Body      string            `json:"body"`
	Truncated bool              `json:"truncated"`
}

var httpRequestMethods = map[string]bool{
	http.MethodGet:     true,
	http.MethodPost:    true,
	http.MethodPut:     true,
	http.MethodPatch:   true,
	http.MethodDelete:  true,
	http.MethodHead:    true,
	http.MethodOptions: true,
}

// httpRequest sends a caller-configured HTTP request (method, headers, and
// body are all set by the calling agent) and returns the status, response
// headers, and body. HTTP error statuses are reported in the output rather
// than as a tool error so the caller can inspect them.
func httpRequest(ctx context.Context, _ *mcp.CallToolRequest, input httpRequestInput) (*mcp.CallToolResult, httpRequestOutput, error) {
	url := strings.TrimSpace(input.URL)
	if url == "" {
		return nil, httpRequestOutput{}, fmt.Errorf("url is required")
	}
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return nil, httpRequestOutput{}, fmt.Errorf("url must start with http:// or https://")
	}

	method := strings.ToUpper(strings.TrimSpace(input.Method))
	if method == "" {
		method = http.MethodGet
	}
	if !httpRequestMethods[method] {
		return nil, httpRequestOutput{}, fmt.Errorf("method must be one of: GET, POST, PUT, PATCH, DELETE, HEAD, OPTIONS")
	}

	var bodyReader io.Reader
	if input.Body != "" {
		bodyReader = strings.NewReader(input.Body)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
	if err != nil {
		return nil, httpRequestOutput{}, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", "PuruToolsMCP/1.0 (+https://github.com/purujawa06-bot/Na-api)")
	// Caller-set headers win over the defaults above (e.g. Authorization,
	// Content-Type, or a custom User-Agent).
	for name, value := range input.Headers {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		req.Header.Set(name, value)
	}

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, httpRequestOutput{}, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	const maxBytes = 1 << 20 // 1 MiB
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, httpRequestOutput{}, fmt.Errorf("read response: %w", err)
	}
	truncated := len(body) > maxBytes
	if truncated {
		body = body[:maxBytes]
	}

	headers := make(map[string]string, len(resp.Header))
	for name, values := range resp.Header {
		headers[name] = strings.Join(values, ", ")
	}

	finalURL := url
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}

	return nil, httpRequestOutput{
		URL:       finalURL,
		Method:    method,
		Status:    resp.StatusCode,
		OK:        resp.StatusCode >= 200 && resp.StatusCode < 300,
		Headers:   headers,
		Body:      string(body),
		Truncated: truncated,
	}, nil
}
