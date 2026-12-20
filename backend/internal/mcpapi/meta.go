package mcpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type toolCatalogEntry struct {
	Name        string `json:"name"`
	Genre       string `json:"genre"`
	Endpoint    string `json:"endpoint"`
	Description string `json:"description"`
	InputSchema any    `json:"input_schema,omitempty"`
}

type toolsListInput struct {
	Genre string `json:"genre,omitempty" jsonschema:"Optional genre filter, for example web or speechma."`
}

type toolsListOutput struct {
	Total int                `json:"total"`
	Tools []toolCatalogEntry `json:"tools"`
}

type toolsSearchInput struct {
	Query string `json:"query,omitempty" jsonschema:"Search text matched against tool name, description, and genre."`
	Genre string `json:"genre,omitempty" jsonschema:"Optional genre filter, for example web or speechma."`
	Limit int    `json:"limit,omitempty" jsonschema:"Maximum number of results to return. Default: 20."`
}

type toolsSearchOutput struct {
	Total int                `json:"total"`
	Tools []toolCatalogEntry `json:"tools"`
}

func buildCatalog(ctx context.Context, genreNames []string, genreFns map[string]genreToolsFunc) ([]toolCatalogEntry, error) {
	entries := make([]toolCatalogEntry, 0)
	seen := map[string]struct{}{}
	for _, name := range genreNames {
		add, ok := genreFns[name]
		if !ok {
			continue
		}
		srv := newServer()
		add(srv)
		tools, err := listServerTools(ctx, srv)
		if err != nil {
			return nil, fmt.Errorf("list tools for genre %s: %w", name, err)
		}
		for _, t := range tools {
			if _, dup := seen[t.Name]; dup {
				continue
			}
			seen[t.Name] = struct{}{}
			entries = append(entries, toolCatalogEntry{
				Name:        t.Name,
				Genre:       name,
				Endpoint:    "/mcp/" + name,
				Description: t.Description,
				InputSchema: t.InputSchema,
			})
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Genre == entries[j].Genre {
			return entries[i].Name < entries[j].Name
		}
		return entries[i].Genre < entries[j].Genre
	})
	return entries, nil
}

func listServerTools(ctx context.Context, srv *mcp.Server) ([]*mcp.Tool, error) {
	st, ct := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		return nil, err
	}
	defer ss.Close()

	client := mcp.NewClient(&mcp.Implementation{Name: "puru-tools-catalog", Version: "v1.0.0"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		return nil, err
	}
	defer cs.Close()

	out := make([]*mcp.Tool, 0)
	for t, err := range cs.Tools(ctx, nil) {
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

func newMetaServer(all *mcp.Server, catalog []toolCatalogEntry) *mcp.Server {
	s := newServer()

	mcp.AddTool(s, &mcp.Tool{
		Name:        "tools_list",
		Description: "List all available PuruTools MCP tools across all genres. Returns tool name, genre, endpoint, description, and input schema.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, in toolsListInput) (*mcp.CallToolResult, toolsListOutput, error) {
		genre := strings.ToLower(strings.TrimSpace(in.Genre))
		out := toolsListOutput{Tools: make([]toolCatalogEntry, 0, len(catalog))}
		for _, t := range catalog {
			if genre != "" && t.Genre != genre {
				continue
			}
			out.Tools = append(out.Tools, t)
		}
		out.Total = len(out.Tools)
		return nil, out, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "tools_search",
		Description: "Search available PuruTools MCP tools by keyword. Matches tool name, description, and genre. Returns matching tools with their input schemas.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, in toolsSearchInput) (*mcp.CallToolResult, toolsSearchOutput, error) {
		q := strings.ToLower(strings.TrimSpace(in.Query))
		genre := strings.ToLower(strings.TrimSpace(in.Genre))
		limit := in.Limit
		if limit <= 0 {
			limit = 20
		}
		if limit > 100 {
			limit = 100
		}
		out := toolsSearchOutput{Tools: make([]toolCatalogEntry, 0)}
		for _, t := range catalog {
			if genre != "" && t.Genre != genre {
				continue
			}
			if q != "" {
				hay := strings.ToLower(t.Name + " " + t.Description + " " + t.Genre)
				if !strings.Contains(hay, q) {
					continue
				}
			}
			out.Tools = append(out.Tools, t)
			if len(out.Tools) >= limit {
				break
			}
		}
		out.Total = len(out.Tools)
		return nil, out, nil
	})

	s.AddTool(&mcp.Tool{
		Name:        "tools_execute",
		Description: "Execute any PuruTools MCP tool by name. Use tools_list or tools_search first to discover tool names and input schemas.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name": map[string]any{
					"type":        "string",
					"description": "Tool name to execute (from tools_list or tools_search).",
				},
				"arguments": map[string]any{
					"type":                 "object",
					"description":          "Arguments object for the tool, matching its input schema.",
					"additionalProperties": true,
				},
			},
			"required":             []string{"name"},
			"additionalProperties": false,
		},
	}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var in struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if len(req.Params.Arguments) > 0 {
			if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
				return nil, fmt.Errorf("invalid arguments: %w", err)
			}
		}
		name := strings.TrimSpace(in.Name)
		if name == "" {
			return nil, fmt.Errorf("name is required")
		}

		// Prevent recursive/meta execution.
		switch name {
		case "tools_list", "tools_search", "tools_execute":
			return nil, fmt.Errorf("cannot execute meta tool %q", name)
		}

		args := any(map[string]any{})
		if len(in.Arguments) > 0 && string(in.Arguments) != "null" {
			var m map[string]any
			if err := json.Unmarshal(in.Arguments, &m); err != nil {
				return nil, fmt.Errorf("arguments must be a JSON object: %w", err)
			}
			args = m
		}

		st, ct := mcp.NewInMemoryTransports()
		ss, err := all.Connect(ctx, st, nil)
		if err != nil {
			return nil, fmt.Errorf("connect aggregate server: %w", err)
		}
		defer ss.Close()

		client := mcp.NewClient(&mcp.Implementation{Name: "puru-tools-meta", Version: "v1.0.0"}, nil)
		cs, err := client.Connect(ctx, ct, nil)
		if err != nil {
			return nil, fmt.Errorf("connect meta client: %w", err)
		}
		defer cs.Close()

		res, err := cs.CallTool(ctx, &mcp.CallToolParams{
			Name:      name,
			Arguments: args,
		})
		if err != nil {
			return nil, err
		}
		return res, nil
	})

	return s
}
