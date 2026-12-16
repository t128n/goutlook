package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"goutlook/internal/analyze"
	"goutlook/internal/appui"
	"goutlook/internal/mcp"
	"goutlook/internal/mockmcp"
	"goutlook/internal/msoutlook/inprocess"
	"goutlook/internal/outlook"
)

type cliOptions struct {
	dev           bool
	allowSend     bool
	mcpCmd        string
	mcpCmdSet     bool
	analyze       bool
	analyzeReal   bool
	json          bool
	analyzeFormat string
	help          bool
}

func main() {
	opts, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "goutlook: %v\n\n%s", err, usageText())
		os.Exit(2)
	}
	if opts.help {
		fmt.Print(usageText())
		return
	}
	if opts.analyze || opts.analyzeReal {
		os.Exit(runAnalyze(opts))
	}
	if err := runGUI(opts); err != nil {
		fmt.Fprintf(os.Stderr, "goutlook: %v\n", err)
		os.Exit(1)
	}
}

func usageText() string {
	return `Goutlook — native Outlook desktop client powered by msoutlook-mcp.

Usage:
  goutlook [flags]

Flags:
  --dev              Use the in-process mock Outlook service (default when
                     MYGO_DEV=1 or GOUTLOOK_DEV=1)
  --allow-send       Allow sending in mock/dev mode (dev only; ignored by the
                     real service's own guardrails)
  --mcp-cmd <path>   Run an external MCP server command instead of the
                     built-in in-process Outlook tool layer (default
                     "msoutlook-mcp" when this flag is given)
  --analyze          Run headless self-checks and exit
  --json             With --analyze, print the report as JSON
  --analyze-format <text|json>
                     With --analyze, choose the output format (default text)
  --analyze-real     With --analyze (or alone), also run a protocol-only check
                     against --mcp-cmd (initialize + tools/list only)
  -h, --help         Show this help

Environment:
  MYGO_DEV=1, GOUTLOOK_DEV=1   Auto-select dev mock mode (also set by
                               "go tool mygo dev")
`
}

// parseArgs parses our flags without tripping over launcher arguments such as
// macOS's -psn_0_12345, unknown single-dash system flags, or arguments after
// "--". Unknown double-dash flags are reported as errors.
func parseArgs(args []string) (cliOptions, error) {
	opts := cliOptions{mcpCmd: "msoutlook-mcp", analyzeFormat: "text"}
	boolFlags := map[string]*bool{
		"dev":          &opts.dev,
		"allow-send":   &opts.allowSend,
		"analyze":      &opts.analyze,
		"analyze-real": &opts.analyzeReal,
		"json":         &opts.json,
		"help":         &opts.help,
		"h":            &opts.help,
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		if arg == "" || arg[0] != '-' {
			// Positional/launcher arguments are ignored.
			continue
		}
		// macOS may pass process serial numbers and other system flags; never
		// treat those as startup errors.
		if strings.HasPrefix(arg, "-psn_") {
			continue
		}
		singleDash := !strings.HasPrefix(arg, "--")
		body := strings.TrimLeft(arg, "-")
		if body == "" {
			continue
		}
		name := body
		value := ""
		hasValue := false
		if eq := strings.IndexByte(body, '='); eq >= 0 {
			name = body[:eq]
			value = body[eq+1:]
			hasValue = true
		}
		if dst, ok := boolFlags[name]; ok {
			if hasValue {
				parsed, err := strconv.ParseBool(value)
				if err != nil {
					return opts, fmt.Errorf("invalid boolean value %q for --%s", value, name)
				}
				*dst = parsed
			} else {
				*dst = true
			}
			continue
		}
		switch name {
		case "mcp-cmd", "analyze-format":
			if !hasValue {
				if i+1 >= len(args) {
					return opts, fmt.Errorf("flag --%s requires a value", name)
				}
				i++
				value = args[i]
			}
			if name == "mcp-cmd" {
				opts.mcpCmd = strings.TrimSpace(value)
				opts.mcpCmdSet = true
				if opts.mcpCmd == "" {
					opts.mcpCmd = "msoutlook-mcp"
				}
			} else {
				format := strings.ToLower(strings.TrimSpace(value))
				if format != "text" && format != "json" {
					return opts, fmt.Errorf("invalid --analyze-format %q (want text or json)", value)
				}
				opts.analyzeFormat = format
			}
		default:
			if singleDash {
				// Tolerate unknown single-dash system/launcher flags (e.g.
				// -AppleLanguages, -NSDocumentRevisionsDebugMode).
				continue
			}
			return opts, fmt.Errorf("unknown flag --%s", name)
		}
	}
	if opts.mcpCmd == "" {
		opts.mcpCmd = "msoutlook-mcp"
	}
	return opts, nil
}

