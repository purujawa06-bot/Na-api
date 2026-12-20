package mcpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

// DescribeImage.ai chat-with-image (reverse engineered from the web app):
// POST /api/describe-image-chat with a JSON body
// {image, isUrl, isBlobUrl, messages, userPrompt, language, stream:true}
// returns an OpenAI-style SSE stream of chat.completion.chunk objects.
// Images under 3 MiB are sent as base64 data URLs (isUrl=false); larger
// images are first uploaded through POST /api/upload-r2-client (presigned
// PUT) and sent as the resulting public URL (isUrl=true, isBlobUrl=true).
// No login or captcha is required for the free tier.
var describeImageBaseURL = "https://describeimage.ai"

const (
	describeImageChatTimeout   = 180 * time.Second
	describeImageDownloadLimit = 20 << 20 // 20 MiB, the site's max image size
	describeImageR2Threshold   = 3145728  // 3 MiB, mirrors the web app (FILE_SIZE_THRESHOLD)
	describeImageResponseLimit = 8 << 20
	describeImageUserAgent     = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	describeImageDefaultLang   = "en"
)

var describeImageHTTPClient = &http.Client{Timeout: describeImageChatTimeout}
var describeImageDownloadClient = &http.Client{Timeout: 60 * time.Second}

// describeImageUsage mirrors the token usage reported in the final SSE chunk.
type describeImageUsage struct {
	PromptTokens     int `json:"prompt_tokens,omitempty"`
	CompletionTokens int `json:"completion_tokens,omitempty"`
	TotalTokens      int `json:"total_tokens,omitempty"`
}

// upstreamMessage is the history shape the chat API expects:
// {type: "user"|"ai", content: string}.
type describeUpstreamMessage struct {
	Type    string `json:"type"`
	Content string `json:"content"`
}

type describeImageChatRequest struct {
	Image      string                    `json:"image"`
	IsURL      bool                      `json:"isUrl"`
	IsBlobURL  bool                      `json:"isBlobUrl"`
	Messages   []describeUpstreamMessage `json:"messages"`
	UserPrompt string                    `json:"userPrompt"`
	Language   string                    `json:"language"`
	Stream     bool                      `json:"stream"`
}

type describeImageChatError struct {
	Error           string `json:"error"`
	Message         string `json:"message,omitempty"`
	Limit           any    `json:"limit,omitempty"`
	IsAuthenticated bool   `json:"isAuthenticated,omitempty"`
}

func detectImageContentType(data []byte) string {
	switch {
	case len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		return "image/jpeg"
	case len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}):
		return "image/png"
	case len(data) >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a"):
		return "image/gif"
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "image/webp"
	case len(data) >= 2 && string(data[:2]) == "BM":
		return "image/bmp"
	case len(data) >= 12 && string(data[4:8]) == "ftyp":
		switch string(data[8:12]) {
		case "avif", "avis":
			return "image/avif"
		case "heic", "heix", "hevc", "hevx", "heim", "heis", "hevm", "hevs", "mif1", "mif2", "msf1":
			return "image/heic"
		}
	}
	return ""
}

func imageExtForContentType(ct string) string {
	switch strings.ToLower(strings.TrimSpace(ct)) {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "image/bmp":
		return ".bmp"
	case "image/avif":
		return ".avif"
	case "image/heic":
		return ".heic"
	case "image/heif":
		return ".heif"
	default:
		return ".jpg"
	}
}

// prepareDescribeImage resolves caller input (image_url or image_base64) into
// the upstream representation: a data URL for images under the R2 threshold,
// or an R2 public URL for larger ones (falling back to a data URL if the R2
// upload fails, mirroring the web app). kind is "data_url" or "r2_url".
func prepareDescribeImage(ctx context.Context, imageURL, imageBase64, declaredContentType string) (image string, isURL bool, isBlobURL bool, kind string, err error) {
	data, contentType, err := loadDescribeImageBytes(ctx, imageURL, imageBase64, declaredContentType)
	if err != nil {
		return "", false, false, "", err
	}

	if len(data) >= describeImageR2Threshold {
		if publicURL, r2Err := uploadDescribeImageToR2(ctx, data, contentType); r2Err == nil && strings.TrimSpace(publicURL) != "" {
			return publicURL, true, true, "r2_url", nil
		}
		// Fall through to a data URL, like the web app's fallback.
	}

	encoded := base64.StdEncoding.EncodeToString(data)
	return "data:" + contentType + ";base64," + encoded, false, false, "data_url", nil
}

