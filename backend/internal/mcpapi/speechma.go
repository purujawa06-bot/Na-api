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
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// SpeechMa (speechma.com) flow, reverse-engineered from a HAR capture:
//  1. GET  /com.api/captcha/captcha.php?t=<unix-milli>
//     -> {success, img (data URI), token, expires (unix sec), audio}
//  2. POST /com.api/captcha/captcha.php {code, token}
//     -> {success, reason, message, pass}
//  3. POST /com.api/warm.php {tool:"tts", voice} (best effort cache warmer)
//  4. POST /com.api/studio-tts.php {text, voice, captcha_pass}
//     -> audio/mpeg bytes directly, OR a JSON async status:
//        {status:"queued", retry_after}               (busy; resubmit later)
//        {status:"processing", job_token, poll_interval}
//        {status:"file", file}                        (fetch via action:"file")
//     speechma_tts surfaces processing as job_id/job_status for manual
//     polling via speechma_poll:{action:"poll", job_token:job_id}.
//
// The browser capture carried a single "smgeo" cookie on every request; the
// tools accept an optional Cookie header and preserve cookies set by the
// origin inside one tts call. Tokens expire after about 10 minutes.

var speechmaBaseURL = "https://speechma.com"
var speechmaPublicBaseURL = ""

const speechmaDefaultVoice = "ai-id-id-documentary-m"
const speechmaUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36"

func setSpeechmaPublicBaseURL(base string) {
	speechmaPublicBaseURL = strings.TrimRight(strings.TrimSpace(base), "/")
}

func speechmaManualPollURL(jobID, cookie string) string {
	base := speechmaPublicBaseURL
	if base == "" {
		return ""
	}
	u := base + "/api/speechma/poll?job_id=" + url.QueryEscape(jobID)
	if strings.TrimSpace(cookie) != "" {
		u += "&cookie=" + url.QueryEscape(cookie)
	}
	return u
}

func speechmaManualPollMessage(jobID, cookie string) string {
	if strings.TrimSpace(jobID) == "" {
		return ""
	}
	msg := "Audio is not ready yet. Poll this job manually with speechma_poll, or use curl GET: " + speechmaManualPollCurl(jobID)
	u := speechmaManualPollURL(jobID, cookie)
	if u != "" {
		msg += " (full URL: " + u + ")"
	}
	return msg
}

func speechmaManualPollCurl(jobID string) string {
	base := speechmaPublicBaseURL
	if base == "" {
		base = "<NA_API_BASE_URL>"
	}
	return "curl -s '" + base + "/api/speechma/poll?job_id=" + url.QueryEscape(jobID) + "'"
}

type speechmaCaptchaInput struct {
	Cookie string `json:"cookie,omitempty" jsonschema:"Optional Cookie header to send, for example the cookie returned by a previous speechma_captcha call (default: none)"`
}

type speechmaTTSInput struct {
	Text         string `json:"text" jsonschema:"The text to read aloud"`
	Voice        string `json:"voice,omitempty" jsonschema:"SpeechMa voice id (default: ai-id-id-documentary-m)"`
	CaptchaCode  string `json:"captcha_code" jsonschema:"The code shown in the speechma_captcha image"`
	CaptchaToken string `json:"captcha_token" jsonschema:"The token returned by speechma_captcha"`
	Cookie       string `json:"cookie,omitempty" jsonschema:"Optional Cookie header returned by speechma_captcha (default: none)"`
}

type speechmaCaptchaResponse struct {
	Success bool   `json:"success"`
	Img     string `json:"img"`
	Token   string `json:"token"`
	Expires int64  `json:"expires"`
	Audio   string `json:"audio"`
}

