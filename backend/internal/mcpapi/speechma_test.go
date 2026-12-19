package mcpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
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

type capturedUpload struct {
	filename string
	data     []byte
}

// fakeTmpfilesServer mimics tmpfiles.org: multipart upload returns a landing
// URL, and the landing page links to a signed direct-download URL.
func fakeTmpfilesServer(t *testing.T, captured *capturedUpload) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/upload":
			file, header, err := r.FormFile("file")
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"status":"error"}`))
				return
			}
			defer file.Close()
			data, _ := io.ReadAll(file)
			*captured = capturedUpload{filename: header.Filename, data: data}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"success","data":{"url":"http://` + r.Host + `/abc123/` + header.Filename + `"}}`))
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/abc123/"):
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<a href="/dl/999/signed` + r.URL.Path + `">Download</a>`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func withFakeSpeechmaAndTmpfiles(t *testing.T, captured *capturedUpload) (speechmaURL, tmpfilesURL string) {
	t.Helper()

	speechma := fakeSpeechmaServer(t)
	t.Cleanup(speechma.Close)
	originalSpeechma := speechmaBaseURL
	speechmaBaseURL = speechma.URL
	t.Cleanup(func() { speechmaBaseURL = originalSpeechma })

	tmpfiles := fakeTmpfilesServer(t, captured)
	t.Cleanup(tmpfiles.Close)
	originalTmpfiles := tmpfilesAPIBaseURL
	tmpfilesAPIBaseURL = tmpfiles.URL
	t.Cleanup(func() { tmpfilesAPIBaseURL = originalTmpfiles })

	return speechma.URL, tmpfiles.URL
}

func TestSpeechmaCaptcha(t *testing.T) {
	var captured capturedUpload
	_, tmpfilesURL := withFakeSpeechmaAndTmpfiles(t, &captured)

	_, out, err := speechmaCaptcha(context.Background(), nil, speechmaCaptchaInput{})
	if err != nil {
		t.Fatalf("captcha: unexpected error: %v", err)
	}
	wantURL := tmpfilesURL + "/dl/999/signed/abc123/captcha.png"
	if out.DownloadURL != wantURL {
		t.Errorf("captcha: download_url = %q, want %q", out.DownloadURL, wantURL)
	}
	if out.Token != "tok123" || out.Expires != 1797652924 || out.Cookie != "smgeo=test-geo" {
		t.Errorf("captcha: unexpected output: %+v", out)
	}
	if captured.filename != "captcha.png" || len(captured.data) == 0 {
		t.Errorf("captcha: uploaded file = %q (%d bytes), want captcha.png with PNG bytes", captured.filename, len(captured.data))
	}
}

func TestSpeechmaTTS(t *testing.T) {
	var captured capturedUpload
	_, tmpfilesURL := withFakeSpeechmaAndTmpfiles(t, &captured)

	_, out, err := speechmaTTS(context.Background(), nil, speechmaTTSInput{
		Text:         "halo dunia",
		CaptchaCode:  "12345",
		CaptchaToken: "tok123",
		Cookie:       "smgeo=test-geo",
	})
	if err != nil {
		t.Fatalf("tts: unexpected error: %v", err)
	}
	wantURL := tmpfilesURL + "/dl/999/signed/abc123/speechma-tts.mp3"
	if out.DownloadURL != wantURL {
		t.Errorf("tts: download_url = %q, want %q", out.DownloadURL, wantURL)
	}
	if out.Voice != speechmaDefaultVoice || out.MimeType != "audio/mpeg" || out.Status != http.StatusOK {
		t.Errorf("tts: unexpected output: %+v", out)
	}
	if string(captured.data) != "ID3-fake-audio:halo dunia" || out.SizeBytes != len(captured.data) {
		t.Errorf("tts: uploaded = %q, size_bytes = %d", captured.data, out.SizeBytes)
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
