package mcpserver_test

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/iamNanak/cutline/pkg/ops/mcpserver"
	"github.com/iamNanak/cutline/pkg/ops/opstest"
)

func connect(t *testing.T) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	server := mcpserver.New(opstest.Registry(), mcpserver.Info{Name: "cutline-test", Version: "test"}, nil)
	st, ct := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "test"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func TestToolsMatchRegistry(t *testing.T) {
	cs := connect(t)
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]*mcp.Tool{}
	for _, tool := range res.Tools {
		got[tool.Name] = tool
	}
	for _, op := range opstest.Registry().All() {
		tool, ok := got[op.ToolName()]
		if !ok {
			t.Fatalf("tool %s missing", op.ToolName())
		}
		if tool.Description != op.Description || tool.Annotations.ReadOnlyHint != op.ReadOnly {
			t.Errorf("tool %s metadata differs from op", tool.Name)
		}
	}
	if len(got) != len(opstest.Registry().All()) {
		t.Fatalf("got %d tools, want %d", len(got), len(opstest.Registry().All()))
	}
}

func TestCallToolReturnsStructuredResult(t *testing.T) {
	cs := connect(t)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "math_add", Arguments: map[string]any{"a": 2, "b": 40}})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("unexpected tool error: %+v", res.Content)
	}
	text := res.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(text, `"sum":42`) {
		t.Fatalf("text = %s", text)
	}
}

func TestToolErrorsAreReadableAndPrivate(t *testing.T) {
	cs := connect(t)
	cases := map[string]string{
		"math_add":     "invalid_input", // bad arguments
		"fail_missing": "ffmpeg is not installed",
		"fail_bug":     "internal error",
	}
	args := map[string]any{"math_add": map[string]any{"a": "x"}}
	for tool, want := range cases {
		t.Run(tool, func(t *testing.T) {
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args[tool]})
			if err != nil {
				t.Fatalf("tool errors must be results, not protocol errors: %v", err)
			}
			text := res.Content[0].(*mcp.TextContent).Text
			if !res.IsError || !strings.Contains(text, want) || strings.Contains(text, "secret internal detail") {
				t.Fatalf("isError=%v text=%q", res.IsError, text)
			}
		})
	}
}