type speechmaVerifyResponse struct {
	Success bool   `json:"success"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
	Pass    string `json:"pass"`
}

type speechmaCaptchaOutput struct {
	DownloadURL string `json:"download_url"`
	Token       string `json:"token"`
	Expires     int64  `json:"expires"`
	Cookie      string `json:"cookie"`
}

type speechmaTTSOutput struct {
	DownloadURL       string `json:"download_url,omitempty"`
	JobID             string `json:"job_id,omitempty"`
	JobStatus         string `json:"job_status,omitempty"`
	RetryAfterSeconds int    `json:"retry_after_seconds,omitempty"`
	ManualPollURL     string `json:"manual_poll_url,omitempty"`
	Message           string `json:"message,omitempty"`
	Voice             string `json:"voice"`
	MimeType          string `json:"mime_type,omitempty"`
	SizeBytes         int    `json:"size_bytes"`
	Status            int    `json:"status"`
	Cookie            string `json:"cookie"`
	TextRunes         int    `json:"text_runes"`
}

type speechmaPollInput struct {
	JobID    string `json:"job_id,omitempty" jsonschema:"The job_id returned by speechma_tts when job_status is processing"`
	JobToken string `json:"job_token,omitempty" jsonschema:"Alias for job_id (the upstream job_token)"`
	Cookie   string `json:"cookie,omitempty" jsonschema:"Optional Cookie header returned by speechma_tts (default: none)"`
}

type speechmaPollOutput struct {
	DownloadURL       string `json:"download_url,omitempty"`
	JobID             string `json:"job_id,omitempty"`
	JobStatus         string `json:"job_status,omitempty"`
	RetryAfterSeconds int    `json:"retry_after_seconds,omitempty"`
	ManualPollURL     string `json:"manual_poll_url,omitempty"`
	Message           string `json:"message,omitempty"`
	MimeType          string `json:"mime_type,omitempty"`
	SizeBytes         int    `json:"size_bytes"`
	Status            int    `json:"status"`
	Cookie            string `json:"cookie"`
}

func newSpeechmaClient(cookie string) (*http.Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("build cookie jar: %w", err)
	}
	base, err := url.Parse(speechmaBaseURL)
	if err == nil && strings.TrimSpace(cookie) != "" {
		var cookies []*http.Cookie
		for _, part := range strings.Split(cookie, ";") {
			name, value, ok := strings.Cut(strings.TrimSpace(part), "=")
			if !ok || strings.TrimSpace(name) == "" {
				continue
			}
			cookies = append(cookies, &http.Cookie{Name: strings.TrimSpace(name), Value: strings.TrimSpace(value)})
		}
		if len(cookies) > 0 {
			jar.SetCookies(base, cookies)
		}
	}
	return &http.Client{Timeout: 60 * time.Second, Jar: jar}, nil
}

func speechmaCookieHeader(client *http.Client) string {
	base, err := url.Parse(speechmaBaseURL)
	if err != nil || client.Jar == nil {
		return ""
	}
	cookies := client.Jar.Cookies(base)
	parts := make([]string, 0, len(cookies))
	for _, c := range cookies {
		parts = append(parts, c.Name+"="+c.Value)
	}
	return strings.Join(parts, "; ")
}

func newSpeechmaRequest(ctx context.Context, method, path string, jsonBody any) (*http.Request, error) {
	var body io.Reader
	if jsonBody != nil {
		raw, err := json.Marshal(jsonBody)
		if err != nil {
			return nil, fmt.Errorf("encode body: %w", err)
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, speechmaBaseURL+path, body)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", speechmaUserAgent)
	req.Header.Set("Accept-Language", "en-US")
	req.Header.Set("Referer", speechmaBaseURL+"/")
	if jsonBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

func readSpeechmaBody(resp *http.Response, maxBytes int64) ([]byte, bool, error) {
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, false, fmt.Errorf("read response: %w", err)
	}
	if int64(len(body)) > maxBytes {
		return body[:maxBytes], true, nil
	}
	return body, false, nil
}

// speechmaCaptcha issues a fresh captcha challenge, stores the image as
// self-hosted temp media, and returns its public URL with token and cookie.
func speechmaCaptcha(ctx context.Context, _ *mcp.CallToolRequest, input speechmaCaptchaInput) (*mcp.CallToolResult, speechmaCaptchaOutput, error) {
	client, err := newSpeechmaClient(input.Cookie)
	if err != nil {
		return nil, speechmaCaptchaOutput{}, err
	}

	path := fmt.Sprintf("/com.api/captcha/captcha.php?t=%d", time.Now().UnixMilli())
	req, err := newSpeechmaRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, speechmaCaptchaOutput{}, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, speechmaCaptchaOutput{}, fmt.Errorf("captcha request failed: %w", err)
	}
	defer resp.Body.Close()

	raw, _, err := readSpeechmaBody(resp, 1<<20)
	if err != nil {
		return nil, speechmaCaptchaOutput{}, err
	}
	var challenge speechmaCaptchaResponse
	if err := json.Unmarshal(raw, &challenge); err != nil {
		return nil, speechmaCaptchaOutput{}, fmt.Errorf("parse captcha response (status %d): %w", resp.StatusCode, err)
	}
	if !challenge.Success || challenge.Token == "" {
		return nil, speechmaCaptchaOutput{}, fmt.Errorf("captcha request failed (status %d): %s", resp.StatusCode, snippet(raw))
	}

	imgData, _, err := decodeSpeechmaImage(challenge.Img)
	if err != nil {
		return nil, speechmaCaptchaOutput{}, err
	}
	if len(imgData) == 0 {
		return nil, speechmaCaptchaOutput{}, fmt.Errorf("captcha response contained no image")
	}
	downloadURL, err := savePublicMedia(ctx, "captcha.png", imgData)
	if err != nil {
		return nil, speechmaCaptchaOutput{}, fmt.Errorf("store captcha image: %w", err)
	}

	return nil, speechmaCaptchaOutput{
		DownloadURL: downloadURL,
		Token:       challenge.Token,
		Expires:     challenge.Expires,
		Cookie:      speechmaCookieHeader(client),
	}, nil
}

func decodeSpeechmaImage(img string) ([]byte, string, error) {
	img = strings.TrimSpace(img)
	if img == "" {
		return nil, "", nil
	}
	mimeType := "image/png"
	encoded := img
	if strings.HasPrefix(img, "data:") {
		header, data, ok := strings.Cut(img, ",")
		if !ok {
			return nil, "", fmt.Errorf("decode captcha image: malformed data URI")
		}
		if mediaType, _, found := strings.Cut(header, ";"); found && len(mediaType) > len("data:") {
			mimeType = strings.TrimPrefix(mediaType, "data:")
		}
		encoded = data
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, "", fmt.Errorf("decode captcha image: %w", err)
	}
	return decoded, mimeType, nil
}

// speechmaTTS verifies the captcha, warms the voice cache (best effort),
// generates the speech audio, stores it as self-hosted temp media, and returns
// the public download URL as structured output.
func speechmaTTS(ctx context.Context, _ *mcp.CallToolRequest, input speechmaTTSInput) (*mcp.CallToolResult, speechmaTTSOutput, error) {
	text := strings.TrimSpace(input.Text)
	if text == "" {
		return nil, speechmaTTSOutput{}, fmt.Errorf("text is required")
	}
	code := strings.TrimSpace(input.CaptchaCode)
	if code == "" {
		return nil, speechmaTTSOutput{}, fmt.Errorf("captcha_code is required (get one from speechma_captcha)")
	}
	token := strings.TrimSpace(input.CaptchaToken)
	if token == "" {
		return nil, speechmaTTSOutput{}, fmt.Errorf("captcha_token is required (get one from speechma_captcha)")
	}
	voice := strings.TrimSpace(input.Voice)
	if voice == "" {
		voice = speechmaDefaultVoice
	}

	client, err := newSpeechmaClient(input.Cookie)
	if err != nil {
		return nil, speechmaTTSOutput{}, err
	}
	// The async "file" fetch can take longer than the default 60s client timeout.
	client.Timeout = 180 * time.Second

	// 1. Verify the captcha code.
	verifyReq, err := newSpeechmaRequest(ctx, http.MethodPost, "/com.api/captcha/captcha.php", map[string]any{
		"code":  code,
		"token": token,
	})
	if err != nil {
		return nil, speechmaTTSOutput{}, err
	}
	verifyResp, err := client.Do(verifyReq)
	if err != nil {
		return nil, speechmaTTSOutput{}, fmt.Errorf("captcha verify request failed: %w", err)
	}
	verifyRaw, _, err := readSpeechmaBody(verifyResp, 1<<20)
	verifyResp.Body.Close()
	if err != nil {
		return nil, speechmaTTSOutput{}, err
	}
	var verify speechmaVerifyResponse
	if err := json.Unmarshal(verifyRaw, &verify); err != nil {
		return nil, speechmaTTSOutput{}, fmt.Errorf("parse captcha verify response (status %d): %w", verifyResp.StatusCode, err)
	}
	if !verify.Success || verify.Pass == "" {
		return nil, speechmaTTSOutput{}, fmt.Errorf("captcha verify failed: %s %s", verify.Reason, verify.Message)
	}

	// 2. Warm the voice cache. Best effort only: in the capture the TTS call
	// succeeded even though warm returned false, so failures are ignored.
	if warmReq, err := newSpeechmaRequest(ctx, http.MethodPost, "/com.api/warm.php", map[string]any{
		"tool":  "tts",
		"voice": voice,
	}); err == nil {
		if warmResp, err := client.Do(warmReq); err == nil {
			_, _, _ = readSpeechmaBody(warmResp, 1<<20)
			warmResp.Body.Close()
		}
	}

	// 3. Generate the speech audio. Long/busy generations are async: the
	// endpoint then answers JSON {status:"processing", job_token} (or
	// {status:"queued"}) instead of audio bytes. Queued submissions are
	// resubmitted after a short wait (mirroring the web UI); a processing
	// job is returned to the caller as job_id for manual speechma_poll calls.
	payload := map[string]any{
		"text":         text,
		"voice":        voice,
		"captcha_pass": verify.Pass,
	}
	result, err := runSpeechmaGeneration(ctx, client, payload)
	if err != nil {
		return nil, speechmaTTSOutput{}, err
	}

	out := speechmaTTSOutput{
		JobID:             result.JobID,
		JobStatus:         result.JobStatus,
		RetryAfterSeconds: result.RetryAfterSeconds,
		Voice:             voice,
		Status:            result.HTTPStatus,
		Cookie:            speechmaCookieHeader(client),
		TextRunes:         len([]rune(text)),
	}
	if result.JobID != "" {
		out.ManualPollURL = speechmaManualPollURL(result.JobID, out.Cookie)
		out.Message = speechmaManualPollMessage(result.JobID, out.Cookie)
		return nil, out, nil
	}

	downloadURL, err := savePublicMedia(ctx, "speechma-tts.mp3", result.Audio)
	if err != nil {
		return nil, speechmaTTSOutput{}, fmt.Errorf("store generated audio: %w", err)
	}
	out.DownloadURL = downloadURL
	out.MimeType = result.MimeType
	out.SizeBytes = len(result.Audio)
	return nil, out, nil
}

const speechmaMaxAudioBytes = 10 << 20 // 10 MiB
const speechmaQueuedMaxWait = 170 * time.Second

// speechmaStatusResponse is the JSON shape studio-tts.php returns while a
// generation is queued/processing or ready to be fetched as a file.
type speechmaStatusResponse struct {
	Success      *bool   `json:"success"`
	Status       string  `json:"status"`
	JobToken     string  `json:"job_token"`
	JobIDAlt     string  `json:"job_id"`
	File         string  `json:"file"`
	Message      string  `json:"message"`
	RetryAfter   float64 `json:"retry_after"`
	PollInterval float64 `json:"poll_interval"`
}

func (s speechmaStatusResponse) jobToken() string {
	if strings.TrimSpace(s.JobToken) != "" {
		return s.JobToken
	}
	return strings.TrimSpace(s.JobIDAlt)
}

type speechmaGenerateResult struct {
	Audio             []byte
	MimeType          string
	HTTPStatus        int
	JobID             string
	JobStatus         string
	RetryAfterSeconds int
}

func speechmaRetryWait(afterSeconds float64, attempt int) time.Duration {
	base := afterSeconds
	if base < 3 {
		base = 3
	}
	factor := 1 + 0.25*float64(attempt)
	if factor > 2 {
		factor = 2
	}
	wait := time.Duration(base*factor) * time.Second
	if wait > 15*time.Second {
		wait = 15 * time.Second
	}
	return wait
}

func speechmaWait(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func ceilSpeechmaSeconds(v float64) int {
	if v <= 0 {
		return 0
	}
	n := int(v)
	if float64(n) < v {
		n++
	}
	return n
}

// postSpeechmaTTS posts a JSON payload to studio-tts.php and reads the whole
// response (audio bytes or a small JSON status document).
func postSpeechmaTTS(ctx context.Context, client *http.Client, payload map[string]any) (status int, contentType string, body []byte, truncated bool, err error) {
	req, err := newSpeechmaRequest(ctx, http.MethodPost, "/com.api/studio-tts.php", payload)
	if err != nil {
		return 0, "", nil, false, err
	}
	req.Header.Set("Accept", "application/json, audio/mpeg")
	resp, err := client.Do(req)
	if err != nil {
		return 0, "", nil, false, err
	}
	defer resp.Body.Close()
	body, truncated, err = readSpeechmaBody(resp, speechmaMaxAudioBytes)
	if err != nil {
		return resp.StatusCode, resp.Header.Get("Content-Type"), nil, false, err
	}
	return resp.StatusCode, resp.Header.Get("Content-Type"), body, truncated, nil
}

func speechmaJSONError(status int, contentType string, body []byte) error {
	var st speechmaStatusResponse
	if err := json.Unmarshal(body, &st); err == nil {
		if msg := strings.TrimSpace(st.Message); msg != "" {
			return fmt.Errorf("tts job failed (status %d): %s", status, msg)
		}
	}
	return fmt.Errorf("tts failed (status %d, content-type %q): %s", status, strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]), snippet(body))
}

func fetchSpeechmaFileAudio(ctx context.Context, client *http.Client, fileToken string) (*speechmaGenerateResult, error) {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		status, contentType, body, truncated, err := postSpeechmaTTS(ctx, client, map[string]any{
			"action": "file",
			"file":   fileToken,
		})
		if err != nil {
			lastErr = err
			if attempt == 0 {
				if waitErr := speechmaWait(ctx, 1500*time.Millisecond); waitErr != nil {
					return nil, waitErr
				}
				continue
			}
			return nil, fmt.Errorf("fetch generated audio file failed: %w", lastErr)
		}
		if truncated {
			return nil, fmt.Errorf("generated audio exceeds 10 MiB limit")
		}
		if strings.Contains(contentType, "application/json") {
			return nil, speechmaJSONError(status, contentType, body)
		}
		if status != http.StatusOK {
			return nil, fmt.Errorf("fetch generated audio file failed (status %d): %s", status, snippet(body))
		}
		mimeType := strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0])
		if mimeType == "" {
			mimeType = "audio/mpeg"
		}
		return &speechmaGenerateResult{Audio: body, MimeType: mimeType, HTTPStatus: status, JobStatus: "done"}, nil
	}
	return nil, fmt.Errorf("fetch generated audio file failed: %w", lastErr)
}

// runSpeechmaGeneration submits a TTS payload. It returns audio directly or
// as a fetched file, but a processing job is handed back to the caller
// (job_id) instead of being polled internally to completion. Queued
// submissions (busy line, no job yet) are resubmitted after retry_after,
// mirroring the web UI.
func runSpeechmaGeneration(ctx context.Context, client *http.Client, payload map[string]any) (*speechmaGenerateResult, error) {
	started := time.Now()
	for polls := 0; ; polls++ {
		status, contentType, body, truncated, err := postSpeechmaTTS(ctx, client, payload)
		if err != nil {
			return nil, fmt.Errorf("tts request failed: %w", err)
		}
		if truncated {
			return nil, fmt.Errorf("generated audio exceeds 10 MiB limit")
		}
		if !strings.Contains(contentType, "application/json") {
			if status != http.StatusOK {
				return nil, fmt.Errorf("tts failed (status %d, content-type %q): %s", status, strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]), snippet(body))
			}
			mimeType := strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0])
			if mimeType == "" {
				mimeType = "audio/mpeg"
			}
			return &speechmaGenerateResult{Audio: body, MimeType: mimeType, HTTPStatus: status, JobStatus: "done"}, nil
		}

		var st speechmaStatusResponse
		if err := json.Unmarshal(body, &st); err != nil {
			return nil, fmt.Errorf("parse tts response (status %d): %w", status, err)
		}
		if status != http.StatusOK || (st.Success != nil && !*st.Success) {
			return nil, speechmaJSONError(status, contentType, body)
		}
		switch strings.ToLower(strings.TrimSpace(st.Status)) {
		case "queued":
			if time.Since(started) > speechmaQueuedMaxWait {
				return nil, errors.New("speechma service is very busy (queued too long); please try again in a minute")
			}
			if err := speechmaWait(ctx, speechmaRetryWait(st.RetryAfter, polls)); err != nil {
				return nil, err
			}
			continue
		case "file":
			fileToken := strings.TrimSpace(st.File)
			if fileToken == "" {
				return nil, fmt.Errorf("tts returned status file without a file token: %s", snippet(body))
			}
			return fetchSpeechmaFileAudio(ctx, client, fileToken)
		case "processing", "":
			token := st.jobToken()
			if token == "" {
				return nil, fmt.Errorf("tts returned unexpected status %q without a job token: %s", st.Status, snippet(body))
			}
			retryAfter := ceilSpeechmaSeconds(st.PollInterval)
			if retryAfter == 0 {
				retryAfter = ceilSpeechmaSeconds(st.RetryAfter)
			}
			if retryAfter == 0 {
				retryAfter = 3
			}
			return &speechmaGenerateResult{HTTPStatus: status, JobID: token, JobStatus: "processing", RetryAfterSeconds: retryAfter}, nil
		default:
			if token := st.jobToken(); token != "" {
				retryAfter := ceilSpeechmaSeconds(st.PollInterval)
				if retryAfter == 0 {
					retryAfter = 3
				}
				return &speechmaGenerateResult{HTTPStatus: status, JobID: token, JobStatus: "processing", RetryAfterSeconds: retryAfter}, nil
			}
			return nil, fmt.Errorf("tts returned unexpected status %q: %s", st.Status, snippet(body))
		}
	}
}

// speechmaPoll checks one async TTS job by job_id. It performs a single poll
// (with brief retries on transient network/5xx hiccups); the caller/agent is
// responsible for calling it repeatedly until job_status is "done".
func speechmaPoll(ctx context.Context, _ *mcp.CallToolRequest, input speechmaPollInput) (*mcp.CallToolResult, speechmaPollOutput, error) {
	jobID := strings.TrimSpace(input.JobID)
	if jobID == "" {
		jobID = strings.TrimSpace(input.JobToken)
	}
	if jobID == "" {
		return nil, speechmaPollOutput{}, fmt.Errorf("job_id is required (get one from speechma_tts when job_status is processing)")
	}

	client, err := newSpeechmaClient(input.Cookie)
	if err != nil {
		return nil, speechmaPollOutput{}, err
	}
	client.Timeout = 180 * time.Second

	result, err := runSpeechmaPoll(ctx, client, jobID)
	if err != nil {
		return nil, speechmaPollOutput{}, err
	}

	out := speechmaPollOutput{
		JobID:             result.JobID,
		JobStatus:         result.JobStatus,
		RetryAfterSeconds: result.RetryAfterSeconds,
		Status:            result.HTTPStatus,
		Cookie:            speechmaCookieHeader(client),
	}
	if result.JobID != "" {
		out.ManualPollURL = speechmaManualPollURL(result.JobID, out.Cookie)
		out.Message = speechmaManualPollMessage(result.JobID, out.Cookie)
		return nil, out, nil
	}

	downloadURL, err := savePublicMedia(ctx, "speechma-tts.mp3", result.Audio)
	if err != nil {
		return nil, speechmaPollOutput{}, fmt.Errorf("store generated audio: %w", err)
	}
	out.DownloadURL = downloadURL
	out.MimeType = result.MimeType
	out.SizeBytes = len(result.Audio)
	return nil, out, nil
}

func runSpeechmaPoll(ctx context.Context, client *http.Client, jobID string) (*speechmaGenerateResult, error) {
	payload := map[string]any{"action": "poll", "job_token": jobID}
	var lastErr error
	for attempt := 0; ; attempt++ {
		status, contentType, body, truncated, err := postSpeechmaTTS(ctx, client, payload)
		if err != nil {
			lastErr = err
			if attempt >= 2 {
				return nil, fmt.Errorf("poll speechma job failed; the job is preserved, call speechma_poll again with the same job_id: %w", lastErr)
			}
			if waitErr := speechmaWait(ctx, time.Duration(attempt+1)*500*time.Millisecond); waitErr != nil {
				return nil, waitErr
			}
			continue
		}
		if truncated {
			return nil, fmt.Errorf("generated audio exceeds 10 MiB limit")
		}
		isJSON := strings.Contains(contentType, "application/json")
		retryable := !isJSON && (status >= 500 || status == http.StatusRequestTimeout || status == http.StatusTooManyRequests)
		if retryable && attempt < 2 {
			if waitErr := speechmaWait(ctx, time.Duration(attempt+1)*500*time.Millisecond); waitErr != nil {
				return nil, waitErr
			}
			continue
		}
		if !isJSON {
			if status != http.StatusOK {
				return nil, fmt.Errorf("poll speechma job failed (status %d): %s", status, snippet(body))
			}
			mimeType := strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0])
			if mimeType == "" {
				mimeType = "audio/mpeg"
			}
			return &speechmaGenerateResult{Audio: body, MimeType: mimeType, HTTPStatus: status, JobStatus: "done"}, nil
		}

		var st speechmaStatusResponse
		if err := json.Unmarshal(body, &st); err != nil {
			return nil, fmt.Errorf("parse poll response (status %d): %w", status, err)
		}
		if status != http.StatusOK || (st.Success != nil && !*st.Success) {
			return nil, speechmaJSONError(status, contentType, body)
		}
		switch strings.ToLower(strings.TrimSpace(st.Status)) {
		case "processing", "":
			token := st.jobToken()
			if token == "" {
				token = jobID
			}
			retryAfter := ceilSpeechmaSeconds(st.PollInterval)
			if retryAfter == 0 {
				retryAfter = ceilSpeechmaSeconds(st.RetryAfter)
			}
			if retryAfter == 0 {
				retryAfter = 3
			}
			return &speechmaGenerateResult{HTTPStatus: status, JobID: token, JobStatus: "processing", RetryAfterSeconds: retryAfter}, nil
		case "queued":
			retryAfter := ceilSpeechmaSeconds(st.RetryAfter)
			if retryAfter == 0 {
				retryAfter = ceilSpeechmaSeconds(st.PollInterval)
			}
			if retryAfter == 0 {
				retryAfter = 5
			}
			return &speechmaGenerateResult{HTTPStatus: status, JobID: jobID, JobStatus: "queued", RetryAfterSeconds: retryAfter}, nil
		case "file":
			fileToken := strings.TrimSpace(st.File)
			if fileToken == "" {
				return nil, fmt.Errorf("poll returned status file without a file token: %s", snippet(body))
			}
			return fetchSpeechmaFileAudio(ctx, client, fileToken)
		default:
			if token := st.jobToken(); token != "" {
				return &speechmaGenerateResult{HTTPStatus: status, JobID: token, JobStatus: "processing", RetryAfterSeconds: 3}, nil
			}
			return nil, fmt.Errorf("poll returned unexpected status %q: %s", st.Status, snippet(body))
		}
	}
}

// speechmaPollHTTP is a manual curl-friendly GET endpoint for polling an async
// SpeechMa TTS job. Example:
// GET /api/speechma/poll?job_id=<JOB_ID>
// It performs one poll per request and returns JSON in English.
func speechmaPollHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", http.MethodGet+", "+http.MethodHead)
		http.Error(w, "Method not allowed. Use GET.", http.StatusMethodNotAllowed)
		return
	}

	jobID := strings.TrimSpace(r.URL.Query().Get("job_id"))
	if jobID == "" {
		jobID = strings.TrimSpace(r.URL.Query().Get("job_token"))
	}
	cookie := strings.TrimSpace(r.URL.Query().Get("cookie"))

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")

	if jobID == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": false,
			"error":   "Missing required query parameter: job_id. Get it from speechma_tts when job_status is processing.",
			"usage":   "GET /api/speechma/poll?job_id=<JOB_ID>",
			"example": "curl -s 'https://<host>/api/speechma/poll?job_id=YOUR_JOB_ID'",
		})
		return
	}

	client, err := newSpeechmaClient(cookie)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": false,
			"error":   err.Error(),
			"job_id":  jobID,
		})
		return
	}
	client.Timeout = 180 * time.Second

	result, err := runSpeechmaPoll(r.Context(), client, jobID)
	if err != nil {
		// 424 (not 502): Koyeb edge replaces 5xx bodies with its own HTML page.
		w.WriteHeader(http.StatusFailedDependency)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": false,
			"error":   err.Error(),
			"job_id":  jobID,
			"message": "Poll failed. The job may still be valid; try the same request again.",
		})
		return
	}

	out := map[string]any{
		"success":    true,
		"job_id":     result.JobID,
		"job_status": result.JobStatus,
		"status":     result.HTTPStatus,
	}
	if result.JobID == "" {
		// done: store audio and return download_url
		downloadURL, err := savePublicMedia(r.Context(), "speechma-tts.mp3", result.Audio)
		if err != nil {
			// 424 (not 500): Koyeb edge replaces 5xx bodies with its own HTML page.
			w.WriteHeader(http.StatusFailedDependency)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": false,
				"error":   "Audio was generated but could not be stored: " + err.Error(),
				"job_id":  jobID,
			})
			return
		}
		out["job_status"] = "done"
		out["download_url"] = downloadURL
		out["mime_type"] = result.MimeType
		out["size_bytes"] = len(result.Audio)
		out["message"] = "Audio is ready. Download the MP3 from download_url. The file is temporary and auto-deleted after 10 minutes."
	} else {
		out["retry_after_seconds"] = result.RetryAfterSeconds
		manualURL := speechmaManualPollURL(result.JobID, speechmaCookieHeader(client))
		if manualURL == "" {
			scheme := "http"
			if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
				scheme = "https"
			}
			manualURL = scheme + "://" + r.Host + "/api/speechma/poll?job_id=" + url.QueryEscape(result.JobID)
		}
		out["manual_poll_url"] = manualURL
		out["message"] = fmt.Sprintf("Job is %s. Wait %d second(s), then poll again with the same job_id.", result.JobStatus, result.RetryAfterSeconds)
		out["next_poll_curl"] = "curl -s '" + manualURL + "'"
	}

	_ = json.NewEncoder(w).Encode(out)
}

func snippet(body []byte) string {
	s := strings.TrimSpace(string(body))
	if len(s) > 300 {
		s = s[:300] + "..."
	}
	return s
}
