// Package opstest provides a small registry for testing transports.
package opstest

import (
	"context"
	"errors"
	"fmt"

	"github.com/iamNanak/cutline/pkg/ops"
)

// AddInput is the input of math.add.
type AddInput struct {
	A      int    `json:"a" jsonschema:"first number"`
	B      int    `json:"b" jsonschema:"second number"`
	Label  string `json:"label,omitempty" jsonschema:"optional label echoed back"`
	Strict bool   `json:"strict,omitempty" jsonschema:"fail when the sum is negative"`
}

// AddOutput is the output of math.add.
type AddOutput struct {
	Sum   int    `json:"sum"`
	Label string `json:"label,omitempty"`
}

// Empty is an operation input with no fields.
type Empty struct{}

// Registry returns math.add plus two failing ops (fail.missing, fail.bug).
func Registry() *ops.Registry {
	reg := ops.NewRegistry()
	err := reg.Register(
		ops.New(ops.Spec[AddOutput]{
			Name: "math.add", Title: "Add", Description: "Adds two numbers. Used to test transports.",
			ReadOnly: true, Idempotent: true,
			Format:   func(o AddOutput) string { return fmt.Sprintf("sum = %d", o.Sum) },
			ExitCode: func(o AddOutput) int { return map[bool]int{true: 3, false: 0}[o.Sum == 13] },
		}, func(_ context.Context, in AddInput) (AddOutput, error) {
			sum := in.A + in.B
			if in.Strict && sum < 0 {
				return AddOutput{}, ops.FailedPrecondition("sum %d is negative", sum)
			}
			return AddOutput{Sum: sum, Label: in.Label}, nil
		}),
		ops.New(ops.Spec[Empty]{Name: "fail.missing", Description: "Always reports a missing dependency."},
			func(context.Context, Empty) (Empty, error) {
				return Empty{}, ops.Unavailable("ffmpeg is not installed", nil)
			}),
		ops.New(ops.Spec[Empty]{Name: "fail.bug", Description: "Always fails with an internal error."},
			func(context.Context, Empty) (Empty, error) {
				return Empty{}, errors.New("secret internal detail")
			}),
	)
	if err != nil {
		panic(err)
	}
	return reg
}
