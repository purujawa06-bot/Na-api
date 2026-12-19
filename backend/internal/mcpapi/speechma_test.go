package mcpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// 1x1 transparent PNG.
const testPNGBase64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8Xw8AAwMCAO+ip1sAAAAASUVORK5CYII="

func fakeSpeechmaServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/com.api/captcha/captcha.php":
			switch r.Method {
			case http.MethodGet:
				w.Header().Set("Set-Cookie", "smgeo=test-geo; Path=/")
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"success":true,"img":"data:image/png;base64,` + testPNGBase64 + `","token":"tok123","expires":1797652924,"audio":""}`))
			case http.MethodPost:
				var body map[string]any
				raw, _ := io.ReadAll(r.Body)
				_ = json.Unmarshal(raw, &body)
				if body["code"] == "12345" && body["token"] == "tok123" {
					_, _ = w.Write([]byte(`{"success":true,"reason":"success","message":"Verified","pass":"pass123"}`))
				} else {
					_, _ = w.Write([]byte(`{"success":false,"reason":"invalid","message":"Bad code","pass":""}`))
				}
			}
		case "/com.api/warm.php":
			_, _ = w.Write([]byte(`{"success":true,"warm":true}`))
		case "/com.api/studio-tts.php":
			var body map[string]any
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &body)
			if body["captcha_pass"] != "pass123" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"success":false,"message":"bad pass"}`))
				return
			}
			if body["voice"] != speechmaDefaultVoice {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"success":false,"message":"bad voice"}`))
				return
			}
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("ID3-fake-audio:" + body["text"].(string)))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func withSpeechmaBase(t *testing.T) *httptest.Server {
	t.Helper()
	server := fakeSpeechmaServer(t)
	t.Cleanup(server.Close)
	original := speechmaBaseURL
	speechmaBaseURL = server.URL
	t.Cleanup(func() { speechmaBaseURL = original })
	return server
}

func TestSpeechmaCaptcha(t *testing.T) {
	withSpeechmaBase(t)

	result, _, err := speechmaCaptcha(context.Background(), nil, speechmaCaptchaInput{})
	if err != nil {
		t.Fatalf("captcha: unexpected error: %v", err)
	}
	if len(result.Content) != 2 {
		t.Fatalf("captcha: got %d content blocks, want 2", len(result.Content))
	}
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("captcha: first block is %T, want *mcp.TextContent", result.Content[0])
	}
	var meta map[string]any
	if err := json.Unmarshal([]byte(text.Text), &meta); err != nil {
		t.Fatalf("captcha: metadata is not JSON: %v", err)
	}
	if meta["token"] != "tok123" {
		t.Errorf("captcha: token = %v, want tok123", meta["token"])
	}
	if meta["cookie"] != "smgeo=test-geo" {
		t.Errorf("captcha: cookie = %v, want smgeo=test-geo", meta["cookie"])
	}
	image, ok := result.Content[1].(*mcp.ImageContent)
	if !ok {
		t.Fatalf("captcha: second block is %T, want *mcp.ImageContent", result.Content[1])
	}
	if image.MIMEType != "image/png" || len(image.Data) == 0 {
		t.Errorf("captcha: image mime=%q bytes=%d", image.MIMEType, len(image.Data))
	}
}

func TestSpeechmaTTS(t *testing.T) {
	withSpeechmaBase(t)

	result, _, err := speechmaTTS(context.Background(), nil, speechmaTTSInput{
		Text:         "halo dunia",
		CaptchaCode:  "12345",
		CaptchaToken: "tok123",
		Cookie:       "smgeo=test-geo",
	})
	if err != nil {
		t.Fatalf("tts: unexpected error: %v", err)
	}
	if len(result.Content) != 2 {
		t.Fatalf("tts: got %d content blocks, want 2", len(result.Content))
	}
	audio, ok := result.Content[1].(*mcp.AudioContent)
	if !ok {
		t.Fatalf("tts: second block is %T, want *mcp.AudioContent", result.Content[1])
	}
	if audio.MIMEType != "audio/mpeg" || string(audio.Data) != "ID3-fake-audio:halo dunia" {
		t.Errorf("tts: mime=%q data=%q", audio.MIMEType, audio.Data)
	}

	_, _, err = speechmaTTS(context.Background(), nil, speechmaTTSInput{
		Text:         "halo",
		CaptchaCode:  "00000",
		CaptchaToken: "tok123",
	})
	if err == nil || !strings.Contains(err.Error(), "captcha verify failed") {
		t.Errorf("tts wrong code: err = %v, want captcha verify failed", err)
	}
}
