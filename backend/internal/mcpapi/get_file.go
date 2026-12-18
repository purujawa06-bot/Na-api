package mcpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	neturl "net/url"
	"path"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type getFileInput struct {
	URL string `json:"url" jsonschema:"The HTTP or HTTPS URL of the file to embed"`
}

// getFile downloads a file and embeds it as an MCP content block:
// ImageContent for images, AudioContent for audio, EmbeddedResource
// (blob) for everything else. No structured output is advertised:
// the result is content blocks only, plus a JSON text block carrying
// file metadata (url, name, mime_type, size_bytes).
func getFile(ctx context.Context, _ *mcp.CallToolRequest, input getFileInput) (*mcp.CallToolResult, any, error) {
	url := strings.TrimSpace(input.URL)
	if url == "" {
		return nil, nil, fmt.Errorf("url is required")
	}
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return nil, nil, fmt.Errorf("url must start with http:// or https://")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", "PuruToolsMCP/1.0 (+https://github.com/purujawa06-bot/Na-api)")
	req.Header.Set("Accept", "*/*")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("fetch failed: %w", err)
	}
	defer resp.Body.Close()

	const maxBytes = 5 << 20 // 5 MiB
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, nil, fmt.Errorf("read response: %w", err)
	}
	if len(body) > maxBytes {
		return nil, nil, fmt.Errorf("file too large: exceeds 5 MiB limit")
	}

	mimeType := ""
	if mediaType, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type")); err == nil {
		mimeType = mediaType
	}
	if mimeType == "" {
		mimeType = http.DetectContentType(body)
		if mediaType, _, err := mime.ParseMediaType(mimeType); err == nil {
			mimeType = mediaType
		}
	}

	name := "file"
	if parsed, err := neturl.Parse(url); err == nil {
		if base := path.Base(parsed.Path); base != "." && base != "/" && base != "" {
			name = base
		}
	}

	meta, _ := json.Marshal(map[string]any{
		"url":        url,
		"name":       name,
		"mime_type":  mimeType,
		"size_bytes": len(body),
	})

	var block mcp.Content
	switch {
	case strings.HasPrefix(mimeType, "image/"):
		block = &mcp.ImageContent{Data: body, MIMEType: mimeType}
	case strings.HasPrefix(mimeType, "audio/"):
		block = &mcp.AudioContent{Data: body, MIMEType: mimeType}
	default:
		block = &mcp.EmbeddedResource{Resource: &mcp.ResourceContents{
			URI:      url,
			MIMEType: mimeType,
			Blob:     body,
		}}
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: string(meta)},
			block,
		},
	}, nil, nil
}
