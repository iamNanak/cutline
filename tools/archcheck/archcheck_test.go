package archcheck_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iamNanak/cutline/tools/archcheck"
)

const module = "github.com/iamNanak/cutline"

// TestRepositoryFollowsTheRules is the real gate: it fails CI when any file
// in the repository breaks a module boundary.
func TestRepositoryFollowsTheRules(t *testing.T) {
	violations, err := archcheck.Check(filepath.Join("..", ".."), module)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range violations {
		t.Error(v)
	}
}

// TestEachRuleCatchesItsViolation builds a tiny fake repository where every
// rule is broken once, and checks each one is reported.
func TestEachRuleCatchesItsViolation(t *testing.T) {
	root := t.TempDir()
	write := func(rel, src string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	imp := func(pkg string, paths ...string) string {
		s := "package " + pkg + "\nimport (\n"
		for _, p := range paths {
			s += "\t_ \"" + p + "\"\n"
		}
		return s + ")\n"
	}

	write("pkg/util/a.go", imp("util", module+"/modules/render/api"))                         // R1
	write("modules/render/internal/x/a.go", imp("x", module+"/modules/vision/internal/mask")) // R2 (and Go would also refuse it)
	write("modules/render/internal/y/a.go", imp("y", module+"/modules/vision/store"))         // R2
	write("modules/render/internal/z/a.go", imp("z", module+"/modules/vision"))               // R2 + R3
	write("modules/render/internal/domain/a.go", imp("domain", "os/exec", module+"/pkg/storage"))
	write("modules/render/internal/w/a.go", "package w\nimport \"os\"\nvar _ = os.Getenv(\"X\")\n") // R5
	write("modules/render/internal/v/a.go", imp("v", "github.com/anthropics/anthropic-sdk-go"))     // R6
	// Allowed patterns that must NOT be reported:
	write("modules/render/internal/ok/a.go", imp("ok", module+"/modules/vision/api", module+"/pkg/procx"))
	write("modules/agent/internal/llm/a.go", imp("llm", "github.com/anthropics/anthropic-sdk-go"))
	write("cmd/cutline/main.go", imp("main", module+"/modules/vision"))
	write("pkg/config/c.go", "package config\nimport \"os\"\nvar _ = os.LookupEnv\n")

	got, err := archcheck.Check(root, module)
	if err != nil {
		t.Fatal(err)
	}
	count := map[string]int{}
	for _, v := range got {
		count[v.Rule]++
		if strings.Contains(v.File, "/ok/") || strings.HasPrefix(v.File, "cmd/") || strings.HasPrefix(v.File, "modules/agent") || strings.HasPrefix(v.File, "pkg/config") {
			t.Errorf("allowed file reported: %s", v)
		}
	}
	want := map[string]int{"R1": 1, "R2": 3, "R3": 1, "R4": 2, "R5": 1, "R6": 1}
	for rule, n := range want {
		if count[rule] != n {
			t.Errorf("%s: got %d violations, want %d (all: %v)", rule, count[rule], n, got)
		}
	}
}
