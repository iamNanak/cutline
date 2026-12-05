//go:build unix

package procx_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/iamNanak/cutline/pkg/procx"
)

func TestRunCapturesOutput(t *testing.T) {
	res, err := procx.Run(context.Background(), procx.Spec{Path: "sh", Args: []string{"-c", "printf hello; printf oops >&2"}})
	if err != nil {
		t.Fatal(err)
	}
	if string(res.Stdout) != "hello" || string(res.Stderr) != "oops" || res.ExitCode != 0 {
		t.Fatalf("got stdout=%q stderr=%q code=%d", res.Stdout, res.Stderr, res.ExitCode)
	}
}

func TestRunPassesArgsWithoutAShell(t *testing.T) {
	// A shell would expand $HOME and run the second command; a list must not.
	res, err := procx.Run(context.Background(), procx.Spec{Path: "echo", Args: []string{"$HOME; echo injected"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(res.Stdout)); got != "$HOME; echo injected" {
		t.Fatalf("argument was interpreted: %q", got)
	}
}

func TestRunReportsMissingProgram(t *testing.T) {
	_, err := procx.Run(context.Background(), procx.Spec{Path: "cutline-no-such-program"})
	if !errors.Is(err, procx.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestRunReportsExitCodeAndStderr(t *testing.T) {
	res, err := procx.Run(context.Background(), procx.Spec{Path: "sh", Args: []string{"-c", "echo bad input >&2; exit 3"}})
	var exitErr *procx.ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("want *ExitError, got %v", err)
	}
	if exitErr.ExitCode != 3 || res.ExitCode != 3 || !strings.Contains(exitErr.Error(), "bad input") {
		t.Fatalf("unexpected error: %v (code %d)", exitErr, res.ExitCode)
	}
}

func TestRunTimesOutAndKillsChildren(t *testing.T) {
	start := time.Now()
	// The shell starts a child sleep; the timeout must stop both.
	_, err := procx.Run(context.Background(), procx.Spec{
		Path:    "sh",
		Args:    []string{"-c", "sleep 30 & wait"},
		Timeout: 200 * time.Millisecond,
	})
	if !errors.Is(err, procx.ErrTimeout) {
		t.Fatalf("want ErrTimeout, got %v", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("run did not stop promptly: %v", took)
	}
}

func TestRunCapsOutput(t *testing.T) {
	res, err := procx.Run(context.Background(), procx.Spec{
		Path:      "sh",
		Args:      []string{"-c", "head -c 5000 /dev/zero"},
		MaxOutput: 1000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Stdout) != 1000 || !res.Truncated {
		t.Fatalf("got %d bytes, truncated=%v; want 1000, true", len(res.Stdout), res.Truncated)
	}
}

func TestRunStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	_, err := procx.Run(ctx, procx.Spec{Path: "sleep", Args: []string{"30"}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
}
