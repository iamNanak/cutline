package cli_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/iamNanak/cutline/pkg/ops/cli"
	"github.com/iamNanak/cutline/pkg/ops/opstest"
)

func run(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	files := map[string]string{"in.json": `{"a":10,"b":5}`}
	code := cli.Run(context.Background(), opstest.Registry(), "cutline", args, cli.IO{
		Out: &out, Err: &errOut,
		ReadFile: func(p string) ([]byte, error) {
			if s, ok := files[p]; ok {
				return []byte(s), nil
			}
			return nil, errors.New("no such file")
		},
	})
	return code, out.String(), errOut.String()
}

func TestFlagsBecomeInput(t *testing.T) {
	code, out, _ := run("math", "add", "--a", "2", "--b=3", "--label", "hi")
	if code != cli.ExitOK || strings.TrimSpace(out) != "sum = 5" {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

func TestJSONOutputAndInputFile(t *testing.T) {
	code, out, _ := run("math", "add", "--input", "@in.json", "--b", "1", "--json")
	if code != cli.ExitOK || !strings.Contains(out, `"sum": 11`) {
		t.Fatalf("code=%d out=%q (flags should override --input)", code, out)
	}
}

func TestBooleanFlagAndKebabCase(t *testing.T) {
	code, _, errOut := run("math", "add", "--a", "-5", "--b", "1", "--strict")
	if code != cli.ExitError || !strings.Contains(errOut, "failed_precondition") {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
}

func TestOpExitCodeIsUsed(t *testing.T) {
	if code, _, _ := run("math", "add", "--a", "6", "--b", "7"); code != 3 {
		t.Fatalf("code=%d, want the op's exit code 3", code)
	}
}

func TestUsageErrors(t *testing.T) {
	cases := map[string][]string{
		"unknown command": {"nope"},
		"unknown flag":    {"math", "add", "--zzz", "1"},
		"bad number":      {"math", "add", "--a", "two"},
		"positional":      {"math", "add", "oops"},
		"bad input file":  {"math", "add", "--input", "@missing.json"},
		"schema invalid":  {"math", "add", "--input", `{"a":"x"}`},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			if code, _, _ := run(args...); code != cli.ExitUsage {
				t.Fatalf("code=%d, want %d", code, cli.ExitUsage)
			}
		})
	}
}

func TestHelpListsCommandsAndFlags(t *testing.T) {
	_, out, _ := run("help")
	if !strings.Contains(out, "math add") || !strings.Contains(out, "fail missing") {
		t.Fatalf("help = %q", out)
	}
	_, out, _ = run("math", "add", "--help")
	if !strings.Contains(out, "--a") || !strings.Contains(out, "first number") || !strings.Contains(out, "--input") {
		t.Fatalf("op help = %q", out)
	}
}
