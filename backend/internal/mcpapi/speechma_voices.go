package mcpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// SpeechMa voice catalogs, reverse-engineered from the site's own loaders
// (tools.js fetches studio-voices.php and voices-v2.php; the /api/voices
// explorer page fetches voices-public.php):
//
//   - studio: /com.api/studio-voices.php  — free ai-* voices used by studio-tts.php
//   - hd:     /com.api/voices-v2.php      — voice-* voices with HD style lists
//   - api:    /api/v1/voices-public.php   — public API catalog (voice-* ids)
//   - dub:    /com.api/dub-voices.php     — dv* dubbing voices (not for studio TTS)
//
// The three TTS catalogs are disjoint today (982 + 304 + 1041 = 2,327, the
// advertised "2,300+ voices"); results are merged by id anyway.

type speechmaVoicesInput struct {
	Source   string `json:"source,omitempty" jsonschema:"Catalog to list: all (default), studio, hd, api, or dub"`
	Language string `json:"language,omitempty" jsonschema:"Only voices whose language contains this text, case-insensitive, for example Indonesian"`
	Gender   string `json:"gender,omitempty" jsonschema:"Only voices with this gender (Male or Female), case-insensitive"`
	Query    string `json:"query,omitempty" jsonschema:"Search text matched against voice id, name, alias, language, country, and style"`
	Limit    int    `json:"limit,omitempty" jsonschema:"Maximum number of voices to return; 0 returns all matches (default: 0)"`
	Offset   int    `json:"offset,omitempty" jsonschema:"Number of matching voices to skip before returning (default: 0)"`
}

type speechmaVoice struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Source       string   `json:"source"`
	Gender       string   `json:"gender,omitempty"`
	Language     string   `json:"language,omitempty"`
	Country      string   `json:"country,omitempty"`
	Locale       string   `json:"locale,omitempty"`
	Tier         string   `json:"tier,omitempty"`
	HD           bool     `json:"hd,omitempty"`
	Multilingual bool     `json:"multilingual,omitempty"`
	Style        string   `json:"style,omitempty"`
	Tag          string   `json:"tag,omitempty"`
	Styles       []string `json:"styles,omitempty"`
	StylesCount  int      `json:"styles_count,omitempty"`
	PreviewURL   string   `json:"preview_url,omitempty"`
	Alias        string   `json:"alias,omitempty"`
}

type speechmaVoicesOutput struct {
	Total    int             `json:"total"`
	Count    int             `json:"count"`
	Offset   int             `json:"offset"`
	Limit    int             `json:"limit"`
	Counts   map[string]int  `json:"counts"`
	Voices   []speechmaVoice `json:"voices"`
	Warnings []string        `json:"warnings,omitempty"`
}

type speechmaStudioVoice struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Gender   string `json:"gender"`
	Language string `json:"language"`
	Country  string `json:"country"`
	Preview  string `json:"preview"`
	Style    string `json:"style"`
	Tag      string `json:"tag"`
	Alias    string `json:"alias"`
}

type speechmaV2Voice struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Gender   string   `json:"gender"`
	Language string   `json:"language"`
	Country  string   `json:"country"`
	HD       bool     `json:"hd"`
	Styles   []string `json:"styles"`
	Alias    string   `json:"alias"`
}

type speechmaPublicVoice struct {
	VoiceID      string `json:"voice_id"`
	Name         string `json:"name"`
	Alias        string `json:"alias"`
	Language     string `json:"language"`
	Locale       string `json:"locale"`
	Gender       string `json:"gender"`
	Tier         string `json:"tier"`
	HD           bool   `json:"hd"`
	Multilingual bool   `json:"multilingual"`
	Styles       int    `json:"styles"`
}

type speechmaDubVoice struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Gender string `json:"gender"`
}

func fetchSpeechmaJSON(ctx context.Context, client *http.Client, path string, dest any) error {
	req, err := newSpeechmaRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 5<<20))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d: %s", resp.StatusCode, snippet(raw))
	}
	if err := json.Unmarshal(raw, dest); err != nil {
		return fmt.Errorf("parse response: %w", err)
	}
	return nil
}

