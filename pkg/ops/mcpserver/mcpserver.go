// Package mcpserver exposes an ops.Registry as an MCP server, so Claude Code,
// Claude Desktop, Codex and other MCP clients can call every operation as a tool.
package mcpserver

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/iamNanak/cutline/pkg/ops"
)

// Info names the server to clients.
type Info struct {
	Name         string
	Version      string
	Instructions string // shown to the AI once per session: how to use the tools together
}

// New builds an MCP server with one tool per operation.
func New(reg *ops.Registry, info Info, log *slog.Logger) *mcp.Server {
	if log == nil {
		log = slog.Default()
	}
	s := mcp.NewServer(
		&mcp.Implementation{Name: info.Name, Version: info.Version},
		&mcp.ServerOptions{Instructions: info.Instructions, Logger: log},
	)
	for _, op := range reg.All() {
		s.AddTool(toolFor(op), handlerFor(op, log))
	}
	return s
}

func toolFor(op *ops.Op) *mcp.Tool {
	destructive := op.Destructive
	openWorld := false // operations act on local files, not the internet
	return &mcp.Tool{
		Name:         op.ToolName(),
		Title:        op.Title,
		Description:  op.Description,
		InputSchema:  op.InputSchema,
		OutputSchema: op.OutputSchema,
		Annotations: &mcp.ToolAnnotations{
			Title:           op.Title,
			ReadOnlyHint:    op.ReadOnly,
			DestructiveHint: &destructive,
			IdempotentHint:  op.Idempotent,
			OpenWorldHint:   &openWorld,
		},
	}
}

func handlerFor(op *ops.Op, log *slog.Logger) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		out, err := op.Invoke(ctx, req.Params.Arguments)
		if err != nil {
			// Tool errors go back to the AI as a result it can read and act
			// on, not as a protocol failure.
			if ops.CodeOf(err) == ops.CodeInternal {
				log.Error("mcp tool failed", "tool", op.ToolName(), "error", err)
			}
			res := &mcp.CallToolResult{}
			res.SetError(&publicError{code: ops.CodeOf(err), msg: ops.PublicMessage(err)})
			return res, nil
		}
		text, err := json.Marshal(out)
		if err != nil {
			return nil, err
		}
		return &mcp.CallToolResult{
			Content:           []mcp.Content{&mcp.TextContent{Text: string(text)}},
			StructuredContent: out,
		}, nil
	}
}

type publicError struct {
	code ops.Code
	msg  string
}

func (e *publicError) Error() string { return string(e.code) + ": " + e.msg }
