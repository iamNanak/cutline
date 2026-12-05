// Package archcheck enforces the module boundaries that keep Cutline a
// modular monolith any module of which can later move into its own service.
// It parses every Go file's imports (no build needed) and reports rule
// violations; `go test ./tools/archcheck` runs it on the repository.
//
// Rules (see docs/SYSTEM_DESIGN.md, "Module rules"):
//
//	R1 pkg/ is shared platform code: it never imports modules/ or cmd/.
//	R2 a module uses another module only through that module's api package.
//	R3 only cmd/ imports a module's root package (its wiring).
//	R4 domain packages stay pure: no processes, network, SQL, storage or SDKs.
//	R5 only pkg/config reads environment variables.
//	R6 only modules/agent may import LLM SDKs.
package archcheck

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Violation is one broken rule in one file.
type Violation struct {
	Rule, File, Detail string
}

func (v Violation) String() string { return fmt.Sprintf("%s %s: %s", v.Rule, v.File, v.Detail) }

// forbiddenInDomain are imports a domain package must not use (prefix match).
var forbiddenInDomain = []string{
	"os/exec", "net/http", "database/sql",
	"/pkg/storage", "/pkg/procx", "/pkg/outbox", "/pkg/bus", "/pkg/ops",
	"github.com/modelcontextprotocol/", "modernc.org/",
}

// llmSDKs are LLM client libraries (prefix match).
var llmSDKs = []string{
	"github.com/anthropics/", "github.com/openai/", "github.com/sashabaranov/go-openai",
	"google.golang.org/genai", "github.com/google/generative-ai-go",
}

var envFuncs = []string{"Getenv", "LookupEnv", "Environ", "Setenv", "Unsetenv", "Clearenv"}

// Check walks root (the repository) whose Go module path is module.
func Check(root, module string) ([]Violation, error) {
	var out []Violation
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "testdata", "node_modules", "vendor", "web", "templates":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly|parser.ParseComments)
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		out = append(out, checkImports(rel, module, f)...)
		if !strings.HasSuffix(rel, "_test.go") && !strings.HasPrefix(rel, "pkg/config/") {
			full, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				return fmt.Errorf("%s: %w", rel, err)
			}
			out = append(out, checkEnv(rel, full)...)
		}
		return nil
	})
	return out, err
}

// importRule inspects one import of one file and returns a violation detail
// ("" when the import is fine).
type importRule struct {
	id    string
	check func(from location, imp, local string, isLocal bool) string
}

var importRules = []importRule{
	{"R1", func(from location, _, local string, isLocal bool) string {
		to := where(local + "/x.go")
		if isLocal && from.area == "pkg" && (to.area == "modules" || to.area == "cmd") {
			return "pkg/ must not import " + local
		}
		return ""
	}},
	{"R2", func(from location, _, local string, isLocal bool) string {
		to := where(local + "/x.go")
		if isLocal && to.area == "modules" && from.area == "modules" && to.module != from.module && to.sub != "api" {
			return fmt.Sprintf("module %s may use module %s only via modules/%s/api, not %s", from.module, to.module, to.module, local)
		}
		return ""
	}},
	{"R3", func(from location, _, local string, isLocal bool) string {
		to := where(local + "/x.go")
		if isLocal && to.area == "modules" && to.sub == "" && from.area != "cmd" && from.module != to.module {
			return "only cmd/ may import module wiring " + local
		}
		return ""
	}},
	{"R4", func(from location, imp, local string, isLocal bool) string {
		if !from.isDomain {
			return ""
		}
		for _, bad := range forbiddenInDomain {
			external := strings.HasPrefix(imp, bad)
			internal := strings.HasPrefix(bad, "/") && isLocal && strings.HasPrefix("/"+local, bad)
			if external || internal {
				return "domain code must stay pure; it imports " + imp
			}
		}
		return ""
	}},
	{"R6", func(from location, imp, _ string, _ bool) string {
		inAgent := from.area == "modules" && from.module == "agent"
		for _, sdk := range llmSDKs {
			if strings.HasPrefix(imp, sdk) && !inAgent {
				return "only modules/agent may import the LLM SDK " + imp
			}
		}
		return ""
	}},
}

func checkImports(rel, module string, f *ast.File) []Violation {
	var out []Violation
	from := where(rel)
	for _, spec := range f.Imports {
		imp, _ := strconv.Unquote(spec.Path.Value)
		local, isLocal := strings.CutPrefix(imp, module+"/")
		for _, r := range importRules {
			if detail := r.check(from, imp, local, isLocal); detail != "" {
				out = append(out, Violation{r.id, rel, detail})
			}
		}
	}
	return out
}

func checkEnv(rel string, f *ast.File) []Violation {
	osName := ""
	for _, spec := range f.Imports {
		if p, _ := strconv.Unquote(spec.Path.Value); p == "os" {
			osName = "os"
			if spec.Name != nil {
				osName = spec.Name.Name
			}
		}
	}
	if osName == "" {
		return nil
	}
	var out []Violation
	ast.Inspect(f, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); ok && id.Name == osName && slices.Contains(envFuncs, sel.Sel.Name) {
			out = append(out, Violation{"R5", rel, "read settings through pkg/config, not os." + sel.Sel.Name})
		}
		return true
	})
	return out
}

// location describes where a file or package path sits in the repo layout.
type location struct {
	area     string // "pkg", "modules", "cmd", "tools", or ""
	module   string // module name, when area == "modules"
	sub      string // path inside the module: "" (root), "api", "internal/domain", …
	isDomain bool
}

func where(rel string) location {
	dir := filepath.ToSlash(filepath.Dir(rel))
	parts := strings.Split(dir, "/")
	loc := location{area: parts[0]}
	if loc.area == "modules" && len(parts) >= 2 {
		loc.module = parts[1]
		loc.sub = strings.Join(parts[2:], "/")
		loc.isDomain = loc.sub == "internal/domain" || strings.HasPrefix(loc.sub, "internal/domain/")
	}
	return loc
}
