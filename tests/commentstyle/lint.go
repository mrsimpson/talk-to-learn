// WHY: the comment rule in design.md must hold mechanically, or it rots into a suggestion;
// every pre-commit runs this scanner through go test.
package commentstyle

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
)

type Violation struct {
	Pos  string
	Text string
}

func Check(dir string) ([]Violation, error) {
	var vs []Violation
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || filepath.Ext(path) != ".go" {
			return nil
		}
		fvs, ferr := checkFile(path)
		if ferr != nil {
			return ferr
		}
		vs = append(vs, fvs...)
		return nil
	})
	return vs, err
}

func checkFile(path string) ([]Violation, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	var vs []Violation
	for _, g := range f.Comments {
		if len(g.List) == 0 {
			continue
		}
		// WHY: only the first line of a comment group carries the prefix; the continuation
		// lines carry the reason.
		text := strings.TrimLeft(g.List[0].Text, "/ \t*")
		if strings.HasPrefix(text, "go:") {
			continue // WHY: //go: directives are compiler machinery, not prose comments
		}
		if !strings.HasPrefix(text, "WHY:") && !strings.HasPrefix(text, "WHY?") {
			vs = append(vs, Violation{
				Pos:  fset.Position(g.Pos()).String(),
				Text: clampFirstLine(g.List[0].Text),
			})
		}
	}
	return vs, nil
}

func clampFirstLine(text string) string {
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		text = text[:i]
	}
	if len(text) > 75 {
		text = text[:75] + "..."
	}
	return text
}
