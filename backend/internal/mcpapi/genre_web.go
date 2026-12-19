package mcpapi

import "github.com/modelcontextprotocol/go-sdk/mcp"

// init registers the "web" genre. Its /mcp/web route is mounted
// automatically from the registry — no manual mux.Handle needed.
// To add a genre: create genre_<name>.go with an init() like this one.
func init() {
	RegisterGenre("web", addWebTools)
}

func addWebTools(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "web_fetch",
		Description: "Fetch content from a URL. Returns paged content as text or raw HTML. Use get_file to embed files.",
	}, webFetch)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_file",
		Description: "Download a file from a URL and embed it in the result (image, audio, or generic file resource). Use web_fetch for text/HTML pages.",
	}, getFile)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "http_request",
		Description: "Send a custom HTTP request with any method, headers, and body set by the caller. Returns the status, response headers, and body even for 4xx/5xx responses. Use web_fetch for simple paged GET text/HTML.",
	}, httpRequest)
}