func loadDescribeImageBytes(ctx context.Context, imageURL, imageBase64, declaredContentType string) (data []byte, contentType string, err error) {
	declaredContentType = strings.ToLower(strings.TrimSpace(declaredContentType))

	if b64 := strings.TrimSpace(imageBase64); b64 != "" {
		payload := b64
		mime := declaredContentType
		if strings.HasPrefix(strings.ToLower(payload), "data:") {
			comma := strings.Index(payload, ",")
			if comma < 0 {
				return nil, "", errors.New("image_base64: invalid data URL")
			}
			header := payload[len("data:"):comma]
			parts := strings.Split(header, ";")
			if len(parts) > 0 && strings.TrimSpace(parts[0]) != "" {
				mime = strings.ToLower(strings.TrimSpace(parts[0]))
			}
			payload = payload[comma+1:]
		}
		payload = strings.Join(strings.Fields(payload), "")
		decoded, decErr := decodeBase64(payload)
		if decErr != nil {
			return nil, "", fmt.Errorf("image_base64: invalid base64: %w", decErr)
		}
		if len(decoded) == 0 {
			return nil, "", errors.New("image_base64 is empty")
		}
		if len(decoded) > describeImageDownloadLimit {
			return nil, "", fmt.Errorf("image is too large: %d bytes (max %d)", len(decoded), describeImageDownloadLimit)
		}
		detected := detectImageContentType(decoded)
		if detected != "" {
			return decoded, detected, nil
		}
		if mime != "" && strings.HasPrefix(mime, "image/") {
			return decoded, mime, nil
		}
		return nil, "", errors.New("image_base64: unsupported image format (expected JPEG, PNG, GIF, WebP, BMP, AVIF, or HEIC data)")
	}

	rawURL := strings.TrimSpace(imageURL)
	if rawURL == "" {
		return nil, "", errors.New("image_url or image_base64 is required")
	}
	parsed, parseErr := url.Parse(rawURL)
	if parseErr != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, "", errors.New("image_url must be a valid http(s) URL")
	}

	req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if reqErr != nil {
		return nil, "", fmt.Errorf("build image request: %w", reqErr)
	}
	req.Header.Set("User-Agent", describeImageUserAgent)
	req.Header.Set("Accept", "image/avif,image/webp,image/png,image/jpeg,image/gif,image/*,*/*;q=0.8")

	resp, doErr := describeImageDownloadClient.Do(req)
	if doErr != nil {
		return nil, "", fmt.Errorf("download image: %w", doErr)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("download image failed: HTTP %d", resp.StatusCode)
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, describeImageDownloadLimit+1))
	if readErr != nil {
		return nil, "", fmt.Errorf("read image: %w", readErr)
	}
	if len(body) == 0 {
		return nil, "", errors.New("downloaded image is empty")
	}
	if len(body) > describeImageDownloadLimit {
		return nil, "", fmt.Errorf("image is too large: exceeds %d bytes", describeImageDownloadLimit)
	}
	detected := detectImageContentType(body)
	if detected != "" {
		return body, detected, nil
	}
	if ct := strings.ToLower(strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0])); strings.HasPrefix(ct, "image/") {
		return body, ct, nil
	}
	if declaredContentType != "" && strings.HasPrefix(declaredContentType, "image/") {
		return body, declaredContentType, nil
	}
	return nil, "", errors.New("downloaded content is not a supported image (JPEG, PNG, GIF, WebP, BMP, AVIF, or HEIC)")
}

func decodeBase64(s string) ([]byte, error) {
	if out, err := base64.StdEncoding.DecodeString(s); err == nil {
		return out, nil
	}
	if out, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(s, "=")); err == nil {
		return out, nil
	}
	return base64.URLEncoding.DecodeString(s)
}

