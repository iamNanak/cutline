package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/iamNanak/cutline/modules/system"
	"github.com/iamNanak/cutline/pkg/bus"
	"github.com/iamNanak/cutline/pkg/config"
	"github.com/iamNanak/cutline/pkg/ops"
	"github.com/iamNanak/cutline/pkg/ops/cli"
	"github.com/iamNanak/cutline/pkg/ops/httpapi"
	"github.com/iamNanak/cutline/pkg/ops/mcpserver"
	"github.com/iamNanak/cutline/pkg/outbox"
	"github.com/iamNanak/cutline/pkg/storage"
)

// version is set at build time with -ldflags "-X main.version=…".
var version = "dev"

const program = "cutline"

// mcpInstructions is shown to the AI once per session.
const mcpInstructions = "Cutline edits video on this computer. Every tool works on local files; nothing is uploaded. " +
	"If a tool reports a missing dependency, call the doctor tool and relay its fix to the user."

type streams struct {
	in       io.Reader
	out, err io.Writer
}

// appConfig is the app-level config; each module loads its own.
type appConfig struct {
	DataDir  string
	HTTPAddr string
	LogLevel slog.Level
	system   system.Config
}

func loadConfig(l *config.Loader) appConfig {
	cfg := appConfig{
		DataDir:  l.String("DATA_DIR", defaultDataDir()),
		HTTPAddr: l.String("HTTP_ADDR", "127.0.0.1:7311"),
		system:   system.LoadConfig(l),
	}
	if err := cfg.LogLevel.UnmarshalText([]byte(l.String("LOG_LEVEL", "info"))); err != nil {
		cfg.LogLevel = slog.LevelInfo
	}
	return cfg
}

func defaultDataDir() string {
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "Cutline")
	}
	return ".cutline"
}

// registry wires every module's operations into one list. Adding a module
// means: load its config in loadConfig, construct it here, register its ops.
func registry(cfg appConfig) (*ops.Registry, error) {
	reg := ops.NewRegistry()
	sys := system.New(cfg.system, system.Deps{DataDir: cfg.DataDir})
	if err := reg.Register(sys.Operations()...); err != nil {
		return nil, err
	}
	return reg, nil
}

func run(ctx context.Context, args []string, s streams, l *config.Loader) int {
	cfg := loadConfig(l)
	if err := l.Err(); err != nil {
		fmt.Fprintf(s.err, "configuration problems:\n%v\n", err)
		return cli.ExitUsage
	}
	// Logs always go to stderr: in MCP mode stdout carries the protocol.
	log := slog.New(slog.NewTextHandler(s.err, &slog.HandlerOptions{Level: cfg.LogLevel}))
	reg, err := registry(cfg)
	if err != nil {
		fmt.Fprintln(s.err, err)
		return cli.ExitError
	}

	cmd := ""
	if len(args) > 0 {
		cmd = args[0]
	}
	switch cmd {
	case "version", "--version":
		fmt.Fprintln(s.out, program, version)
		return cli.ExitOK
	case "mcp":
		return runMCP(ctx, reg, s, log)
	case "serve":
		return runServe(ctx, reg, cfg, log)
	case "ops":
		return runOps(reg, args[1:], s)
	default:
		code := cli.Run(ctx, reg, program, args, cli.IO{Out: s.out, Err: s.err})
		if cmd == "" || cmd == "help" || cmd == "--help" || cmd == "-h" {
			fmt.Fprintf(s.out, "\nAlso:\n  %-22s %s\n  %-22s %s\n  %-22s %s\n  %-22s %s\n",
				"mcp", "run as an MCP server on stdin/stdout (for Claude Code, Codex…)",
				"serve", "run the local HTTP API at "+cfg.HTTPAddr,
				"ops schema", "print the operation catalog with JSON Schemas",
				"version", "print the version")
		}
		return code
	}
}

func runMCP(ctx context.Context, reg *ops.Registry, s streams, log *slog.Logger) int {
	server := mcpserver.New(reg, mcpserver.Info{Name: program, Version: version, Instructions: mcpInstructions}, log)
	transport := &mcp.IOTransport{Reader: io.NopCloser(s.in), Writer: nopWriteCloser{s.out}}
	if err := server.Run(ctx, transport); err != nil && ctx.Err() == nil {
		log.Error("mcp server stopped", "error", err)
		return cli.ExitError
	}
	return cli.ExitOK
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

func runServe(ctx context.Context, reg *ops.Registry, cfg appConfig, log *slog.Logger) int {
	if !isLoopbackAddr(cfg.HTTPAddr) {
		log.Error("refusing to listen on a non-local address; the API has no login yet", "addr", cfg.HTTPAddr)
		return cli.ExitUsage
	}
	db, err := storage.Open(ctx, filepath.Join(cfg.DataDir, "cutline.db"))
	if err != nil {
		log.Error("open database", "error", err)
		return cli.ExitError
	}
	defer func() {
		if err := db.Close(); err != nil {
			log.Warn("close database", "error", err)
		}
	}()
	if err := errors.Join(outbox.Migrate(ctx, db), bus.Migrate(ctx, db)); err != nil {
		log.Error("migrate", "error", err)
		return cli.ExitError
	}

	relay := &outbox.Relay{DB: db, Pub: bus.New(), Log: log}
	go func() { _ = relay.Run(ctx) }()

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpapi.Handler(reg, log),
		ReadHeaderTimeout: 10 * time.Second,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("cutline serving", "addr", "http://"+cfg.HTTPAddr, "data", cfg.DataDir, "version", version)

	select {
	case err := <-errc:
		log.Error("http server stopped", "error", err)
		return cli.ExitError
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil {
		log.Warn("shutdown", "error", err)
	}
	log.Info("cutline stopped")
	return cli.ExitOK
}

func isLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func runOps(reg *ops.Registry, args []string, s streams) int {
	if len(args) != 1 || args[0] != "schema" {
		fmt.Fprintf(s.err, "usage: %s ops schema\n", program)
		return cli.ExitUsage
	}
	b, err := catalogJSON(reg)
	if err != nil {
		fmt.Fprintln(s.err, err)
		return cli.ExitError
	}
	_, _ = s.out.Write(b)
	return cli.ExitOK
}

// catalogJSON is the operation contract written to contracts/ops.json.
func catalogJSON(reg *ops.Registry) ([]byte, error) {
	b, err := json.MarshalIndent(map[string]any{"ops": reg.Catalog()}, "", "  ")
	if err != nil {
		return nil, err
	}
	return []byte(strings.TrimRight(string(b), "\n") + "\n"), nil
}
