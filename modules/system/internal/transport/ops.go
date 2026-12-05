// Package transport defines the system module's operations. It only adapts
// between the ops registry and the module's probe + domain packages.
package transport

import (
	"context"
	"fmt"
	"runtime"
	"strings"

	"github.com/iamNanak/cutline/modules/system/api"
	"github.com/iamNanak/cutline/modules/system/internal/domain"
	"github.com/iamNanak/cutline/modules/system/internal/probe"
	"github.com/iamNanak/cutline/pkg/ops"
)

// DoctorInput takes no arguments.
type DoctorInput struct{}

// Doctor returns the "doctor" operation.
func Doctor(paths probe.Paths) *ops.Op {
	return ops.New(ops.Spec[api.Report]{
		Name:  "doctor",
		Title: "Check the setup",
		Description: "Checks that this computer has what Cutline needs (ffmpeg, ffprobe, a writable data folder, " +
			"and optionally whisper-cli with a speech model) and says how to fix anything missing. " +
			"Run it first when an edit fails or when the user asks whether their setup is OK.",
		ReadOnly:   true,
		Idempotent: true,
		Format:     FormatReport,
		ExitCode: func(r api.Report) int {
			if r.OK {
				return 0
			}
			return 1
		},
	}, func(ctx context.Context, _ DoctorInput) (api.Report, error) {
		return domain.Evaluate(probe.Probe(ctx, paths), runtime.GOOS, runtime.GOARCH), nil
	})
}

// FormatReport renders the report for the terminal.
func FormatReport(r api.Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Cutline doctor (%s)\n\n", r.Platform)
	for _, c := range r.Checks {
		mark := "✓"
		if c.Status != api.StatusOK {
			mark = "✗"
			if !c.Required {
				mark = "!"
			}
		}
		line := fmt.Sprintf("%s %-14s %s", mark, c.Name, c.Status)
		if c.Version != "" {
			line += " " + c.Version
		}
		if c.Path != "" && c.Status == api.StatusOK {
			line += "  (" + c.Path + ")"
		}
		b.WriteString(line + "\n")
		if c.Status != api.StatusOK {
			if c.Detail != "" {
				fmt.Fprintf(&b, "    why: %s\n", c.Detail)
			}
			fmt.Fprintf(&b, "    needed for: %s\n    fix: %s\n", c.Purpose, c.Fix)
		}
	}
	if r.OK {
		b.WriteString("\nReady to edit.")
	} else {
		b.WriteString("\nNot ready: fix the ✗ items above. (! items are optional.)")
	}
	return b.String()
}