func fetchStudioVoices(ctx context.Context, client *http.Client) ([]speechmaVoice, error) {
	var raw []speechmaStudioVoice
	if err := fetchSpeechmaJSON(ctx, client, "/com.api/studio-voices.php?r=1", &raw); err != nil {
		return nil, err
	}
	voices := make([]speechmaVoice, 0, len(raw))
	for _, v := range raw {
		preview := v.Preview
		if strings.HasPrefix(preview, "/") {
			preview = speechmaBaseURL + preview
		}
		voices = append(voices, speechmaVoice{
			ID: v.ID, Name: v.Name, Source: "studio", Gender: v.Gender,
			Language: v.Language, Country: v.Country, Style: v.Style, Tag: v.Tag,
			PreviewURL: preview, Alias: v.Alias,
		})
	}
	return voices, nil
}

func fetchHDVoices(ctx context.Context, client *http.Client) ([]speechmaVoice, error) {
	var raw struct {
		Voices []speechmaV2Voice `json:"voices"`
	}
	if err := fetchSpeechmaJSON(ctx, client, "/com.api/voices-v2.php?r=1", &raw); err != nil {
		return nil, err
	}
	voices := make([]speechmaVoice, 0, len(raw.Voices))
	for _, v := range raw.Voices {
		voices = append(voices, speechmaVoice{
			ID: v.ID, Name: v.Name, Source: "hd", Gender: v.Gender,
			Language: v.Language, Country: v.Country, HD: v.HD,
			Styles: v.Styles, Alias: v.Alias,
		})
	}
	return voices, nil
}

func fetchAPIVoices(ctx context.Context, client *http.Client) ([]speechmaVoice, error) {
	var raw struct {
		Success bool                  `json:"success"`
		Voices  []speechmaPublicVoice `json:"voices"`
	}
	if err := fetchSpeechmaJSON(ctx, client, "/api/v1/voices-public.php", &raw); err != nil {
		return nil, err
	}
	voices := make([]speechmaVoice, 0, len(raw.Voices))
	for _, v := range raw.Voices {
		voices = append(voices, speechmaVoice{
			ID: v.VoiceID, Name: v.Name, Source: "api", Gender: v.Gender,
			Language: v.Language, Locale: v.Locale, Tier: v.Tier, HD: v.HD,
			Multilingual: v.Multilingual, StylesCount: v.Styles, Alias: v.Alias,
		})
	}
	return voices, nil
}

func fetchDubVoices(ctx context.Context, client *http.Client) ([]speechmaVoice, error) {
	var raw struct {
		Success bool                          `json:"success"`
		Voices  map[string][]speechmaDubVoice `json:"voices"`
	}
	if err := fetchSpeechmaJSON(ctx, client, "/com.api/dub-voices.php", &raw); err != nil {
		return nil, err
	}
	voices := make([]speechmaVoice, 0)
	for locale, entries := range raw.Voices {
		for _, v := range entries {
			voices = append(voices, speechmaVoice{
				ID: v.ID, Name: v.Name, Source: "dub", Gender: v.Gender, Language: locale,
			})
		}
	}
	return voices, nil
}

type speechmaCatalog struct {
	name  string
	fetch func(ctx context.Context, client *http.Client) ([]speechmaVoice, error)
}

