// Package probe looks at the computer: it finds programs, asks them for their
// version, and checks files and folders. It reports facts as domain.Findings
// and leaves every judgement to the domain package.
package probe

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/iamNanak/cutline/modules/system/internal/domain"
	"github.com/iamNanak/cutline/pkg/procx"
)

// Paths says where to look.
type Paths struct {
	FFmpeg, FFprobe, Whisper string // program names or absolute paths
	WhisperModel             string // file path; empty = not configured
	DataDir                  string
}

// Probe gathers findings for every requirement. Checks run one after another;
// they are quick (each program gets a short timeout).
func Probe(ctx context.Context, p Paths) map[string]domain.Finding {
	return map[string]domain.Finding{
		domain.FFmpeg:       versioned(ctx, p.FFmpeg),
		domain.FFprobe:      versioned(ctx, p.FFprobe),
		domain.Whisper:      located(p.Whisper),
		domain.WhisperModel: modelFile(p.WhisperModel),
		domain.DataDir:      writableDir(p.DataDir),
	}
}

// versioned finds an ffmpeg-style program and reads "<name> version X …".
func versioned(ctx context.Context, program string) domain.Finding {
	f := located(program)
	if !f.Found {
		return f
	}
	res, err := procx.Run(ctx, procx.Spec{Path: f.Path, Args: []string{"-hide_banner", "-version"}, Timeout: 10 * time.Second, MaxOutput: 64 << 10})
	if err != nil {
		f.Err = err.Error()
		return f
	}
	f.Version = parseVersion(string(res.Stdout))
	return f
}

// parseVersion reads the version from the first line, e.g.
// "ffmpeg version 7.1.1 Copyright (c) …" → "7.1.1".
func parseVersion(out string) string {
	line, _, _ := strings.Cut(out, "\n")
	fields := strings.Fields(line)
	for i := 0; i+1 < len(fields); i++ {
		if fields[i] == "version" {
			return fields[i+1]
		}
	}
	return ""
}

// located only checks that a program can be found.
func located(program string) domain.Finding {
	if program == "" {
		return domain.Finding{Err: "no program configured"}
	}
	path, err := execLookPath(program)
	if err != nil {
		return domain.Finding{Err: fmt.Sprintf("%s not found on PATH", program)}
	}
	return domain.Finding{Found: true, Path: path}
}

func modelFile(path string) domain.Finding {
	if path == "" {
		return domain.Finding{Err: "CUTLINE_WHISPER_MODEL is not set"}
	}
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return domain.Finding{Err: "no file at " + path}
	case err != nil:
		return domain.Finding{Found: true, Path: path, Err: err.Error()}
	case info.IsDir():
		return domain.Finding{Found: true, Path: path, Err: "is a folder, not a model file"}
	case info.Size() < 1<<20:
		return domain.Finding{Found: true, Path: path, Err: "file is too small to be a whisper model"}
	}
	return domain.Finding{Found: true, Path: path}
}

func writableDir(dir string) domain.Finding {
	if dir == "" {
		return domain.Finding{Err: "no data folder configured"}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return domain.Finding{Err: err.Error(), Path: dir}
	}
	f, err := os.CreateTemp(dir, ".doctor-*")
	if err != nil {
		return domain.Finding{Found: true, Path: dir, Err: "not writable: " + err.Error()}
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	abs, _ := filepath.Abs(dir)
	return domain.Finding{Found: true, Path: abs}
}
