package mcpapi

import (
	"context"
	"encoding/json"
	"fmt"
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
	queuedSeen := 0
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

			// Async poll/file actions (speechma_poll).
			switch body["action"] {
			case "poll":
				w.Header().Set("Content-Type", "application/json")
				switch body["job_token"] {
				case "tok-done":
					w.Header().Set("Content-Type", "audio/mpeg")
					_, _ = w.Write([]byte("ID3-poll-done-audio"))
				case "tok-file":
					_, _ = w.Write([]byte(`{"success":true,"status":"file","file":"filetok1"}`))
				case "tok-queued":
					_, _ = w.Write([]byte(`{"success":true,"status":"queued","retry_after":4,"message":"busy"}`))
				case "tok-error":
					_, _ = w.Write([]byte(`{"success":false,"message":"job failed xyz"}`))
				default:
					token, _ := body["job_token"].(string)
					_, _ = w.Write([]byte(`{"success":true,"status":"processing","job_token":"` + token + `","poll_interval":2}`))
				}
				return
			case "file":
				if body["file"] != "filetok1" {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusBadRequest)
					_, _ = w.Write([]byte(`{"success":false,"message":"bad file token"}`))
					return
				}
				w.Header().Set("Content-Type", "audio/mpeg")
				_, _ = w.Write([]byte("ID3-file-audio"))
				return
			}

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
			text, _ := body["text"].(string)
			w.Header().Set("Content-Type", "application/json")
			if strings.Contains(text, "ASYNC-PROCESSING") {
				_, _ = w.Write([]byte(`{"success":true,"status":"processing","job_token":"tok-processing","poll_interval":2,"limit":540}`))
				return
			}
			if strings.Contains(text, "QUEUED-FIRST") {
				queuedSeen++
				if queuedSeen == 1 {
					_, _ = w.Write([]byte(`{"success":true,"status":"queued","retry_after":0,"message":"busy"}`))
					return
				}
				_, _ = w.Write([]byte(`{"success":true,"status":"processing","job_token":"tok-processing","poll_interval":2}`))
				return
			}
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("ID3-fake-audio:" + text))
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
	if out.JobStatus != "done" || out.JobID != "" {
		t.Errorf("tts sync: job_status=%q job_id=%q, want done with no job_id", out.JobStatus, out.JobID)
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

func TestSpeechmaTTSAsyncReturnsJobID(t *testing.T) {
	withFakeSpeechmaAndMedia(t)

	_, out, err := speechmaTTS(context.Background(), nil, speechmaTTSInput{
		Text:         "ASYNC-PROCESSING halo dunia yang panjang",
		CaptchaCode:  "12345",
		CaptchaToken: "tok123",
	})
	if err != nil {
		t.Fatalf("tts async: unexpected error: %v", err)
	}
	if out.DownloadURL != "" || out.JobID != "tok-processing" || out.JobStatus != "processing" {
		t.Fatalf("tts async: got download_url=%q job_id=%q job_status=%q, want empty download_url with processing job_id", out.DownloadURL, out.JobID, out.JobStatus)
	}
	if out.RetryAfterSeconds != 2 {
		t.Fatalf("tts async: retry_after_seconds=%d, want 2 (poll_interval)", out.RetryAfterSeconds)
	}
}

func TestSpeechmaTTSQueuedThenProcessing(t *testing.T) {
	withFakeSpeechmaAndMedia(t)

	_, out, err := speechmaTTS(context.Background(), nil, speechmaTTSInput{
		Text:         "QUEUED-FIRST halo dunia",
		CaptchaCode:  "12345",
		CaptchaToken: "tok123",
	})
	if err != nil {
		t.Fatalf("tts queued: unexpected error: %v", err)
	}
	if out.DownloadURL != "" || out.JobID != "tok-processing" || out.JobStatus != "processing" {
		t.Fatalf("tts queued->processing: got download_url=%q job_id=%q job_status=%q", out.DownloadURL, out.JobID, out.JobStatus)
	}
}

func TestSpeechmaPollStates(t *testing.T) {
	_, mediaBase, dir := withFakeSpeechmaAndMedia(t)

	// Still processing: same job_id handed back, no download_url.
	_, out, err := speechmaPoll(context.Background(), nil, speechmaPollInput{JobID: "tok-processing"})
	if err != nil {
		t.Fatalf("poll processing: %v", err)
	}
	if out.DownloadURL != "" || out.JobID != "tok-processing" || out.JobStatus != "processing" || out.RetryAfterSeconds != 2 {
		t.Fatalf("poll processing: %+v", out)
	}

	// Queued: job_id preserved for the next manual poll.
	_, out, err = speechmaPoll(context.Background(), nil, speechmaPollInput{JobID: "tok-queued"})
	if err != nil {
		t.Fatalf("poll queued: %v", err)
	}
	if out.JobID != "tok-queued" || out.JobStatus != "queued" || out.RetryAfterSeconds != 4 {
		t.Fatalf("poll queued: %+v", out)
	}

	// Direct audio on poll.
	_, out, err = speechmaPoll(context.Background(), nil, speechmaPollInput{JobID: "tok-done"})
	if err != nil {
		t.Fatalf("poll done: %v", err)
	}
	if out.JobStatus != "done" || !strings.HasPrefix(out.DownloadURL, mediaBase+mediaRoutePrefix) || !strings.HasSuffix(out.DownloadURL, ".mp3") {
		t.Fatalf("poll done: %+v", out)
	}
	_, data := readSingleMediaFile(t, dir, ".mp3")
	if string(data) != "ID3-poll-done-audio" {
		t.Fatalf("poll done stored audio = %q", data)
	}

	// File status on poll -> file fetch -> download_url (also via job_token alias).
	_, out, err = speechmaPoll(context.Background(), nil, speechmaPollInput{JobToken: "tok-file"})
	if err != nil {
		t.Fatalf("poll file: %v", err)
	}
	if out.JobStatus != "done" || !strings.HasSuffix(out.DownloadURL, ".mp3") {
		t.Fatalf("poll file: %+v", out)
	}

	// Terminal error surfaces the upstream message.
	_, _, err = speechmaPoll(context.Background(), nil, speechmaPollInput{JobID: "tok-error"})
	if err == nil || !strings.Contains(err.Error(), "job failed xyz") {
		t.Fatalf("poll error: err=%v, want job failed xyz", err)
	}

	// Missing job_id is a validation error.
	_, _, err = speechmaPoll(context.Background(), nil, speechmaPollInput{})
	if err == nil || !strings.Contains(err.Error(), "job_id is required") {
		t.Fatalf("poll missing job_id: err=%v", err)
	}
}

func TestSpeechmaPollHTTP(t *testing.T) {
	_, mediaBase, dir := withFakeSpeechmaAndMedia(t)
	_ = mediaBase
	setSpeechmaPublicBaseURL("https://api.example.test")
	t.Cleanup(func() { setSpeechmaPublicBaseURL("") })

	mux := http.NewServeMux()
	mux.HandleFunc("/api/speechma/poll", speechmaPollHTTP)

	// Missing job_id -> 400 JSON English error.
	req := httptest.NewRequest(http.MethodGet, "/api/speechma/poll", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing job_id status=%d body=%s", rec.Code, rec.Body.String())
	}
	var bad map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &bad); err != nil {
		t.Fatalf("decode bad response: %v", err)
	}
	if bad["success"] != false {
		t.Fatalf("missing job_id success=%v", bad["success"])
	}
	if !strings.Contains(fmt.Sprint(bad["error"]), "job_id") {
		t.Fatalf("missing job_id error=%v", bad["error"])
	}

	// Processing job -> 200 JSON with English message and manual poll info.
	req = httptest.NewRequest(http.MethodGet, "/api/speechma/poll?job_id=tok-processing", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("processing status=%d body=%s", rec.Code, rec.Body.String())
	}
	var proc map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &proc); err != nil {
		t.Fatalf("decode processing: %v", err)
	}
	if proc["success"] != true || proc["job_status"] != "processing" || proc["job_id"] != "tok-processing" {
		t.Fatalf("processing payload: %+v", proc)
	}
	msg := fmt.Sprint(proc["message"])
	if !strings.Contains(strings.ToLower(msg), "poll") || !strings.Contains(strings.ToLower(msg), "job") {
		t.Fatalf("processing message not English/helpful: %q", msg)
	}
	if !strings.Contains(fmt.Sprint(proc["next_poll_curl"]), "/api/speechma/poll?job_id=tok-processing") {
		t.Fatalf("processing next_poll_curl=%v", proc["next_poll_curl"])
	}

	// Done job (direct audio on poll) -> 200 JSON with download_url.
	req = httptest.NewRequest(http.MethodGet, "/api/speechma/poll?job_id=tok-done", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("done status=%d body=%s", rec.Code, rec.Body.String())
	}
	var done map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &done); err != nil {
		t.Fatalf("decode done: %v", err)
	}
	if done["success"] != true || done["job_status"] != "done" {
		t.Fatalf("done payload: %+v", done)
	}
	dl := fmt.Sprint(done["download_url"])
	if !strings.HasPrefix(dl, mediaBase+mediaRoutePrefix) || !strings.HasSuffix(dl, ".mp3") {
		t.Fatalf("done download_url=%q", dl)
	}
	if !strings.Contains(strings.ToLower(fmt.Sprint(done["message"])), "ready") {
		t.Fatalf("done message=%v", done["message"])
	}
	_, data := readSingleMediaFile(t, dir, ".mp3")
	if string(data) != "ID3-poll-done-audio" {
		t.Fatalf("stored audio=%q", string(data))
	}

	// job_token alias works too.
	req = httptest.NewRequest(http.MethodGet, "/api/speechma/poll?job_token=tok-processing", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("job_token alias status=%d body=%s", rec.Code, rec.Body.String())
	}
	var alias map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &alias)
	if alias["job_id"] != "tok-processing" {
		t.Fatalf("job_token alias payload: %+v", alias)
	}
}
