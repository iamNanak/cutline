// Package domain holds the doctor's rules: which requirements exist, which
// are required, and how to fix each one on each operating system. It is pure:
// it receives what the probe found and returns a report, so every rule can be
// tested without touching the computer.
package domain

import (
	"github.com/iamNanak/cutline/modules/system/api"
)

// Requirement IDs.
const (
	FFmpeg       = "ffmpeg"
	FFprobe      = "ffprobe"
	Whisper      = "whisper-cli"
	WhisperModel = "whisper model"
	DataDir      = "data folder"
)

// Requirement is one thing Cutline needs.
type Requirement struct {
	Name     string
	Purpose  string
	Required bool
}

// Requirements lists everything the doctor checks, in display order.
func Requirements() []Requirement {
	return []Requirement{
		{FFmpeg, "cuts, joins and renders video", true},
		{FFprobe, "reads video length, size and streams", true},
		{DataDir, "stores projects, caches and the local database", true},
		{Whisper, "turns speech into a word-by-word transcript (captions, edit by text)", false},
		{WhisperModel, "the speech model whisper-cli uses", false},
	}
}

// Finding is what the probe saw for one requirement.
type Finding struct {
	Found   bool
	Path    string
	Version string
	Err     string // set when it was found but failed to run or open
}

// Evaluate turns findings into a report. A requirement with no finding counts
// as missing.
func Evaluate(findings map[string]Finding, goos, goarch string) api.Report {
	r := api.Report{OK: true, Platform: goos + "/" + goarch}
	for _, req := range Requirements() {
		f := findings[req.Name]
		c := api.Check{Name: req.Name, Purpose: req.Purpose, Required: req.Required, Path: f.Path, Version: f.Version}
		switch {
		case f.Found && f.Err == "":
			c.Status = api.StatusOK
		case f.Found:
			c.Status, c.Detail, c.Fix = api.StatusError, f.Err, fix(req.Name, goos)
		default:
			c.Status, c.Detail, c.Fix = api.StatusMissing, f.Err, fix(req.Name, goos)
		}
		if req.Required && c.Status != api.StatusOK {
			r.OK = false
		}
		r.Checks = append(r.Checks, c)
	}
	return r
}

func fix(name, goos string) string {
	switch name {
	case FFmpeg, FFprobe:
		install := map[string]string{
			"darwin":  "brew install ffmpeg",
			"windows": "winget install Gyan.FFmpeg",
		}[goos]
		if install == "" {
			install = "install ffmpeg with your package manager (e.g. sudo apt install ffmpeg)"
		}
		return install + "; or point CUTLINE_FFMPEG_PATH / CUTLINE_FFPROBE_PATH at your own build"
	case Whisper:
		if goos == "darwin" {
			return "brew install whisper-cpp; or set CUTLINE_WHISPER_PATH to whisper-cli"
		}
		return "build whisper.cpp (https://github.com/ggml-org/whisper.cpp) and set CUTLINE_WHISPER_PATH to whisper-cli"
	case WhisperModel:
		return "download a model such as ggml-base.en.bin from https://huggingface.co/ggerganov/whisper.cpp and set CUTLINE_WHISPER_MODEL to its path"
	case DataDir:
		return "make sure the folder is writable, or set CUTLINE_DATA_DIR to one that is"
	}
	return ""
}