// speechmaVoices lists voices from the requested SpeechMa catalog(s),
// merged by id, with optional language/gender/search filters and paging.
func speechmaVoices(ctx context.Context, _ *mcp.CallToolRequest, input speechmaVoicesInput) (*mcp.CallToolResult, speechmaVoicesOutput, error) {
	catalogs := map[string]speechmaCatalog{
		"studio": {name: "studio", fetch: fetchStudioVoices},
		"hd":     {name: "hd", fetch: fetchHDVoices},
		"api":    {name: "api", fetch: fetchAPIVoices},
		"dub":    {name: "dub", fetch: fetchDubVoices},
	}

	source := strings.ToLower(strings.TrimSpace(input.Source))
	var selected []speechmaCatalog
	switch source {
	case "", "all":
		selected = []speechmaCatalog{catalogs["studio"], catalogs["hd"], catalogs["api"]}
	case "studio", "hd", "api", "dub":
		selected = []speechmaCatalog{catalogs[source]}
	default:
		return nil, speechmaVoicesOutput{}, fmt.Errorf("source must be one of: all, studio, hd, api, dub")
	}
	single := len(selected) == 1 && source != "" && source != "all"

	client, err := newSpeechmaClient("")
	if err != nil {
		return nil, speechmaVoicesOutput{}, err
	}

	merged := make([]speechmaVoice, 0)
	positions := make(map[string]int)
	counts := make(map[string]int)
	var warnings []string
	for _, catalog := range selected {
		voices, err := catalog.fetch(ctx, client)
		if err != nil {
			if single {
				return nil, speechmaVoicesOutput{}, fmt.Errorf("%s catalog: %w", catalog.name, err)
			}
			warnings = append(warnings, fmt.Sprintf("%s catalog unavailable: %v", catalog.name, err))
			continue
		}
		counts[catalog.name] = len(voices)
		for _, voice := range voices {
			if at, seen := positions[voice.ID]; seen {
				// Fill any empty fields of the first-seen entry without
				// overwriting its source label.
				merged[at] = mergeSpeechmaVoice(merged[at], voice)
				continue
			}
			positions[voice.ID] = len(merged)
			merged = append(merged, voice)
		}
	}

	filtered := make([]speechmaVoice, 0, len(merged))
	for _, voice := range merged {
		if matchesSpeechmaVoice(voice, input) {
			filtered = append(filtered, voice)
		}
	}

	offset := input.Offset
	if offset < 0 {
		offset = 0
	}
	if offset > len(filtered) {
		offset = len(filtered)
	}
	page := filtered[offset:]
	if input.Limit > 0 && input.Limit < len(page) {
		page = page[:input.Limit]
	}
	if page == nil {
		page = []speechmaVoice{}
	}

	return nil, speechmaVoicesOutput{
		Total:    len(filtered),
		Count:    len(page),
		Offset:   offset,
		Limit:    input.Limit,
		Counts:   counts,
		Voices:   page,
		Warnings: warnings,
	}, nil
}

func mergeSpeechmaVoice(dst, src speechmaVoice) speechmaVoice {
	if dst.Gender == "" {
		dst.Gender = src.Gender
	}
	if dst.Language == "" {
		dst.Language = src.Language
	}
	if dst.Country == "" {
		dst.Country = src.Country
	}
	if dst.Locale == "" {
		dst.Locale = src.Locale
	}
	if dst.Tier == "" {
		dst.Tier = src.Tier
	}
	if src.HD {
		dst.HD = true
	}
	if src.Multilingual {
		dst.Multilingual = true
	}
	if dst.Style == "" {
		dst.Style = src.Style
	}
	if dst.Tag == "" {
		dst.Tag = src.Tag
	}
	if len(dst.Styles) == 0 {
		dst.Styles = src.Styles
	}
	if dst.StylesCount == 0 {
		dst.StylesCount = src.StylesCount
	}
	if dst.PreviewURL == "" {
		dst.PreviewURL = src.PreviewURL
	}
	if dst.Alias == "" {
		dst.Alias = src.Alias
	}
	return dst
}

func matchesSpeechmaVoice(voice speechmaVoice, input speechmaVoicesInput) bool {
	if language := strings.TrimSpace(input.Language); language != "" {
		if !strings.Contains(strings.ToLower(voice.Language), strings.ToLower(language)) {
			return false
		}
	}
	if gender := strings.TrimSpace(input.Gender); gender != "" {
		if !strings.EqualFold(voice.Gender, gender) {
			return false
		}
	}
	if query := strings.ToLower(strings.TrimSpace(input.Query)); query != "" {
		haystack := strings.ToLower(strings.Join([]string{
			voice.ID, voice.Name, voice.Alias, voice.Language, voice.Country,
			voice.Locale, voice.Style, voice.Tag, strings.Join(voice.Styles, " "),
		}, " "))
		if !strings.Contains(haystack, query) {
			return false
		}
	}
	return true
}
