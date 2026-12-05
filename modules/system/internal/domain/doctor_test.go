package domain_test

import (
	"strings"
	"testing"

	"github.com/iamNanak/cutline/modules/system/api"
	"github.com/iamNanak/cutline/modules/system/internal/domain"
)

func allOK() map[string]domain.Finding {
	f := map[string]domain.Finding{}
	for _, r := range domain.Requirements() {
		f[r.Name] = domain.Finding{Found: true, Path: "/bin/" + r.Name}
	}
	return f
}

func TestEverythingPresentIsOK(t *testing.T) {
	r := domain.Evaluate(allOK(), "darwin", "arm64")
	if !r.OK || r.Platform != "darwin/arm64" || len(r.Checks) != len(domain.Requirements()) {
		t.Fatalf("report = %+v", r)
	}
	for _, c := range r.Checks {
		if c.Status != api.StatusOK || c.Fix != "" {
			t.Errorf("%s: status=%s fix=%q", c.Name, c.Status, c.Fix)
		}
	}
}

func TestMissingRequiredToolFailsWithPlatformFix(t *testing.T) {
	cases := map[string]string{
		"darwin":  "brew install ffmpeg",
		"windows": "winget install Gyan.FFmpeg",
		"linux":   "apt install ffmpeg",
	}
	for goos, want := range cases {
		t.Run(goos, func(t *testing.T) {
			f := allOK()
			delete(f, domain.FFmpeg)
			r := domain.Evaluate(f, goos, "amd64")
			c := find(t, r, domain.FFmpeg)
			if r.OK || c.Status != api.StatusMissing || !strings.Contains(c.Fix, want) {
				t.Fatalf("ok=%v check=%+v", r.OK, c)
			}
		})
	}
}

func TestMissingOptionalToolKeepsReportOK(t *testing.T) {
	f := allOK()
	delete(f, domain.Whisper)
	f[domain.WhisperModel] = domain.Finding{Err: "CUTLINE_WHISPER_MODEL is not set"}
	r := domain.Evaluate(f, "darwin", "arm64")
	if !r.OK {
		t.Fatal("optional tools must not fail the report")
	}
	if c := find(t, r, domain.WhisperModel); c.Status != api.StatusMissing || c.Detail == "" || !strings.Contains(c.Fix, "CUTLINE_WHISPER_MODEL") {
		t.Fatalf("model check = %+v", c)
	}
}

func TestFoundButBrokenIsAnError(t *testing.T) {
	f := allOK()
	f[domain.FFprobe] = domain.Finding{Found: true, Path: "/x/ffprobe", Err: "exited with code 1"}
	r := domain.Evaluate(f, "darwin", "arm64")
	if c := find(t, r, domain.FFprobe); r.OK || c.Status != api.StatusError || c.Fix == "" {
		t.Fatalf("ok=%v check=%+v", r.OK, c)
	}
}

func find(t *testing.T, r api.Report, name string) api.Check {
	t.Helper()
	for _, c := range r.Checks {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("check %s not in report", name)
	return api.Check{}
}
