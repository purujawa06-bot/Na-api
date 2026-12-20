package mcpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// minimal JPEG magic (SOI + APP0) followed by filler; enough for detection.
func fakeJPEG(size int) []byte {
	head := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00}
	if size <= len(head) {
		return append([]byte(nil), head[:size]...)
	}
	out := make([]byte, size)
	copy(out, head)
	return out
}

func TestDetectImageContentType(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want string
	}{
		{"jpeg", fakeJPEG(16), "image/jpeg"},
		{"png", append([]byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}, make([]byte, 8)...), "image/png"},
		{"gif", []byte("GIF89a...."), "image/gif"},
		{"webp", []byte("RIFF\x10\x00\x00\x00WEBPVP8 "), "image/webp"},
		{"bmp", []byte("BM\x00\x00\x00\x00"), "image/bmp"},
		{"avif", []byte("\x00\x00\x00\x20ftypavif\x00\x00\x00\x00"), "image/avif"},
		{"heic", []byte("\x00\x00\x00\x20ftypheic\x00\x00\x00\x00"), "image/heic"},
		{"unknown", []byte("hello world, not an image"), ""},
	}
	for _, tc := range cases {
		if got := detectImageContentType(tc.data); got != tc.want {
			t.Errorf("%s: detect = %q, want %q", tc.name, got, tc.want)
		}
	}
}

type capturedChat struct {
	body               describeImageChatRequest
	presignCalls       int
	presignContentType string
	presignFileSize    int
	putBytes           int
	putContentType     string
}

