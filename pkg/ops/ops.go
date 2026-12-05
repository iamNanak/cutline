// Package ops is the single list of things Cutline can do.
//
// An Op is defined once: a name, a description, a typed input and output,
// and a run function. The transports (MCP for Claude/Codex, the CLI, the HTTP
// API for the editor UI, and later the built-in chat) are generated from the
// same Registry, so they can never drift apart. Input and output JSON Schemas
// are inferred from the Go types; struct field tags `jsonschema:"..."`
// become the descriptions the AI reads.
package ops

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
)

// Spec describes an operation.
type Spec[Out any] struct {
	// Name is dotted lowercase, e.g. "doctor" or "timeline.edit". It becomes
	// the MCP tool "timeline_edit", the CLI command "timeline edit" and the
	// HTTP route POST /v1/ops/timeline.edit.
	Name        string
	Title       string // short human title
	Description string // what it does and when to use it; the AI reads this
	ReadOnly    bool   // never changes anything
	Destructive bool   // may delete or overwrite user data
	Idempotent  bool   // repeating the call with the same input has no extra effect
	// Format renders the output for people in the CLI. Optional; JSON otherwise.
	Format func(Out) string
	// ExitCode lets the CLI signal a bad outcome that is not an error (e.g.
	// doctor found problems). Optional; 0 otherwise.
	ExitCode func(Out) int
}

// Op is a registered operation, with its types erased so transports can treat
// every operation the same way.
type Op struct {
	Name, Title, Description          string
	ReadOnly, Destructive, Idempotent bool
	InputSchema, OutputSchema         *jsonschema.Schema

	input    *jsonschema.Resolved
	invoke   func(ctx context.Context, raw json.RawMessage) (any, error)
	format   func(any) string
	exitCode func(any) int
}

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`)

// New builds an Op from typed input and output. In and Out must be structs
// (JSON objects). It panics on a programming mistake (bad name, a type that
// cannot be described as JSON Schema), so a broken op fails at startup and in
// tests, never in front of a user.
func New[In, Out any](spec Spec[Out], run func(ctx context.Context, in In) (Out, error)) *Op {
	if !namePattern.MatchString(spec.Name) {
		panic(fmt.Sprintf("ops: invalid name %q (want dotted lowercase like timeline.edit)", spec.Name))
	}
	if spec.Description == "" {
		panic(fmt.Sprintf("ops: %s needs a description", spec.Name))
	}
	in := mustObjectSchema[In](spec.Name, "input")
	out := mustObjectSchema[Out](spec.Name, "output")
	resolved, err := in.Resolve(nil)
	if err != nil {
		panic(fmt.Sprintf("ops: %s input schema: %v", spec.Name, err))
	}
	op := &Op{
		Name: spec.Name, Title: spec.Title, Description: spec.Description,
		ReadOnly: spec.ReadOnly, Destructive: spec.Destructive, Idempotent: spec.Idempotent,
		InputSchema: in, OutputSchema: out, input: resolved,
	}
	op.invoke = func(ctx context.Context, raw json.RawMessage) (any, error) {
		var input In
		if err := decodeStrict(raw, &input); err != nil {
			return nil, Invalid(err.Error())
		}
		return run(ctx, input)
	}
	if spec.Format != nil {
		op.format = func(v any) string { return spec.Format(v.(Out)) }
	}
	if spec.ExitCode != nil {
		op.exitCode = func(v any) int { return spec.ExitCode(v.(Out)) }
	}
	return op
}

func mustObjectSchema[T any](name, which string) *jsonschema.Schema {
	s, err := jsonschema.For[T](nil)
	if err != nil {
		panic(fmt.Sprintf("ops: %s %s schema: %v", name, which, err))
	}
	if s.Type != "object" {
		panic(fmt.Sprintf("ops: %s %s must be a struct, got schema type %q", name, which, s.Type))
	}
	return s
}

// Invoke validates raw JSON input against the input schema, runs the
// operation and returns its output. Empty input means "{}".
func (o *Op) Invoke(ctx context.Context, raw json.RawMessage) (any, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		raw = json.RawMessage(`{}`)
	}
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return nil, Invalid("input is not valid JSON: " + err.Error())
	}
	if err := o.input.Validate(generic); err != nil {
		return nil, Invalid(err.Error())
	}
	return o.invoke(ctx, raw)
}

// Format renders an output for people; ok is false when the op has no formatter.
func (o *Op) Format(out any) (text string, ok bool) {
	if o.format == nil {
		return "", false
	}
	return o.format(out), true
}

// ExitCode returns the CLI exit code for a successful output.
func (o *Op) ExitCode(out any) int {
	if o.exitCode == nil {
		return 0
	}
	return o.exitCode(out)
}

// ToolName is the MCP tool name ("timeline.edit" → "timeline_edit").
func (o *Op) ToolName() string { return strings.ReplaceAll(o.Name, ".", "_") }

// Command is the CLI path ("timeline.edit" → ["timeline", "edit"]).
func (o *Op) Command() []string { return strings.Split(o.Name, ".") }

func decodeStrict(raw json.RawMessage, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// Registry holds every operation, in registration order.
type Registry struct {
	list   []*Op
	byName map[string]*Op
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry { return &Registry{byName: map[string]*Op{}} }

// Register adds operations. A duplicate name is a programming mistake and
// returns an error so main can refuse to start.
func (r *Registry) Register(ops ...*Op) error {
	for _, o := range ops {
		if _, dup := r.byName[o.Name]; dup {
			return fmt.Errorf("ops: %q registered twice", o.Name)
		}
		r.byName[o.Name] = o
		r.list = append(r.list, o)
	}
	return nil
}

// All returns every operation in registration order.
func (r *Registry) All() []*Op { return append([]*Op(nil), r.list...) }

// Get returns an operation by its dotted name.
func (r *Registry) Get(name string) (*Op, bool) {
	o, ok := r.byName[name]
	return o, ok
}

// Descriptor is the public description of one operation: the contract the
// UI's TypeScript types and the docs are generated from.
type Descriptor struct {
	Name         string             `json:"name"`
	Tool         string             `json:"tool"`
	Command      string             `json:"command"`
	Title        string             `json:"title,omitempty"`
	Description  string             `json:"description"`
	ReadOnly     bool               `json:"readOnly"`
	Destructive  bool               `json:"destructive"`
	Idempotent   bool               `json:"idempotent"`
	InputSchema  *jsonschema.Schema `json:"inputSchema"`
	OutputSchema *jsonschema.Schema `json:"outputSchema"`
}

// Catalog describes every operation, for docs, the UI and contract checks.
func (r *Registry) Catalog() []Descriptor {
	out := make([]Descriptor, 0, len(r.list))
	for _, o := range r.list {
		out = append(out, Descriptor{
			Name: o.Name, Tool: o.ToolName(), Command: strings.Join(o.Command(), " "),
			Title: o.Title, Description: o.Description,
			ReadOnly: o.ReadOnly, Destructive: o.Destructive, Idempotent: o.Idempotent,
			InputSchema: o.InputSchema, OutputSchema: o.OutputSchema,
		})
	}
	return out
}
