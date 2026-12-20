package mcpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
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
//     -> audio/mpeg bytes
//
// The browser capture carried a single "smgeo" cookie on every request; the
// tools accept an optional Cookie header and preserve cookies set by the
// origin inside one tts call. Tokens expire after about 10 minutes.

var speechmaBaseURL = "https://speechma.com"

const speechmaDefaultVoice = "ai-id-id-documentary-m"
const speechmaUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36"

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
	DownloadURL string `json:"download_url"`
	Voice       string `json:"voice"`
	MimeType    string `json:"mime_type"`
	SizeBytes   int    `json:"size_bytes"`
	Status      int    `json:"status"`
	Cookie      string `json:"cookie"`
	TextRunes   int    `json:"text_runes"`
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

	// 3. Generate the speech audio.
	ttsReq, err := newSpeechmaRequest(ctx, http.MethodPost, "/com.api/studio-tts.php", map[string]any{
		"text":         text,
		"voice":        voice,
		"captcha_pass": verify.Pass,
	})
	if err != nil {
		return nil, speechmaTTSOutput{}, err
	}
	ttsReq.Header.Set("Accept", "audio/mpeg")
	resp, err := client.Do(ttsReq)
	if err != nil {
		return nil, speechmaTTSOutput{}, fmt.Errorf("tts request failed: %w", err)
	}
	defer resp.Body.Close()

	const maxAudioBytes = 10 << 20 // 10 MiB
	audio, truncated, err := readSpeechmaBody(resp, maxAudioBytes)
	if err != nil {
		return nil, speechmaTTSOutput{}, err
	}
	mimeType := strings.TrimSpace(strings.SplitN(resp.Header.Get("Content-Type"), ";", 2)[0])
	isAudio := strings.HasPrefix(mimeType, "audio/") || mimeType == "application/octet-stream"
	if truncated {
		return nil, speechmaTTSOutput{}, fmt.Errorf("generated audio exceeds 10 MiB limit")
	}
	if !isAudio || resp.StatusCode != http.StatusOK {
		return nil, speechmaTTSOutput{}, fmt.Errorf("tts failed (status %d, content-type %q): %s", resp.StatusCode, mimeType, snippet(audio))
	}
	if mimeType == "" {
		mimeType = "audio/mpeg"
	}

	downloadURL, err := savePublicMedia(ctx, "speechma-tts.mp3", audio)
	if err != nil {
		return nil, speechmaTTSOutput{}, fmt.Errorf("store generated audio: %w", err)
	}

	return nil, speechmaTTSOutput{
		DownloadURL: downloadURL,
		Voice:       voice,
		MimeType:    mimeType,
		SizeBytes:   len(audio),
		Status:      resp.StatusCode,
		Cookie:      speechmaCookieHeader(client),
		TextRunes:   len([]rune(text)),
	}, nil
}

func snippet(body []byte) string {
	s := strings.TrimSpace(string(body))
	if len(s) > 300 {
		s = s[:300] + "..."
	}
	return s
}
