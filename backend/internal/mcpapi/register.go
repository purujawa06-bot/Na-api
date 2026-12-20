package mcpapi

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/purujawa06-bot/na-api/backend/internal/app"
	"github.com/purujawa06-bot/na-api/backend/internal/httpx"
)

type webFetchInput struct {
	URL          string `json:"url" jsonschema:"The HTTP or HTTPS URL to fetch"`
	StartLine    int    `json:"start_line,omitempty" jsonschema:"1-based line number to start reading from (default: 1)"`
	Length       int    `json:"length,omitempty" jsonschema:"Maximum number of lines to return (default: 200)"`
	ResponseType string `json:"response_type,omitempty" jsonschema:"Response format: text or html (default: text)"`
}

type webFetchOutput struct {
	URL          string `json:"url"`
	ResponseType string `json:"response_type"`
	ContentType  string `json:"content_type,omitempty"`
	StartLine    int    `json:"start_line"`
	EndLine      int    `json:"end_line"`
	TotalLines   int    `json:"total_lines"`
	Truncated    bool   `json:"truncated"`
	Content      string `json:"content"`
}

// genreToolsFunc adds all tools of one genre to an MCP server.
type genreToolsFunc func(*mcp.Server)

// genreRegistry maps genre name -> tool registration func. Genres
// self-register via init() (see genre_web.go), so /mcp/<genre> routes
// are mounted automatically — never add per-genre mux.Handle by hand.
var genreRegistry = map[string]genreToolsFunc{}

// RegisterGenre adds a genre to the automatic /mcp/<genre> dispatch.
func RegisterGenre(name string, add genreToolsFunc) {
	genreRegistry[name] = add
}

func newServer() *mcp.Server {
	return mcp.NewServer(&mcp.Implementation{
		Name:    "puru-tools-mcp",
		Version: "v0.1.0",
	}, nil)
}

func Register(mux *http.ServeMux, deps *app.Deps) {
	if deps != nil && deps.Config != nil {
		setSpeechmaPublicBaseURL(deps.Config.BackendURL)
	}

	// Self-hosted temp media (replaces tmpfiles.org). Files auto-expire after 10 minutes.
	dir, _ := mediaStoreConfig()
	if err := os.MkdirAll(dir, 0o755); err == nil {
		mediaDir = dir
		mediaOnce.Do(func() { startMediaJanitor(dir, mediaMaxAge, mediaJanitorEvery) })
		mux.Handle(mediaRoutePrefix, http.StripPrefix(mediaRoutePrefix, http.FileServer(http.Dir(dir))))
	}

	// Manual curl-friendly poll endpoint (English JSON). One poll per request.
	mux.HandleFunc("/api/speechma/poll", speechmaPollHTTP)

	genreNames := make([]string, 0, len(genreRegistry))
	for name := range genreRegistry {
		genreNames = append(genreNames, name)
	}
	sort.Strings(genreNames)

	// Per-genre MCP endpoints: /mcp/<genre>
	genreHandlers := make(map[string]http.Handler, len(genreRegistry))
	all := newServer()
	for _, name := range genreNames {
		add := genreRegistry[name]
		genreServer := newServer()
		add(genreServer)
		genreHandlers[name] = mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
			return genreServer
		}, nil)
		add(all)
	}

	// Bare /mcp: meta endpoint exposing only tools_list/tools_search/tools_execute.
	// The actual tools remain available by genre at /mcp/<genre> and are discoverable/executable via the meta tools.
	catalog, err := buildCatalog(context.Background(), genreNames, genreRegistry)
	if err != nil {
		// Fallback to an empty catalog; meta endpoint still works for listing.
		catalog = nil
	}
	meta := newMetaServer(all, catalog)
	metaHandler := mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
		return meta
	}, nil)

	mux.Handle("/mcp", metaHandler)
	mux.Handle("/mcp/", metaAndGenreDispatch(metaHandler, genreHandlers))
}

// metaAndGenreDispatch routes /mcp and /mcp/ to the meta MCP handler,
// and /mcp/<genre>[/...] to that genre's MCP handler.
func metaAndGenreDispatch(meta http.Handler, handlers map[string]http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/mcp/")
		genre := strings.SplitN(rest, "/", 2)[0]
		if genre == "" {
			meta.ServeHTTP(w, r)
			return
		}
		if h, ok := handlers[genre]; ok {
			h.ServeHTTP(w, r)
			return
		}
		httpx.Error(w, http.StatusNotFound, "unknown genre")
	})
}

