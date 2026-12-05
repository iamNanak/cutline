// Package system is the system module's entry point: its config and the
// constructor main uses to wire it. Other modules must not import this
// package; they use modules/system/api.
//
// The module checks the computer's setup (the "doctor" operation).
package system

import (
	"github.com/iamNanak/cutline/modules/system/internal/probe"
	"github.com/iamNanak/cutline/modules/system/internal/transport"
	"github.com/iamNanak/cutline/pkg/config"
	"github.com/iamNanak/cutline/pkg/ops"
)

// Config is this module's settings.
type Config struct {
	FFmpegPath   string // CUTLINE_FFMPEG_PATH, default "ffmpeg"
	FFprobePath  string // CUTLINE_FFPROBE_PATH, default "ffprobe"
	WhisperPath  string // CUTLINE_WHISPER_PATH, default "whisper-cli"
	WhisperModel string // CUTLINE_WHISPER_MODEL, no default
}

// LoadConfig reads the module's settings. Problems are collected in l.
func LoadConfig(l *config.Loader) Config {
	return Config{
		FFmpegPath:   l.String("FFMPEG_PATH", "ffmpeg"),
		FFprobePath:  l.String("FFPROBE_PATH", "ffprobe"),
		WhisperPath:  l.String("WHISPER_PATH", "whisper-cli"),
		WhisperModel: l.String("WHISPER_MODEL", ""),
	}
}

// Deps are things the module needs from the app.
type Deps struct {
	DataDir string // the app's data folder, checked by doctor
}

// Module is the wired system module.
type Module struct {
	ops []*ops.Op
}

// New wires the module.
func New(cfg Config, deps Deps) *Module {
	paths := probe.Paths{
		FFmpeg: cfg.FFmpegPath, FFprobe: cfg.FFprobePath,
		Whisper: cfg.WhisperPath, WhisperModel: cfg.WhisperModel,
		DataDir: deps.DataDir,
	}
	return &Module{ops: []*ops.Op{transport.Doctor(paths)}}
}

// Operations returns the module's operations for the registry.
func (m *Module) Operations() []*ops.Op { return m.ops }