type describeR2PresignRequest struct {
	FileName    string `json:"fileName"`
	ContentType string `json:"contentType"`
	FileSize    int    `json:"fileSize"`
}

type describeR2PresignResponse struct {
	UploadURL string `json:"uploadUrl"`
	Key       string `json:"key"`
	PublicURL string `json:"publicUrl"`
	Error     string `json:"error,omitempty"`
}

func uploadDescribeImageToR2(ctx context.Context, data []byte, contentType string) (string, error) {
	fileName := "image" + imageExtForContentType(contentType)
	presignBody, err := json.Marshal(describeR2PresignRequest{
		FileName:    fileName,
		ContentType: contentType,
		FileSize:    len(data),
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(describeImageBaseURL, "/")+"/api/upload-r2-client", bytes.NewReader(presignBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", describeImageUserAgent)
	req.Header.Set("Origin", describeImageBaseURL)
	req.Header.Set("Referer", strings.TrimRight(describeImageBaseURL, "/")+"/chat-with-image")

	resp, err := describeImageHTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("r2 presign failed: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var presign describeR2PresignResponse
	if err := json.Unmarshal(raw, &presign); err != nil {
		return "", fmt.Errorf("decode r2 presign response: %w", err)
	}
	if strings.TrimSpace(presign.UploadURL) == "" || strings.TrimSpace(presign.PublicURL) == "" {
		msg := strings.TrimSpace(presign.Error)
		if msg == "" {
			msg = "missing uploadUrl/publicUrl"
		}
		return "", errors.New("r2 presign: " + msg)
	}

	putReq, err := http.NewRequestWithContext(ctx, http.MethodPut, presign.UploadURL, bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	putReq.Header.Set("Content-Type", contentType)
	putReq.Header.Set("User-Agent", describeImageUserAgent)

	putResp, err := describeImageHTTPClient.Do(putReq)
	if err != nil {
		return "", err
	}
	defer putResp.Body.Close()
	if putResp.StatusCode < 200 || putResp.StatusCode >= 300 {
		return "", fmt.Errorf("r2 upload failed: HTTP %d", putResp.StatusCode)
	}
	return presign.PublicURL, nil
}

// normalizeDescribeMessages converts flexible caller history entries
// (role: user/assistant/ai/model, or type: user/ai) into upstream messages.
func normalizeDescribeMessages(in []describeImageMessageInput) []describeUpstreamMessage {
	out := make([]describeUpstreamMessage, 0, len(in))
	for _, m := range in {
		content := strings.TrimSpace(m.Content)
		if content == "" {
			continue
		}
		kind := strings.ToLower(strings.TrimSpace(m.Role))
		if kind == "" {
			kind = strings.ToLower(strings.TrimSpace(m.Type))
		}
		if kind == "assistant" || kind == "model" || kind == "ai" {
			kind = "ai"
		} else {
			kind = "user"
		}
		out = append(out, describeUpstreamMessage{Type: kind, Content: m.Content})
	}
	if out == nil {
		out = []describeUpstreamMessage{}
	}
	return out
}

type describeSSEChunk struct {
	Model   string `json:"model"`
	Error   any    `json:"error"`
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
}

type describeJSONResponse struct {
	Result string                  `json:"result"`
	Error  *describeImageChatError `json:"error"`
}

// askDescribeImageWithImage calls the upstream chat API and aggregates the
// streamed answer into a single string.
func askDescribeImageWithImage(ctx context.Context, image string, isURL bool, isBlobURL bool, messages []describeUpstreamMessage, userPrompt string, language string) (answer string, model string, usage *describeImageUsage, err error) {
	payload := describeImageChatRequest{
		Image:      image,
		IsURL:      isURL,
		IsBlobURL:  isBlobURL,
		Messages:   messages,
		UserPrompt: userPrompt,
		Language:   language,
		Stream:     true,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", "", nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(describeImageBaseURL, "/")+"/api/describe-image-chat", bytes.NewReader(body))
	if err != nil {
		return "", "", nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream, application/json")
	req.Header.Set("User-Agent", describeImageUserAgent)
	req.Header.Set("Origin", describeImageBaseURL)
	req.Header.Set("Referer", strings.TrimRight(describeImageBaseURL, "/")+"/chat-with-image")

	resp, err := describeImageHTTPClient.Do(req)
	if err != nil {
		return "", "", nil, fmt.Errorf("describeimage chat request failed: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, describeImageResponseLimit))
	if err != nil {
		return "", "", nil, fmt.Errorf("read describeimage response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", nil, describeUpstreamError(resp.StatusCode, raw)
	}

	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	trimmed := strings.TrimSpace(string(raw))

	if strings.Contains(contentType, "application/json") || (len(trimmed) > 0 && trimmed[0] == '{') {
		var jsonResp describeJSONResponse
		if jsonErr := json.Unmarshal(raw, &jsonResp); jsonErr == nil {
			if jsonResp.Error != nil && strings.TrimSpace(jsonResp.Error.Error) != "" {
				return "", "", nil, errors.New(describeErrorMessage(*jsonResp.Error))
			}
			ans := jsonResp.Result
			if strings.TrimSpace(ans) == "" {
				return "", "", nil, errors.New("describeimage returned an empty response")
			}
			return ans, "", nil, nil
		}
	}

	// SSE stream: aggregate choices[].delta.content across chunks.
	var sb strings.Builder
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		dataStr := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if dataStr == "" || dataStr == "[DONE]" {
			continue
		}
		var chunk describeSSEChunk
		if jsonErr := json.Unmarshal([]byte(dataStr), &chunk); jsonErr != nil {
			continue
		}
		if chunk.Error != nil {
			return "", "", nil, fmt.Errorf("describeimage stream error: %v", chunk.Error)
		}
		if model == "" && strings.TrimSpace(chunk.Model) != "" {
			model = chunk.Model
		}
		if chunk.Usage != nil && (chunk.Usage.TotalTokens > 0 || chunk.Usage.PromptTokens > 0 || chunk.Usage.CompletionTokens > 0) {
			usage = &describeImageUsage{
				PromptTokens:     chunk.Usage.PromptTokens,
				CompletionTokens: chunk.Usage.CompletionTokens,
				TotalTokens:      chunk.Usage.TotalTokens,
			}
		}
		for _, c := range chunk.Choices {
			sb.WriteString(c.Delta.Content)
		}
	}
	ans := sb.String()
	if strings.TrimSpace(ans) == "" {
		return "", "", nil, errors.New("describeimage returned an empty response")
	}
	return ans, model, usage, nil
}

func describeErrorMessage(e describeImageChatError) string {
	code := strings.TrimSpace(e.Error)
	switch code {
	case "FREE_USAGE_LIMIT_EXCEEDED":
		return fmt.Sprintf("FREE_USAGE_LIMIT_EXCEEDED: describeimage free usage limit exceeded (limit: %v)", e.Limit)
	case "":
		if strings.TrimSpace(e.Message) != "" {
			return e.Message
		}
		return "describeimage request failed"
	default:
		if strings.TrimSpace(e.Message) != "" {
			return code + ": " + e.Message
		}
		return code
	}
}

func describeUpstreamError(status int, raw []byte) error {
	var e describeImageChatError
	if err := json.Unmarshal(raw, &e); err == nil && (strings.TrimSpace(e.Error) != "" || strings.TrimSpace(e.Message) != "") {
		return fmt.Errorf("describeimage chat HTTP %d: %s", status, describeErrorMessage(e))
	}
	msg := strings.TrimSpace(string(raw))
	if len(msg) > 300 {
		msg = msg[:300]
	}
	if msg == "" {
		msg = http.StatusText(status)
	}
	return fmt.Errorf("describeimage chat HTTP %d: %s", status, msg)
}

func describeImageFileNameFromURL(rawURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Path == "" {
		return "image.jpg"
	}
	name := path.Base(parsed.Path)
	if name == "" || name == "." || name == "/" {
		return "image.jpg"
	}
	return name
}