func devFromEnv() bool {
	return os.Getenv("MYGO_DEV") == "1" || os.Getenv("GOUTLOOK_DEV") == "1"
}

func resolveDev(explicit bool) bool {
	return explicit || devFromEnv()
}

func runAnalyze(opts cliOptions) int {
	realCmd := ""
	if opts.analyzeReal {
		realCmd = opts.mcpCmd
		if realCmd == "" {
			realCmd = "msoutlook-mcp"
		}
	}
	report := analyze.Run(context.Background(), analyze.Options{
		AllowSend:   opts.allowSend,
		Now:         analyze.DefaultNow,
		Seed:        analyze.DefaultSeed,
		RealCommand: realCmd,
	})
	asJSON := opts.json || opts.analyzeFormat == "json"
	if asJSON {
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "goutlook: encode analyze report: %v\n", err)
			return 1
		}
		fmt.Println(string(data))
	} else {
		fmt.Print(analyze.FormatText(report))
	}
	if report.OK {
		return 0
	}
	return 1
}

// buildService wires the typed Outlook service to the in-process mock MCP
// server (dev), the vendored msoutlook-mcp tool layer running in-process
// (real mode default), or an external MCP server subprocess (--mcp-cmd
// fallback). The returned cleanup is safe to call once the UI/app exits.
func buildService(dev bool, mcpCmd string, mcpCmdSet bool, allowSend bool) (*outlook.MCPService, func(), error) {
	if dev {
		server := mockmcp.NewServer(mockmcp.Options{
			AllowSend: allowSend,
			Now:       time.Now,
		})
		transport := server.NewClientTransport()
		client := mcp.NewClient(transport)
		var once sync.Once
		cleanup := func() {
			once.Do(func() { _ = client.Close() })
		}
		return outlook.NewMCPService(client), cleanup, nil
	}
	var transport io.ReadWriteCloser
	if mcpCmdSet {
		if mcpCmd == "" {
			mcpCmd = "msoutlook-mcp"
		}
		external, err := mcp.NewExecTransport(mcpCmd)
		if err != nil {
			return nil, nil, fmt.Errorf("start MCP server %q: %w (install msoutlook-mcp, omit --mcp-cmd to use the built-in tool layer, or run with --dev for mock mode)", mcpCmd, err)
		}
		transport = external
	} else {
		transport = inprocess.NewServerTransport(nil)
	}
	client := mcp.NewClient(transport)
	var once sync.Once
	cleanup := func() {
		once.Do(func() { _ = client.Close() })
	}
	return outlook.NewMCPService(client), cleanup, nil
}

func runGUI(opts cliOptions) error {
	dev := resolveDev(opts.dev)
	if !dev && opts.allowSend {
		return fmt.Errorf("--allow-send is only available in dev/mock mode (--dev, MYGO_DEV=1, or GOUTLOOK_DEV=1)")
	}
	svc, cleanup, err := buildService(dev, opts.mcpCmd, opts.mcpCmdSet, opts.allowSend)
	if err != nil {
		return err
	}
	defer cleanup()

	mygo.App.SetName("Goutlook")
	app := appui.New(svc, appui.Options{
		Dev: dev,
		Now: time.Now,
	})
	// Best-effort cleanup when the app quits, in addition to the defer above.
	var cleanupOnce sync.Once
	closeService := func() { cleanupOnce.Do(cleanup) }
	mygo.App.OnQuit(closeService)

	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:     "Goutlook",
			Width:     1180,
			Height:    760,
			MinWidth:  900,
			MinHeight: 600,
			StateKey:  "main",
			Content:   ui.View(app.View),
		})
	})
	err = mygo.App.Run()
	closeService()
	return err
}
