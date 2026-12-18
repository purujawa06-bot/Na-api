package mcpapi

import (
	"context"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/purujawa06-bot/na-api/backend/internal/app"
)

type pingInput struct{}

type pingOutput struct {
	Message string `json:"message" jsonschema:"status message"`
}

func Register(mux *http.ServeMux, deps *app.Deps) {
	server := mcp.NewServer(&mcp.Implementation{
		Name:    "puru-tools-mcp",
		Version: "v0.1.0",
	}, nil)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "ping",
		Description: "Cek apakah Puru Tools MCP server aktif.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ pingInput) (*mcp.CallToolResult, pingOutput, error) {
		return nil, pingOutput{Message: "pong"}, nil
	})

	handler := mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
		return server
	}, nil)

	mux.Handle("/mcp", handler)
	mux.Handle("/mcp/", handler)
}
