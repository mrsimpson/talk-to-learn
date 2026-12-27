package architecture

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func usedImports(dir string, files []string, module string) ([]string, error) {
	seen := map[string]bool{}
	for _, name := range files {
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, name), nil, parser.ImportsOnly)
		if err != nil {
			return nil, err
		}
		for _, spec := range file.Imports {
			path := strings.Trim(spec.Path.Value, "\"")
			if strings.HasPrefix(path, module+"/") && (spec.Name == nil || spec.Name.Name != "_") {
				seen[strings.TrimPrefix(path, module+"/")] = true
			}
		}
	}
	used := make([]string, 0, len(seen))
	for path := range seen {
		used = append(used, path)
	}
	sort.Strings(used)
	return used, nil
}

// WHY: a function or a variable is behavior or state, and whoever imports the contract would depend on
// it. Test files are not part of what others import.
func contractProblems(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil // WHY: a missing path is reported by the model rule
	}
	var problems []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, e.Name()), nil, 0)
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				problems = append(problems, fmt.Sprintf("%s declares the function %s", e.Name(), d.Name.Name))
			case *ast.GenDecl:
				if d.Tok == token.VAR {
					problems = append(problems, e.Name()+" declares a variable")
				}
			}
		}
	}
	return problems
}
