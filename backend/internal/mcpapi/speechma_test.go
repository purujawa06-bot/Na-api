package mcpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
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

func withFakeSpeechmaAndMedia(t *testing.T) (speechmaURL, mediaBase, dir string) {
	t.Helper()

	speechma := fakeSpeechmaServer(t)
	t.Cleanup(speechma.Close)
	originalSpeechma := speechmaBaseURL
	speechmaBaseURL = speechma.URL
	t.Cleanup(func() { speechmaBaseURL = originalSpeechma })

	dir = t.TempDir()
	mediaBase = "https://test.local"
	setMediaStore(dir, mediaBase)
	t.Cleanup(func() { setMediaStore("", "") })
	return speechma.URL, mediaBase, dir
}

func readSingleMediaFile(t *testing.T, dir, ext string) (name string, data []byte) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("readdir media: %v", err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ext) {
			b, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				t.Fatalf("read media file: %v", err)
			}
			return e.Name(), b
		}
	}
	t.Fatalf("no *%s file found in %s", ext, dir)
	return "", nil
}

func TestSpeechmaCaptcha(t *testing.T) {
	_, mediaBase, dir := withFakeSpeechmaAndMedia(t)

	_, out, err := speechmaCaptcha(context.Background(), nil, speechmaCaptchaInput{})
	if err != nil {
		t.Fatalf("captcha: unexpected error: %v", err)
	}
	if !strings.HasPrefix(out.DownloadURL, mediaBase+mediaRoutePrefix) || !strings.HasSuffix(out.DownloadURL, ".png") {
		t.Fatalf("captcha: download_url = %q, want prefix %q and .png suffix", out.DownloadURL, mediaBase+mediaRoutePrefix)
	}
	if out.Token != "tok123" || out.Expires != 1797652924 || out.Cookie != "smgeo=test-geo" {
		t.Errorf("captcha: unexpected output: %+v", out)
	}
	name, data := readSingleMediaFile(t, dir, ".png")
	if !strings.HasSuffix(name, ".png") || len(data) == 0 {
		t.Fatalf("captcha: stored file = %q (%d bytes)", name, len(data))
	}
}

func TestSpeechmaTTS(t *testing.T) {
	_, mediaBase, dir := withFakeSpeechmaAndMedia(t)

	_, out, err := speechmaTTS(context.Background(), nil, speechmaTTSInput{
		Text:         "halo dunia",
		CaptchaCode:  "12345",
		CaptchaToken: "tok123",
		Cookie:       "smgeo=test-geo",
	})
	if err != nil {
		t.Fatalf("tts: unexpected error: %v", err)
	}
	if !strings.HasPrefix(out.DownloadURL, mediaBase+mediaRoutePrefix) || !strings.HasSuffix(out.DownloadURL, ".mp3") {
		t.Fatalf("tts: download_url = %q, want self-hosted .mp3 URL", out.DownloadURL)
	}
	if out.Voice != speechmaDefaultVoice || out.MimeType != "audio/mpeg" || out.Status != http.StatusOK {
		t.Errorf("tts: unexpected output: %+v", out)
	}
	_, data := readSingleMediaFile(t, dir, ".mp3")
	if string(data) != "ID3-fake-audio:halo dunia" || out.SizeBytes != len(data) {
		t.Errorf("tts: stored = %q, size_bytes = %d", data, out.SizeBytes)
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
