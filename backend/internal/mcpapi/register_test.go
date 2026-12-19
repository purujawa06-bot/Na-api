package mcpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRegisterOnlyGenreEndpoints(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux, nil)

	root := httptest.NewRecorder()
	mux.ServeHTTP(root, httptest.NewRequest(http.MethodGet, "/mcp", nil))
	if root.Code != http.StatusNotFound {
		t.Errorf("GET /mcp: status = %d, want %d", root.Code, http.StatusNotFound)
	}
	if !strings.Contains(root.Body.String(), "/mcp/<genre>") {
		t.Errorf("GET /mcp: body = %q, want a hint to use /mcp/<genre>", root.Body.String())
	}

	unknown := httptest.NewRecorder()
	mux.ServeHTTP(unknown, httptest.NewRequest(http.MethodGet, "/mcp/unknown", nil))
	if unknown.Code != http.StatusNotFound {
		t.Errorf("GET /mcp/unknown: status = %d, want %d", unknown.Code, http.StatusNotFound)
	}

	// The web genre route is mounted: anything but a genre 404 proves it
	// (the MCP handler itself rejects a bare GET without a session).
	genre := httptest.NewRecorder()
	mux.ServeHTTP(genre, httptest.NewRequest(http.MethodGet, "/mcp/web", nil))
	if genre.Code == http.StatusNotFound {
		t.Errorf("GET /mcp/web: status = %d, want the genre handler to answer", genre.Code)
	}
}
