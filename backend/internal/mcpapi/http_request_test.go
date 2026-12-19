package mcpapi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type capturedRequest struct {
	method        string
	authorization string
	contentType   string
	body          string
}

func TestHTTPRequestMethodsHeadersBody(t *testing.T) {
	var captured capturedRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		captured = capturedRequest{
			method:        r.Method,
			authorization: r.Header.Get("Authorization"),
			contentType:   r.Header.Get("Content-Type"),
			body:          string(body),
		}
		w.Header().Set("X-Echo-Method", r.Method)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("echo:" + string(body)))
	}))
	defer server.Close()

	for _, method := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"} {
		captured = capturedRequest{}
		_, out, err := httpRequest(context.Background(), nil, httpRequestInput{
			URL:    server.URL + "/items",
			Method: strings.ToLower(method), // method is case-insensitive on input
			Headers: map[string]string{
				"Authorization": "Bearer test-token",
				"Content-Type":  "application/json",
			},
			Body: `{"name":"example"}`,
		})
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", method, err)
		}
		if captured.method != method {
			t.Errorf("%s: server saw method %q", method, captured.method)
		}
		if captured.authorization != "Bearer test-token" {
			t.Errorf("%s: server saw Authorization %q", method, captured.authorization)
		}
		if captured.contentType != "application/json" {
			t.Errorf("%s: server saw Content-Type %q", method, captured.contentType)
		}
		if captured.body != `{"name":"example"}` {
			t.Errorf("%s: server saw body %q", method, captured.body)
		}
		if out.Method != method || out.Status != http.StatusCreated || !out.OK {
			t.Errorf("%s: unexpected output: %+v", method, out)
		}
		if out.Headers["X-Echo-Method"] != method {
			t.Errorf("%s: response header X-Echo-Method = %q", method, out.Headers["X-Echo-Method"])
		}
		if method != http.MethodHead && out.Body != `echo:{"name":"example"}` {
			t.Errorf("%s: output body = %q", method, out.Body)
		}
	}
}

func TestHTTPRequestDefaultsAndValidation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("default method: server saw %q, want GET", r.Method)
		}
		writer := w
		writer.WriteHeader(http.StatusOK)
		_, _ = writer.Write([]byte("ok"))
	}))
	defer server.Close()

	_, out, err := httpRequest(context.Background(), nil, httpRequestInput{URL: server.URL})
	if err != nil {
		t.Fatalf("default GET: unexpected error: %v", err)
	}
	if out.Method != http.MethodGet || out.Status != http.StatusOK || out.Body != "ok" {
		t.Errorf("default GET: unexpected output: %+v", out)
	}

	if _, _, err := httpRequest(context.Background(), nil, httpRequestInput{URL: server.URL, Method: "TRACE"}); err == nil {
		t.Error("TRACE method: expected error, got nil")
	}
	if _, _, err := httpRequest(context.Background(), nil, httpRequestInput{Method: "GET"}); err == nil {
		t.Error("empty url: expected error, got nil")
	}
}