func fakeDescribeServer(t *testing.T, cap *capturedChat) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/api/upload-r2-client", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("presign method = %s, want POST", r.Method)
		}
		var in describeR2PresignRequest
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &in)
		cap.presignCalls++
		cap.presignContentType = in.ContentType
		cap.presignFileSize = in.FileSize
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"uploadUrl": srv.URL + "/put-object",
			"key":       "uploads/test.jpg",
			"publicUrl": "https://img.describeimage.ai/uploads/test.jpg",
		})
	})
	mux.HandleFunc("/put-object", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		cap.putBytes = len(body)
		cap.putContentType = r.Header.Get("Content-Type")
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/api/describe-image-chat", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &cap.body)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: {\"id\":\"chatcmpl-test\",\"object\":\"chat.completion.chunk\",\"model\":\"gemini-2.5-flash-lite\",\"choices\":[{\"delta\":{\"content\":\"\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"id\":\"chatcmpl-test\",\"object\":\"chat.completion.chunk\",\"model\":\"gemini-2.5-flash-lite\",\"choices\":[{\"delta\":{\"content\":\"A winding road.\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"id\":\"chatcmpl-test\",\"object\":\"chat.completion.chunk\",\"model\":\"gemini-2.5-flash-lite\",\"choices\":[],\"usage\":{\"prompt_tokens\":270,\"completion_tokens\":5,\"total_tokens\":275}}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	})
	mux.HandleFunc("/remote.jpg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(fakeJPEG(4096))
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func withFakeDescribe(t *testing.T, cap *capturedChat) string {
	t.Helper()
	srv := fakeDescribeServer(t, cap)
	oldBase := describeImageBaseURL
	oldChat, oldDownload := describeImageHTTPClient, describeImageDownloadClient
	describeImageBaseURL = srv.URL
	describeImageHTTPClient = &http.Client{Timeout: describeImageChatTimeout}
	describeImageDownloadClient = &http.Client{Timeout: 10_000_000_000}
	t.Cleanup(func() {
		describeImageBaseURL = oldBase
		describeImageHTTPClient = oldChat
		describeImageDownloadClient = oldDownload
	})
	return srv.URL
}

func TestDescribeImageAskSmallBase64(t *testing.T) {
	cap := &capturedChat{}
	withFakeDescribe(t, cap)

	dataURL := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(fakeJPEG(2048))
	out, err := func() (describeImageAskOutput, error) {
		_, out, err := describeImageAskWithImage(context.Background(), nil, describeImageAskInput{
			Prompt:      "What is in this image?",
			ImageBase64: dataURL,
		})
		return out, err
	}()
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if out.Answer != "A winding road." {
		t.Fatalf("answer = %q, want %q", out.Answer, "A winding road.")
	}
	if out.Model != "gemini-2.5-flash-lite" {
		t.Fatalf("model = %q", out.Model)
	}
	if out.ImageKind != "data_url" || out.Language != "en" {
		t.Fatalf("kind/lang = %q/%q", out.ImageKind, out.Language)
	}
	if out.Usage == nil || out.Usage.TotalTokens != 275 {
		t.Fatalf("usage = %+v", out.Usage)
	}
	if cap.presignCalls != 0 {
		t.Fatalf("small image should not use R2, presign calls = %d", cap.presignCalls)
	}
	if cap.body.IsURL || cap.body.IsBlobURL {
		t.Fatalf("small image upstream flags isUrl=%v isBlobUrl=%v, want false/false", cap.body.IsURL, cap.body.IsBlobURL)
	}
	if !strings.HasPrefix(cap.body.Image, "data:image/jpeg;base64,") {
		t.Fatalf("upstream image prefix = %.40q", cap.body.Image)
	}
	if len(cap.body.Messages) != 0 {
		t.Fatalf("messages = %+v, want empty", cap.body.Messages)
	}
}

func TestDescribeImageAskRemoteURLAndMessages(t *testing.T) {
	cap := &capturedChat{}
	base := withFakeDescribe(t, cap)

	_, out, err := describeImageAskWithImage(context.Background(), nil, describeImageAskInput{
		Prompt:   "What color is the road?",
		ImageURL: base + "/remote.jpg",
		Language: "id",
		Messages: []describeImageMessageInput{
			{Role: "user", Content: "What is in this image?"},
			{Role: "assistant", Content: "A winding road."},
		},
	})
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if out.Language != "id" {
		t.Fatalf("language = %q", out.Language)
	}
	if len(cap.body.Messages) != 2 || cap.body.Messages[0].Type != "user" || cap.body.Messages[1].Type != "ai" {
		t.Fatalf("upstream messages = %+v, want user+ai normalized", cap.body.Messages)
	}
	if cap.body.Language != "id" || cap.body.UserPrompt != "What color is the road?" {
		t.Fatalf("upstream language/prompt = %q/%q", cap.body.Language, cap.body.UserPrompt)
	}
	if !cap.body.Stream {
		t.Fatal("upstream stream = false, want true")
	}
}

func TestDescribeImageAskLargeUsesR2(t *testing.T) {
	cap := &capturedChat{}
	withFakeDescribe(t, cap)

	big := fakeJPEG(describeImageR2Threshold + 1024)
	dataURL := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(big)
	_, out, err := describeImageAskWithImage(context.Background(), nil, describeImageAskInput{
		Prompt:      "Describe it",
		ImageBase64: dataURL,
	})
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if out.ImageKind != "r2_url" {
		t.Fatalf("image_kind = %q, want r2_url", out.ImageKind)
	}
	if cap.presignCalls != 1 || cap.presignContentType != "image/jpeg" || cap.presignFileSize != len(big) {
		t.Fatalf("presign = calls %d ct %q size %d, want 1/image/jpeg/%d", cap.presignCalls, cap.presignContentType, cap.presignFileSize, len(big))
	}
	if cap.putBytes != len(big) || cap.putContentType != "image/jpeg" {
		t.Fatalf("put = %d bytes ct %q", cap.putBytes, cap.putContentType)
	}
	if cap.body.Image != "https://img.describeimage.ai/uploads/test.jpg" || !cap.body.IsURL || !cap.body.IsBlobURL {
		t.Fatalf("upstream image/flags = %q/%v/%v", cap.body.Image, cap.body.IsURL, cap.body.IsBlobURL)
	}
}

func TestDescribeImageAskValidationAndErrors(t *testing.T) {
	cap := &capturedChat{}
	withFakeDescribe(t, cap)

	if _, _, err := describeImageAskWithImage(context.Background(), nil, describeImageAskInput{Prompt: "hi"}); err == nil {
		t.Fatal("missing image should error")
	}
	if _, _, err := describeImageAskWithImage(context.Background(), nil, describeImageAskInput{ImageBase64: "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(fakeJPEG(64))}); err == nil {
		t.Fatal("missing prompt should error")
	}
	if _, _, err := describeImageAskWithImage(context.Background(), nil, describeImageAskInput{Prompt: "hi", ImageBase64: "!!!not-base64!!!"}); err == nil {
		t.Fatal("invalid base64 should error")
	}
	if _, _, err := describeImageAskWithImage(context.Background(), nil, describeImageAskInput{Prompt: "hi", ImageBase64: base64.StdEncoding.EncodeToString([]byte("not an image at all"))}); err == nil {
		t.Fatal("unsupported image bytes should error")
	}
}

func TestDescribeUpstreamErrorMapping(t *testing.T) {
	err := describeUpstreamError(429, []byte(`{"error":"FREE_USAGE_LIMIT_EXCEEDED","limit":5,"isAuthenticated":false}`))
	if err == nil || !strings.Contains(err.Error(), "FREE_USAGE_LIMIT_EXCEEDED") {
		t.Fatalf("err = %v", err)
	}
	err = describeUpstreamError(400, []byte(`{"error":"INVALID_IMAGE_URL"}`))
	if err == nil || !strings.Contains(err.Error(), "INVALID_IMAGE_URL") {
		t.Fatalf("err = %v", err)
	}
}
