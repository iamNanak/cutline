package ops_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/iamNanak/cutline/pkg/ops"
	"github.com/iamNanak/cutline/pkg/ops/opstest"
)

func TestSchemasAreInferredFromTypes(t *testing.T) {
	op, ok := opstest.Registry().Get("math.add")
	if !ok {
		t.Fatal("math.add missing")
	}
	a := op.InputSchema.Properties["a"]
	if a == nil || a.Type != "integer" || a.Description != "first number" {
		t.Fatalf("property a = %+v; want integer with description", a)
	}
	if op.ToolName() != "math_add" || len(op.Command()) != 2 {
		t.Fatalf("tool=%s command=%v", op.ToolName(), op.Command())
	}
}

func TestInvokeValidatesInput(t *testing.T) {
	op, _ := opstest.Registry().Get("math.add")
	ctx := context.Background()

	out, err := op.Invoke(ctx, json.RawMessage(`{"a":2,"b":3}`))
	if err != nil || out.(opstest.AddOutput).Sum != 5 {
		t.Fatalf("out=%v err=%v", out, err)
	}
	for name, raw := range map[string]string{
		"wrong type":    `{"a":"two","b":3}`,
		"unknown field": `{"a":1,"b":2,"c":3}`,
		"not json":      `{a:1`,
		"not an object": `[1,2]`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := op.Invoke(ctx, json.RawMessage(raw)); ops.CodeOf(err) != ops.CodeInvalidInput {
				t.Fatalf("want invalid_input, got %v", err)
			}
		})
	}
}

func TestEmptyInputMeansEmptyObject(t *testing.T) {
	reg := opstest.Registry()
	// An op without required fields accepts no input at all.
	missing, _ := reg.Get("fail.missing")
	if _, err := missing.Invoke(context.Background(), nil); ops.CodeOf(err) != ops.CodeUnavailable {
		t.Fatalf("empty input should reach the op, got %v", err)
	}
	// Fields without omitempty are required, and the schema says so.
	add, _ := reg.Get("math.add")
	if _, err := add.Invoke(context.Background(), nil); ops.CodeOf(err) != ops.CodeInvalidInput {
		t.Fatalf("missing required fields should be invalid_input, got %v", err)
	}
}

func TestRegistryRejectsDuplicates(t *testing.T) {
	reg := opstest.Registry()
	op, _ := reg.Get("math.add")
	if err := reg.Register(op); err == nil {
		t.Fatal("want duplicate error")
	}
}

func TestNewPanicsOnProgrammingMistakes(t *testing.T) {
	type in struct{}
	run := func(context.Context, in) (in, error) { return in{}, nil }
	cases := map[string]func(){
		"bad name":       func() { ops.New(ops.Spec[in]{Name: "Bad Name", Description: "x"}, run) },
		"no description": func() { ops.New(ops.Spec[in]{Name: "ok"}, run) },
		"non-object input": func() {
			ops.New(ops.Spec[in]{Name: "ok", Description: "x"}, func(context.Context, int) (in, error) { return in{}, nil })
		},
	}
	for name, f := range cases {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("want panic")
				}
			}()
			f()
		})
	}
}

func TestErrorsHidePrivateDetails(t *testing.T) {
	op, _ := opstest.Registry().Get("fail.bug")
	_, err := op.Invoke(context.Background(), nil)
	if ops.CodeOf(err) != ops.CodeInternal || ops.PublicMessage(err) != "internal error" {
		t.Fatalf("code=%s msg=%q", ops.CodeOf(err), ops.PublicMessage(err))
	}
}

func TestCatalogDescribesEveryOp(t *testing.T) {
	cat := opstest.Registry().Catalog()
	if len(cat) != 3 || cat[0].Name != "math.add" || cat[0].Tool != "math_add" || cat[0].Command != "math add" || !cat[0].ReadOnly {
		t.Fatalf("catalog = %+v", cat[0])
	}
}
