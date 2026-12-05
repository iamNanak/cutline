//go:build unix

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/iamNanak/cutline/modules/system/api"
	"github.com/iamNanak/cutline/pkg/config"
	"github.com/iamNanak/cutline/pkg/ops/httpapi"
)

var update = flag.Bool("update", false, "rewrite contracts/ops.json from the registry")

// testEnv points every tool at small fake programs so doctor is predictable.
func testEnv(t *testing.T) map[string]string {
	t.Helper()
	dir := t.TempDir()
	tool := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	model := filepath.Join(dir, "model.bin")
	if err := os.WriteFile(model, make([]byte, 2<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	return map[string]string{
		"CUTLINE_DATA_DIR":      filepath.Join(dir, "data"),
		"CUTLINE_FFMPEG_PATH":   tool("ffmpeg", `echo "ffmpeg version 7.1 test"`),
		"CUTLINE_FFPROBE_PATH":  tool("ffprobe", `echo "ffprobe version 7.1 test"`),
		"CUTLINE_WHISPER_PATH":  tool("whisper-cli", `exit 0`),
		"CUTLINE_WHISPER_MODEL": model,
	}
}

func testConfig(t *testing.T, env map[string]string) appConfig {
	t.Helper()
	l := config.FromMap(env)
	cfg := loadConfig(l)
	if err := l.Err(); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func runCLI(t *testing.T, env map[string]string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(context.Background(), args, streams{in: strings.NewReader(""), out: &out, err: &errOut}, config.FromMap(env))
	return code, out.String(), errOut.String()
}

// connectMCP runs `cutline mcp` over real stdin/stdout pipes and connects a client.
func connectMCP(t *testing.T, env map[string]string) *mcp.ClientSession {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	clientToServer, serverIn := io.Pipe()
	serverOut, serverToClient := io.Pipe()
	done := make(chan int, 1)
	go func() {
		done <- run(ctx, []string{"mcp"}, streams{in: clientToServer, out: serverToClient, err: io.Discard}, config.FromMap(env))
	}()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil)
	cs, err := client.Connect(ctx, &mcp.IOTransport{Reader: serverOut, Writer: serverIn}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cs.Close()
		cancel()
		_ = serverToClient.Close()
		<-done
	})
	return cs
}

func TestDoctorAnswersTheSameOnEverySurface(t *testing.T) {
	env := testEnv(t)

	// CLI
	code, out, errOut := runCLI(t, env, "doctor", "--json")
	if code != 0 {
		t.Fatalf("cli exit %d: %s", code, errOut)
	}
	var fromCLI api.Report
	if err := json.Unmarshal([]byte(out), &fromCLI); err != nil {
		t.Fatalf("cli output: %v\n%s", err, out)
	}

	// MCP over stdio
	res, err := connectMCP(t, env).CallTool(context.Background(), &mcp.CallToolParams{Name: "doctor"})
	if err != nil || res.IsError {
		t.Fatalf("mcp doctor: err=%v result=%+v", err, res)
	}
	var fromMCP api.Report
	if err := json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &fromMCP); err != nil {
		t.Fatal(err)
	}

	// HTTP
	reg, err := registry(testConfig(t, env))
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/ops/doctor", nil)
	req.Host = "127.0.0.1:7311"
	rec := httptest.NewRecorder()
	httpapi.Handler(reg, nil).ServeHTTP(rec, req)
	var fromHTTP struct{ Result api.Report }
	if err := json.Unmarshal(rec.Body.Bytes(), &fromHTTP); err != nil || rec.Code != 200 {
		t.Fatalf("http %d: %s", rec.Code, rec.Body)
	}

	for name, r := range map[string]api.Report{"cli": fromCLI, "mcp": fromMCP, "http": fromHTTP.Result} {
		if !r.OK || len(r.Checks) != 5 {
			t.Errorf("%s report: ok=%v checks=%d", name, r.OK, len(r.Checks))
		}
		if r.Checks[0].Name != "ffmpeg" || r.Checks[0].Version != "7.1" {
			t.Errorf("%s first check = %+v", name, r.Checks[0])
		}
	}
}

func TestDoctorFailsWhenRequiredToolIsMissing(t *testing.T) {
	env := testEnv(t)
	env["CUTLINE_FFMPEG_PATH"] = "cutline-no-such-ffmpeg"
	code, out, _ := runCLI(t, env, "doctor")
	if code != 1 || !strings.Contains(out, "✗ ffmpeg") || !strings.Contains(out, "fix:") {
		t.Fatalf("exit=%d output:\n%s", code, out)
	}
}

func TestEverySurfaceListsEveryOperation(t *testing.T) {
	env := testEnv(t)
	reg, err := registry(testConfig(t, env))
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, op := range reg.All() {
		want = append(want, op.ToolName())
	}
	sort.Strings(want)

	tools, err := connectMCP(t, env).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, tool := range tools.Tools {
		got = append(got, tool.Name)
	}
	sort.Strings(got)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("mcp tools %v, registry %v", got, want)
	}

	_, help, _ := runCLI(t, env, "help")
	for _, op := range reg.All() {
		if !strings.Contains(help, strings.Join(op.Command(), " ")) {
			t.Errorf("cli help is missing %s", op.Name)
		}
	}
}

// TestContractIsUpToDate keeps contracts/ops.json (what the UI's TypeScript
// types and the docs are generated from) in step with the code.
// Regenerate with: go test ./cmd/cutline -run TestContractIsUpToDate -update
func TestContractIsUpToDate(t *testing.T) {
	reg, err := registry(testConfig(t, testEnv(t)))
	if err != nil {
		t.Fatal(err)
	}
	got, err := catalogJSON(reg)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("..", "..", "contracts", "ops.json")
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update to create it)", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("contracts/ops.json is stale: run `make contracts` and commit the result")
	}
}

func TestVersionAndUnknownCommand(t *testing.T) {
	env := testEnv(t)
	if code, out, _ := runCLI(t, env, "version"); code != 0 || !strings.HasPrefix(out, "cutline ") {
		t.Fatalf("version: %d %q", code, out)
	}
	if code, _, _ := runCLI(t, env, "frobnicate"); code != 2 {
		t.Fatalf("unknown command exit = %d, want 2", code)
	}
}

func TestConfigErrorsStopStartup(t *testing.T) {
	env := testEnv(t)
	env["CUTLINE_LOG_LEVEL"] = "loud"
	env["CUTLINE_DATA_DIR"] = filepath.Join(t.TempDir(), "d")
	if code, _, _ := runCLI(t, env, "version"); code != 0 {
		t.Fatalf("an unknown log level falls back to info, got exit %d", code)
	}
}

func TestServeRefusesNonLocalAddress(t *testing.T) {
	env := testEnv(t)
	env["CUTLINE_HTTP_ADDR"] = "0.0.0.0:7311"
	if code, _, _ := runCLI(t, env, "serve"); code != 2 {
		t.Fatalf("serve on 0.0.0.0 must be refused, got exit %d", code)
	}
}
