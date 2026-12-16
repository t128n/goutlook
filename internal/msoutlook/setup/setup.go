package setup

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"goutlook/internal/msoutlook/config"
	"goutlook/internal/msoutlook/constants"
	"goutlook/internal/msoutlook/tools"
	"goutlook/internal/msoutlook/utils"
)

type ToolCaller interface {
	Call(name string, args map[string]any) tools.ToolResponse
}

type SetupOptions struct {
	Force    bool
	Paths    *config.AppPaths
	Registry ToolCaller
	Log      func(message string)
}

var MCPClientConfigSnippet = map[string]any{
	"mcpServers": map[string]any{
		"msoutlook": map[string]any{
			"command": "msoutlook-mcp",
		},
	},
}

func RunSetup(options SetupOptions) error {
	paths := config.DefaultPaths()
	if options.Paths != nil {
		paths = *options.Paths
	}
	logFn := options.Log
	if logFn == nil {
		logFn = func(message string) { fmt.Println(message) }
	}
	force := options.Force

	if _, err := config.LoadConfig(paths); err != nil {
		return err
	}

	registry := options.Registry
	if registry == nil {
		registry = tools.CreateTools(tools.ToolContext{
			Guardrails: config.GuardrailsFromPaths(paths),
			Paths:      paths,
			Version:    constants.Version,
			Now:        time.Now,
		})
	}

	needsLogin := force
	if !needsLogin {
		statusRes := registry.Call("outlook_status", map[string]any{})
		status, _ := statusRes.Data.(map[string]any)["status"].(string)
		needsLogin = status != "AUTHENTICATED"
	}
	if needsLogin {
		loginRes := registry.Call("outlook_login", map[string]any{"force": force})
		if loginRes.IsError {
			errData, _ := loginRes.Data.(map[string]any)
			message := ""
			if m, ok := errData["message"].(string); ok && m != "" {
				message = m
			} else if e, ok := errData["error"].(string); ok && e != "" {
				message = e
			}
			if message == "" {
				message = "Outlook login failed"
			}
			return errors.New(message)
		}
	}

	logFn("Setup complete!\n")
	logFn("Add this to your MCP client configuration (e.g. Claude Desktop, Cursor, Windsurf):")
	logFn(utils.JSONStringify(MCPClientConfigSnippet, "  "))
	logFn(fmt.Sprintf("\nConfig file: %s", paths.ConfigFile))
	logFn("Note: allow_send is false by default. Edit config.json and set \"allow_send\": true to enable sending.")
	return nil
}

var _ = strings.TrimSpace
