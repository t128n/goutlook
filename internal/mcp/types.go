package mcp

// Content is one block of a tools/call result.
type Content struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// ToolResult is the MCP result of a tools/call request.
type ToolResult struct {
	Content []Content `json:"content"`
	IsError bool      `json:"isError,omitempty"`
}

// Tool describes one MCP tool returned by tools/list.
type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema,omitempty"`
}

// ServerInfo is the server identity returned by initialize.
type ServerInfo struct {
	Name            string `json:"name"`
	Version         string `json:"version"`
	ProtocolVersion string `json:"protocolVersion,omitempty"`
}

// Client is the stdio MCP client used by the Outlook service.
// It is safe for concurrent use. Requests are matched to responses by id.
// Methods are implemented in client.go:
//
//	NewClient(t io.ReadWriteCloser) *Client
//	Initialize(ctx context.Context) (*ServerInfo, error)
//	ListTools(ctx context.Context) ([]Tool, error)
//	CallTool(ctx context.Context, name string, args map[string]any) (ToolResult, error)
//	Close() error
type Client struct {
	state *clientState
}
