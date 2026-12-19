package mcpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// tmpfilesAPIBaseURL is a var so tests can point uploads at a fake server.
var tmpfilesAPIBaseURL = "https://tmpfiles.org"

const tmpfilesUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36"

var tmpfilesDirectLinkPattern = regexp.MustCompile(`(?:https://tmpfiles\.org)?(/dl/[^"'\s<]+)`)

// uploadToTmpfiles uploads data to tmpfiles.org and returns a direct
// download URL (the signed /dl/ link shown on the file landing page, so the
// URL serves the file bytes instead of an HTML interstitial). If the
// landing page cannot be parsed, a plain /dl/<id>/<name> URL is returned.
func uploadToTmpfiles(ctx context.Context, filename string, data []byte) (string, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return "", fmt.Errorf("build upload: %w", err)
	}
	if _, err := part.Write(data); err != nil {
		return "", fmt.Errorf("build upload: %w", err)
	}
	if err := writer.Close(); err != nil {
		return "", fmt.Errorf("build upload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tmpfilesAPIBaseURL+"/api/v1/upload", &buf)
	if err != nil {
		return "", fmt.Errorf("build upload request: %w", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("User-Agent", tmpfilesUserAgent)

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("upload to tmpfiles.org failed: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("read tmpfiles.org response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("upload to tmpfiles.org failed (status %d): %s", resp.StatusCode, snippet(raw))
	}

	var uploadResp struct {
		Status json.RawMessage `json:"status"`
		Data   struct {
			URL string `json:"url"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &uploadResp); err != nil {
		return "", fmt.Errorf("parse tmpfiles.org response: %w", err)
	}
	if !tmpfilesStatusOK(uploadResp.Status) || uploadResp.Data.URL == "" {
		return "", fmt.Errorf("upload to tmpfiles.org failed: %s", snippet(raw))
	}

	if direct, err := fetchTmpfilesDirectURL(ctx, client, uploadResp.Data.URL); err == nil && direct != "" {
		return direct, nil
	}
	return tmpfilesDirectFallback(uploadResp.Data.URL)
}

func tmpfilesStatusOK(raw json.RawMessage) bool {
	var status any
	if err := json.Unmarshal(raw, &status); err != nil {
		return false
	}
	switch v := status.(type) {
	case bool:
		return v
	case string:
		return strings.EqualFold(v, "success")
	default:
		return false
	}
}

func fetchTmpfilesDirectURL(ctx context.Context, client *http.Client, landingURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, landingURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", tmpfilesUserAgent)

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	match := tmpfilesDirectLinkPattern.FindStringSubmatch(string(raw))
	if match == nil {
		return "", fmt.Errorf("no direct download link on landing page")
	}
	link := strings.ReplaceAll(match[1], "&amp;", "&")
	if strings.HasPrefix(link, "http") {
		return link, nil
	}
	return tmpfilesAPIBaseURL + link, nil
}

func tmpfilesDirectFallback(landingURL string) (string, error) {
	parsed, err := url.Parse(landingURL)
	if err != nil || parsed.Host == "" {
		return "", fmt.Errorf("invalid tmpfiles.org url %q", landingURL)
	}
	segments := make([]string, 0)
	for _, segment := range strings.Split(parsed.Path, "/") {
		if segment != "" {
			segments = append(segments, segment)
		}
	}
	if len(segments) == 0 {
		return "", fmt.Errorf("invalid tmpfiles.org url %q", landingURL)
	}
	if segments[0] == "dl" {
		return landingURL, nil
	}
	direct := &url.URL{Scheme: parsed.Scheme, Host: parsed.Host, Path: "/dl/" + strings.Join(segments, "/")}
	return direct.String(), nil
}
