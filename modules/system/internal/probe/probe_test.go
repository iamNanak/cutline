//go:build unix

package probe

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/iamNanak/cutline/modules/system/internal/domain"
)

// fakeTool writes a tiny script that prints an ffmpeg-style version line.
func fakeTool(t *testing.T, dir, name, script string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestProbeReadsVersionsAndFiles(t *testing.T) {
	dir := t.TempDir()
	model := filepath.Join(dir, "ggml-base.en.bin")
	if err := os.WriteFile(model, make([]byte, 2<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	got := Probe(context.Background(), Paths{
		FFmpeg:       fakeTool(t, dir, "ffmpeg", `echo "ffmpeg version 7.1.1 Copyright (c) the FFmpeg developers"`),
		FFprobe:      fakeTool(t, dir, "ffprobe", `echo broken >&2; exit 1`),
		Whisper:      fakeTool(t, dir, "whisper-cli", `exit 0`),
		WhisperModel: model,
		DataDir:      filepath.Join(dir, "data"),
	})

	if f := got[domain.FFmpeg]; !f.Found || f.Version != "7.1.1" || f.Err != "" {
		t.Errorf("ffmpeg = %+v", f)
	}
	if f := got[domain.FFprobe]; !f.Found || f.Err == "" {
		t.Errorf("a failing ffprobe should be found with an error: %+v", f)
	}
	if f := got[domain.Whisper]; !f.Found {
		t.Errorf("whisper = %+v", f)
	}
	if f := got[domain.WhisperModel]; !f.Found || f.Err != "" {
		t.Errorf("model = %+v", f)
	}
	if f := got[domain.DataDir]; !f.Found || f.Err != "" {
		t.Errorf("data dir = %+v", f)
	}
}

func TestProbeReportsMissingThings(t *testing.T) {
	dir := t.TempDir()
	small := filepath.Join(dir, "tiny.bin")
	if err := os.WriteFile(small, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := Probe(context.Background(), Paths{
		FFmpeg:       "cutline-no-such-ffmpeg",
		FFprobe:      "",
		Whisper:      "cutline-no-such-whisper",
		WhisperModel: small,
		DataDir:      "",
	})
	for _, name := range []string{domain.FFmpeg, domain.FFprobe, domain.Whisper, domain.DataDir} {
		if f := got[name]; f.Found || f.Err == "" {
			t.Errorf("%s should be missing with a reason: %+v", name, f)
		}
	}
	if f := got[domain.WhisperModel]; !f.Found || f.Err == "" {
		t.Errorf("a too-small model should be flagged: %+v", f)
	}
}

func TestParseVersion(t *testing.T) {
	cases := map[string]string{
		"ffmpeg version 7.1.1 Copyright": "7.1.1",
		"ffprobe version n6.0\nmore":     "n6.0",
		"something else":                 "",
		"":                               "",
	}
	for in, want := range cases {
		if got := parseVersion(in); got != want {
			t.Errorf("parseVersion(%q) = %q, want %q", in, got, want)
		}
	}
}
