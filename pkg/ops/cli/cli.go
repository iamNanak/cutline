// Package cli exposes an ops.Registry as terminal commands:
//
//	cutline <command words…> [--field value …] [--input JSON|@file] [--json]
//
// "timeline.edit" becomes "cutline timeline edit". Top-level string, number,
// integer and boolean input fields become flags (camelCase or kebab-case);
// anything richer goes through --input. Output is the op's human format, or
// JSON with --json.
package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/iamNanak/cutline/pkg/ops"
)

// Exit codes.
const (
	ExitOK    = 0
	ExitError = 1 // the operation failed
	ExitUsage = 2 // bad command or input
)

// IO is where the CLI reads files and writes output; tests swap it.
type IO struct {
	Out, Err io.Writer
	ReadFile func(string) ([]byte, error)
}

// Run executes args (without the program name) and returns the exit code.
func Run(ctx context.Context, reg *ops.Registry, program string, args []string, io IO) int {
	if io.ReadFile == nil {
		io.ReadFile = os.ReadFile
	}
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		printCommands(reg, program, io.Out)
		return ExitOK
	}
	op, rest := match(reg, args)
	if op == nil {
		fmt.Fprintf(io.Err, "unknown command %q; run `%s help` for the list\n", strings.Join(args, " "), program)
		return ExitUsage
	}
	if slices.Contains(rest, "--help") || slices.Contains(rest, "-h") {
		printOpHelp(op, program, io.Out)
		return ExitOK
	}
	input, asJSON, err := parseFlags(op, rest, io.ReadFile)
	if err != nil {
		fmt.Fprintf(io.Err, "%v\nrun `%s %s --help` for usage\n", err, program, strings.Join(op.Command(), " "))
		return ExitUsage
	}
	out, err := op.Invoke(ctx, input)
	if err != nil {
		fmt.Fprintf(io.Err, "error (%s): %s\n", ops.CodeOf(err), ops.PublicMessage(err))
		if ops.CodeOf(err) == ops.CodeInvalidInput {
			return ExitUsage
		}
		return ExitError
	}
	if text, ok := op.Format(out); ok && !asJSON {
		fmt.Fprintln(io.Out, text)
	} else {
		enc := json.NewEncoder(io.Out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(out); err != nil {
			return ExitError
		}
	}
	return op.ExitCode(out)
}

// match finds the op whose command words are the longest prefix of args.
func match(reg *ops.Registry, args []string) (*ops.Op, []string) {
	var best *ops.Op
	for _, o := range reg.All() {
		words := o.Command()
		if len(words) <= len(args) && slices.Equal(words, args[:len(words)]) {
			if best == nil || len(words) > len(best.Command()) {
				best = o
			}
		}
	}
	if best == nil {
		return nil, nil
	}
	return best, args[len(best.Command()):]
}

func parseFlags(op *ops.Op, args []string, readFile func(string) ([]byte, error)) (json.RawMessage, bool, error) {
	fields := map[string]any{}
	asJSON := false
	var base map[string]any
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "--") {
			return nil, false, fmt.Errorf("unexpected argument %q", arg)
		}
		name, value, hasValue := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
		switch name {
		case "json":
			asJSON = true
			continue
		case "input":
			if !hasValue {
				if i+1 >= len(args) {
					return nil, false, fmt.Errorf("--input needs a JSON value or @file")
				}
				i++
				value = args[i]
			}
			m, err := readInput(value, readFile)
			if err != nil {
				return nil, false, err
			}
			base = m
			continue
		}
		prop, kind := property(op.InputSchema, name)
		if prop == "" {
			return nil, false, fmt.Errorf("unknown flag --%s", name)
		}
		if !hasValue {
			if kind == "boolean" {
				fields[prop] = true
				continue
			}
			if i+1 >= len(args) {
				return nil, false, fmt.Errorf("--%s needs a value", name)
			}
			i++
			value = args[i]
		}
		v, err := convert(kind, value)
		if err != nil {
			return nil, false, fmt.Errorf("--%s: %w", name, err)
		}
		fields[prop] = v
	}
	if base == nil {
		base = map[string]any{}
	}
	for k, v := range fields { // flags win over --input
		base[k] = v
	}
	raw, err := json.Marshal(base)
	return raw, asJSON, err
}

func readInput(value string, readFile func(string) ([]byte, error)) (map[string]any, error) {
	data := []byte(value)
	if path, ok := strings.CutPrefix(value, "@"); ok {
		b, err := readFile(path)
		if err != nil {
			return nil, fmt.Errorf("--input: %w", err)
		}
		data = b
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("--input must be a JSON object: %w", err)
	}
	return m, nil
}

// property maps a flag name (camelCase or kebab-case) to a top-level scalar
// input property and its JSON type.
func property(s *jsonschema.Schema, flag string) (string, string) {
	want := strings.ReplaceAll(strings.ToLower(flag), "-", "")
	for name, p := range s.Properties {
		if strings.ToLower(name) != want {
			continue
		}
		if kind := scalarType(p); kind != "" {
			return name, kind
		}
	}
	return "", ""
}

func scalarType(p *jsonschema.Schema) string {
	types := p.Types
	if p.Type != "" {
		types = []string{p.Type}
	}
	for _, t := range types {
		switch t {
		case "string", "integer", "number", "boolean":
			return t
		}
	}
	return ""
}

func convert(kind, v string) (any, error) {
	switch kind {
	case "integer":
		return strconv.ParseInt(v, 10, 64)
	case "number":
		return strconv.ParseFloat(v, 64)
	case "boolean":
		return strconv.ParseBool(v)
	default:
		return v, nil
	}
}

func printCommands(reg *ops.Registry, program string, w io.Writer) {
	fmt.Fprintf(w, "Usage: %s <command> [flags]\n\nCommands:\n", program)
	for _, o := range reg.All() {
		fmt.Fprintf(w, "  %-22s %s\n", strings.Join(o.Command(), " "), firstSentence(o.Description))
	}
	fmt.Fprintf(w, "\nRun `%s <command> --help` for a command's flags.\n", program)
}

func printOpHelp(op *ops.Op, program string, w io.Writer) {
	fmt.Fprintf(w, "Usage: %s %s [flags]\n\n%s\n\nFlags:\n", program, strings.Join(op.Command(), " "), op.Description)
	names := make([]string, 0, len(op.InputSchema.Properties))
	for name := range op.InputSchema.Properties {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		p := op.InputSchema.Properties[name]
		if kind := scalarType(p); kind != "" {
			fmt.Fprintf(w, "  --%-20s %s %s\n", kebab(name), kind, p.Description)
		}
	}
	fmt.Fprintf(w, "  --%-20s %s\n  --%-20s %s\n", "input", "JSON object or @file.json with the full input", "json", "print the result as JSON")
}

func firstSentence(s string) string {
	if i := strings.Index(s, ". "); i >= 0 {
		return s[:i+1]
	}
	return s
}

func kebab(s string) string {
	var b strings.Builder
	for i, r := range s {
		if unicode.IsUpper(r) && i > 0 {
			b.WriteByte('-')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}
