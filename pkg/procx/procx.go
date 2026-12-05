// Package procx runs outside programs (ffmpeg, whisper-cli, model sidecars)
// safely: arguments as a list (never through a shell), a timeout, cancel that
// also stops child processes, and output capped so a chatty program cannot
// fill memory.
package procx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// DefaultMaxOutput caps stdout and stderr each when Spec.MaxOutput is zero.
const DefaultMaxOutput = 1 << 20 // 1 MiB

// ErrNotFound means the program is not installed or not on PATH.
var ErrNotFound = errors.New("program not found")

// ErrTimeout means the program ran longer than Spec.Timeout.
var ErrTimeout = errors.New("program timed out")

// Spec describes one run.
type Spec struct {
	Path      string        // program name or absolute path
	Args      []string      // arguments, passed as-is (no shell)
	Dir       string        // working directory; empty = current
	Env       []string      // extra KEY=VALUE pairs on top of the parent environment
	Timeout   time.Duration // 0 = no timeout beyond ctx
	MaxOutput int           // bytes kept per stream; 0 = DefaultMaxOutput
}

// Result is what a finished run produced.
type Result struct {
	Stdout    []byte
	Stderr    []byte
	Truncated bool // true when either stream went over MaxOutput
	ExitCode  int
	Duration  time.Duration
}

// ExitError means the program ran but exited with a non-zero code.
type ExitError struct {
	Program  string
	ExitCode int
	Stderr   string // the last part of stderr, for the error message
}

func (e *ExitError) Error() string {
	msg := fmt.Sprintf("%s exited with code %d", e.Program, e.ExitCode)
	if e.Stderr != "" {
		msg += ": " + e.Stderr
	}
	return msg
}

// Run starts the program, waits for it, and returns its output.
func Run(ctx context.Context, s Spec) (Result, error) {
	path, err := exec.LookPath(s.Path)
	if err != nil {
		return Result{}, fmt.Errorf("%w: %s", ErrNotFound, s.Path)
	}
	if s.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, s.Timeout)
		defer cancel()
	}
	max := s.MaxOutput
	if max <= 0 {
		max = DefaultMaxOutput
	}

	cmd := exec.CommandContext(ctx, path, s.Args...)
	cmd.Dir = s.Dir
	if len(s.Env) > 0 {
		cmd.Env = append(cmd.Environ(), s.Env...)
	}
	stdout, stderr := &capped{max: max}, &capped{max: max}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	killGroup(cmd)
	cmd.WaitDelay = 2 * time.Second

	start := time.Now()
	runErr := cmd.Run()
	res := Result{
		Stdout:    stdout.buf.Bytes(),
		Stderr:    stderr.buf.Bytes(),
		Truncated: stdout.over || stderr.over,
		ExitCode:  cmd.ProcessState.ExitCode(),
		Duration:  time.Since(start),
	}
	return res, classify(ctx, s.Path, runErr, res)
}

func classify(ctx context.Context, program string, runErr error, res Result) error {
	if runErr == nil {
		return nil
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%w: %s after %s", ErrTimeout, program, res.Duration.Round(time.Millisecond))
	}
	if ctx.Err() != nil {
		return fmt.Errorf("%s: %w", program, ctx.Err())
	}
	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) {
		return &ExitError{Program: program, ExitCode: res.ExitCode, Stderr: tail(res.Stderr, 500)}
	}
	return fmt.Errorf("%s: %w", program, runErr)
}

func tail(b []byte, n int) string {
	s := strings.TrimSpace(string(b))
	if len(s) > n {
		s = "…" + s[len(s)-n:]
	}
	return s
}

// capped keeps the first max bytes written and drops the rest.
type capped struct {
	buf  bytes.Buffer
	max  int
	over bool
}

func (c *capped) Write(p []byte) (int, error) {
	room := c.max - c.buf.Len()
	if room <= 0 {
		c.over = c.over || len(p) > 0
		return len(p), nil
	}
	if len(p) > room {
		c.buf.Write(p[:room])
		c.over = true
		return len(p), nil
	}
	return c.buf.Write(p)
}
