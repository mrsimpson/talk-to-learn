package commentstyle

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func TestEveryCommentStartsWithWhy(t *testing.T) {
	root := repoRoot(t)
	for _, dir := range []string{"app", "tests"} {
		vs, err := Check(filepath.Join(root, dir))
		if err != nil {
			t.Fatalf("scan %s: %v", dir, err)
		}
		for _, v := range vs {
			t.Errorf("%s: comment does not start with WHY: or WHY? — %q", v.Pos, v.Text)
		}
	}
}

// WHY: a rule that never fires is decoration — this proves the scanner catches a violation,
// accepts both prefixes, checks only the first line of a group, and exempts //go: directives.
func TestTheRuleFires(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("bad.go", "package bad\n\n// this paraphrases the code\nfunc A() {}\n")
	write("good.go", "package good\n\n// WHY: the prefix may be a colon or a question mark\nfunc B() {}\n\n// WHY? question-mark form,\n// with continuation lines that need no prefix.\nfunc C() {}\n")
	write("directive.go", "//go:build whatever\n\npackage directive\n")

	vs, err := Check(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 1 {
		t.Fatalf("violations = %d, want 1: %+v", len(vs), vs)
	}
	if !strings.Contains(vs[0].Pos, "bad.go") {
		t.Errorf("violation at %s, want bad.go", vs[0].Pos)
	}
}
