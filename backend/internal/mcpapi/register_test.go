package mcpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestRegisterGenreAndMetaEndpoints(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux, nil)

	// Bare /mcp is now the meta MCP endpoint (not 404).
	root := httptest.NewRecorder()
	mux.ServeHTTP(root, httptest.NewRequest(http.MethodGet, "/mcp", nil))
	if root.Code == http.StatusNotFound {
		t.Errorf("GET /mcp: status = %d, want meta MCP handler (not 404)", root.Code)
	}

	// /mcp/ (trailing slash, no genre) also routes to meta handler.
	rootSlash := httptest.NewRecorder()
	mux.ServeHTTP(rootSlash, httptest.NewRequest(http.MethodGet, "/mcp/", nil))
	if rootSlash.Code == http.StatusNotFound {
		t.Errorf("GET /mcp/: status = %d, want meta MCP handler (not 404)", rootSlash.Code)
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

func TestMetaServerExposesThreeMetaToolsAndCatalog(t *testing.T) {
	genreNames := []string{"describeimage", "speechma", "web"}
	genreFns := map[string]genreToolsFunc{}
	for _, n := range genreNames {
		if fn, ok := genreRegistry[n]; ok {
			genreFns[n] = fn
		}
	}

	catalog, err := buildCatalog(context.Background(), genreNames, genreFns)
	if err != nil {
		t.Fatalf("buildCatalog: %v", err)
	}
	if len(catalog) < 5 {
		t.Fatalf("catalog len = %d, want >= 5 (web+speechma tools)", len(catalog))
	}
	names := map[string]bool{}
	for _, e := range catalog {
		names[e.Name] = true
		if e.Genre == "" || e.Endpoint == "" || e.Description == "" {
			t.Fatalf("catalog entry incomplete: %+v", e)
		}
	}
	for _, want := range []string{"web_fetch", "http_request", "speechma_captcha", "speechma_tts", "speechma_poll", "speechma_voices", "describeimage_ask_with_image"} {
		if !names[want] {
			t.Fatalf("catalog missing %q; got %v", want, names)
		}
	}

	all := newServer()
	for _, n := range genreNames {
		if add, ok := genreFns[n]; ok {
			add(all)
		}
	}
	meta := newMetaServer(all, catalog)

	st, ct := mcp.NewInMemoryTransports()
	ss, err := meta.Connect(context.Background(), st, nil)
	if err != nil {
		t.Fatalf("meta connect server: %v", err)
	}
	defer ss.Close()

	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0"}, nil)
	cs, err := client.Connect(context.Background(), ct, nil)
	if err != nil {
		t.Fatalf("meta connect client: %v", err)
	}
	defer cs.Close()

	tools := []string{}
	for tool, err := range cs.Tools(context.Background(), nil) {
		if err != nil {
			t.Fatalf("list tools: %v", err)
		}
		tools = append(tools, tool.Name)
	}
	got := map[string]bool{}
	for _, n := range tools {
		got[n] = true
	}
	if len(got) != 3 || !got["tools_list"] || !got["tools_search"] || !got["tools_execute"] {
		t.Fatalf("meta tools = %v, want exactly [tools_list tools_search tools_execute]", tools)
	}
	for _, hidden := range []string{"web_fetch", "http_request", "speechma_tts"} {
		if got[hidden] {
			t.Fatalf("meta endpoint should not expose real tool %q directly", hidden)
		}
	}

	// tools_list returns all catalog tools
	listRes, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "tools_list", Arguments: map[string]any{}})
	if err != nil {
		t.Fatalf("tools_list: %v", err)
	}
	if listRes.IsError {
		t.Fatalf("tools_list returned error: %+v", listRes)
	}

	// tools_search finds speechma
	searchRes, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "tools_search", Arguments: map[string]any{"query": "speechma"}})
	if err != nil {
		t.Fatalf("tools_search: %v", err)
	}
	if searchRes.IsError {
		t.Fatalf("tools_search returned error")
	}

	// tools_execute dispatches to a real tool (empty url -> tool error)
	execRes, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "tools_execute",
		Arguments: map[string]any{
			"name":      "web_fetch",
			"arguments": map[string]any{"url": ""},
		},
	})
	if err != nil {
		t.Fatalf("tools_execute(web_fetch bad args): %v", err)
	}
	if !execRes.IsError {
		t.Fatalf("expected proxied tool error for empty url, got: %+v", execRes)
	}
}
