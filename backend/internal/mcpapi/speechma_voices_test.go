package mcpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func fakeSpeechmaVoicesServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/com.api/studio-voices.php":
			_, _ = w.Write([]byte(`[
				{"id":"ai-id-id-documentary-m","name":"Dok Indo","gender":"Male","language":"Indonesian","country":"Indonesia","preview":"/assets/audio/previews/ai-id-id-documentary-m.wav","style":"Documentary","tag":"Narration","alias":"dok indo"},
				{"id":"ai-en-us-narration-m","name":"Garrison Carter","gender":"Male","language":"English","country":"United States","preview":"/assets/audio/previews/ai-en-us-narration-m.wav","style":"Narration","tag":"Narration"}
			]`))
		case "/com.api/voices-v2.php":
			_, _ = w.Write([]byte(`{"voices":[{"id":"voice-1042","name":"Marike High","gender":"Female","language":"Afrikaans","country":"South Africa","hd":true,"styles":["whispering"],"alias":"marike hd"}],"features":{}}`))
		case "/api/v1/voices-public.php":
			_, _ = w.Write([]byte(`{"success":true,"total":2,"high_total":1,"hd_total":1,"voices":[
				{"voice_id":"voice-1","name":"Adam Afrikaans High","alias":"adam hd","language":"Afrikaans","locale":null,"gender":"Male","tier":"High","high":true,"hd":true,"multilingual":true,"styles":3},
				{"voice_id":"voice-2","name":"Siti Indo","alias":"siti","language":"Indonesian","locale":"id-ID","gender":"Female","tier":"Basic","high":false,"hd":false,"multilingual":false,"styles":0}
			]}`))
		case "/com.api/dub-voices.php":
			_, _ = w.Write([]byte(`{"success":true,"voices":{"en-us":[{"id":"dv1","name":"Heart","gender":"female"}]},"clone":true}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func withFakeVoicesBase(t *testing.T) {
	t.Helper()
	server := fakeSpeechmaVoicesServer(t)
	t.Cleanup(server.Close)
	original := speechmaBaseURL
	speechmaBaseURL = server.URL
	t.Cleanup(func() { speechmaBaseURL = original })
}

func voiceIDs(voices []speechmaVoice) []string {
	ids := make([]string, 0, len(voices))
	for _, v := range voices {
		ids = append(ids, v.ID)
	}
	return ids
}

func TestSpeechmaVoicesAllCatalogs(t *testing.T) {
	withFakeVoicesBase(t)

	_, out, err := speechmaVoices(context.Background(), nil, speechmaVoicesInput{})
	if err != nil {
		t.Fatalf("all: unexpected error: %v", err)
	}
	if out.Total != 5 || out.Count != 5 {
		t.Errorf("all: total=%d count=%d, want 5/5", out.Total, out.Count)
	}
	if out.Counts["studio"] != 2 || out.Counts["hd"] != 1 || out.Counts["api"] != 2 {
		t.Errorf("all: counts = %v, want studio=2 hd=1 api=2", out.Counts)
	}
	ids := voiceIDs(out.Voices)
	want := []string{"ai-id-id-documentary-m", "ai-en-us-narration-m", "voice-1042", "voice-1", "voice-2"}
	if len(ids) != len(want) {
		t.Fatalf("all: ids = %v, want %v", ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Errorf("all: ids[%d] = %q, want %q (full: %v)", i, ids[i], want[i], ids)
		}
	}
	// Studio preview paths become absolute URLs.
	if out.Voices[0].PreviewURL == "" || out.Voices[0].PreviewURL[:4] != "http" {
		t.Errorf("all: preview_url = %q, want an absolute URL", out.Voices[0].PreviewURL)
	}
}

func TestSpeechmaVoicesFiltersAndPaging(t *testing.T) {
	withFakeVoicesBase(t)

	_, out, err := speechmaVoices(context.Background(), nil, speechmaVoicesInput{Language: "indonesian"})
	if err != nil {
		t.Fatalf("language filter: %v", err)
	}
	if out.Total != 2 {
		t.Fatalf("language filter: total = %d, want 2 (%v)", out.Total, voiceIDs(out.Voices))
	}

	_, out, err = speechmaVoices(context.Background(), nil, speechmaVoicesInput{Query: "documentary"})
	if err != nil {
		t.Fatalf("query filter: %v", err)
	}
	if out.Total != 1 || out.Voices[0].ID != "ai-id-id-documentary-m" {
		t.Fatalf("query filter: total=%d voices=%v", out.Total, voiceIDs(out.Voices))
	}

	_, out, err = speechmaVoices(context.Background(), nil, speechmaVoicesInput{Gender: "Female"})
	if err != nil {
		t.Fatalf("gender filter: %v", err)
	}
	if out.Total != 2 {
		t.Fatalf("gender filter: total = %d, want 2 (%v)", out.Total, voiceIDs(out.Voices))
	}

	_, out, err = speechmaVoices(context.Background(), nil, speechmaVoicesInput{Limit: 2, Offset: 4})
	if err != nil {
		t.Fatalf("paging: %v", err)
	}
	if out.Total != 5 || out.Count != 1 || out.Voices[0].ID != "voice-2" {
		t.Fatalf("paging: total=%d count=%d voices=%v", out.Total, out.Count, voiceIDs(out.Voices))
	}

	_, out, err = speechmaVoices(context.Background(), nil, speechmaVoicesInput{Source: "dub"})
	if err != nil {
		t.Fatalf("dub source: %v", err)
	}
	if out.Total != 1 || out.Voices[0].ID != "dv1" || out.Voices[0].Language != "en-us" {
		t.Fatalf("dub source: total=%d voices=%+v", out.Total, out.Voices)
	}

	if _, _, err := speechmaVoices(context.Background(), nil, speechmaVoicesInput{Source: "bogus"}); err == nil {
		t.Error("bogus source: expected error, got nil")
	}
}