func webFetch(ctx context.Context, _ *mcp.CallToolRequest, input webFetchInput) (*mcp.CallToolResult, webFetchOutput, error) {
	url := strings.TrimSpace(input.URL)
	if url == "" {
		return nil, webFetchOutput{}, fmt.Errorf("url is required")
	}
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return nil, webFetchOutput{}, fmt.Errorf("url must start with http:// or https://")
	}

	responseType := strings.ToLower(strings.TrimSpace(input.ResponseType))
	if responseType == "" {
		responseType = "text"
	}
	switch responseType {
	case "text", "html":
	default:
		return nil, webFetchOutput{}, fmt.Errorf("response_type must be one of: text, html (use http_request for custom requests)")
	}

	startLine := input.StartLine
	if startLine <= 0 {
		startLine = 1
	}
	length := input.Length
	if length <= 0 {
		length = 200
	}
	if length > 2000 {
		length = 2000
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, webFetchOutput{}, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", "PuruToolsMCP/1.0 (+https://github.com/purujawa06-bot/Na-api)")
	req.Header.Set("Accept", "*/*")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, webFetchOutput{}, fmt.Errorf("fetch failed: %w", err)
	}
	defer resp.Body.Close()

	const maxBytes = 5 << 20 // 5 MiB
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, webFetchOutput{}, fmt.Errorf("read response: %w", err)
	}
	truncatedBytes := len(body) > maxBytes
	if truncatedBytes {
		body = body[:maxBytes]
	}

	contentType := resp.Header.Get("Content-Type")
	out := webFetchOutput{
		URL:          url,
		ResponseType: responseType,
		ContentType:  contentType,
	}

	content := string(body)
	if responseType == "text" {
		content = htmlToText(content)
	}

	lines := splitLines(content)
	out.TotalLines = len(lines)
	out.StartLine, out.EndLine, out.Content, out.Truncated = sliceLines(lines, startLine, length)
	if truncatedBytes {
		out.Truncated = true
	}
	return nil, out, nil
}

func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	if s == "" {
		return []string{}
	}
	// Keep trailing empty line behavior stable.
	return strings.Split(s, "\n")
}

func sliceLines(lines []string, startLine, length int) (int, int, string, bool) {
	total := len(lines)
	if total == 0 {
		return startLine, startLine - 1, "", false
	}
	if startLine > total {
		return startLine, total, "", false
	}
	startIdx := startLine - 1
	endIdx := startIdx + length
	if endIdx > total {
		endIdx = total
	}
	return startLine, endIdx, strings.Join(lines[startIdx:endIdx], "\n"), endIdx < total
}

func htmlToText(s string) string {
	// Lightweight HTML-to-text: remove scripts/styles, strip tags, decode basic entities, normalize whitespace.
	lower := strings.ToLower(s)
	if !strings.Contains(lower, "<html") && !strings.Contains(lower, "<body") && !strings.Contains(lower, "<div") && !strings.Contains(lower, "<p") && !strings.Contains(lower, "<br") {
		// Probably plain text already.
		return strings.TrimSpace(s)
	}

	replacer := strings.NewReplacer(
		"&nbsp;", " ",
		"&amp;", "&",
		"&lt;", "<",
		"&gt;", ">",
		"&quot;", "\"",
		"&#39;", "'",
	)
	s = replacer.Replace(s)

	var b strings.Builder
	b.Grow(len(s))
	inTag := false
	tagName := strings.Builder{}
	skipDepth := 0
	skipTag := ""

	flushTag := func(name string, closing bool, selfClosing bool) {
		n := strings.ToLower(strings.TrimSpace(name))
		if n == "" {
			return
		}
		// Track script/style skip blocks.
		if (n == "script" || n == "style" || n == "noscript") && !selfClosing {
			if closing {
				if skipDepth > 0 && n == skipTag {
					skipDepth--
					if skipDepth == 0 {
						skipTag = ""
					}
				}
			} else {
				if skipDepth == 0 {
					skipTag = n
					skipDepth = 1
				} else if n == skipTag {
					skipDepth++
				}
			}
		}
		if skipDepth > 0 {
			return
		}
		switch n {
		case "br", "p", "div", "li", "tr", "h1", "h2", "h3", "h4", "h5", "h6", "section", "article", "header", "footer", "table", "ul", "ol", "pre", "blockquote", "hr":
			b.WriteString("\n")
		}
	}

	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if inTag {
			if r == '>' {
				raw := tagName.String()
				closing := strings.HasPrefix(strings.TrimSpace(raw), "/")
				selfClosing := strings.HasSuffix(strings.TrimSpace(raw), "/")
				name := strings.TrimSpace(raw)
				name = strings.TrimPrefix(name, "/")
				name = strings.TrimSuffix(name, "/")
				// take first token
				fields := strings.Fields(name)
				if len(fields) > 0 {
					name = fields[0]
				} else {
					name = ""
				}
				flushTag(name, closing, selfClosing)
				tagName.Reset()
				inTag = false
				continue
			}
			tagName.WriteRune(r)
			continue
		}
		if r == '<' {
			inTag = true
			tagName.Reset()
			continue
		}
		if skipDepth > 0 {
			continue
		}
		b.WriteRune(r)
	}

	// Normalize whitespace/blank lines.
	lines := strings.Split(b.String(), "\n")
	out := make([]string, 0, len(lines))
	blank := false
	for _, line := range lines {
		line = strings.TrimRightFunc(line, unicode.IsSpace)
		line = strings.TrimLeftFunc(line, unicode.IsSpace)
		line = strings.Join(strings.Fields(line), " ")
		if line == "" {
			if !blank {
				out = append(out, "")
				blank = true
			}
			continue
		}
		blank = false
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}
