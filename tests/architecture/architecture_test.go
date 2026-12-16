package architecture

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// WHY: every build tag of the module is listed, so that every file is checked.
var buildTags []string

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func needTools(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath(Arc42CLI[0]); err != nil {
		t.Fatalf("the architecture test needs Node.js (%s) for the arc42 CLI: %v", Arc42CLI[0], err)
	}
}

func TestArchitecture(t *testing.T) {
	needTools(t)
	root := repoRoot(t)
	m, err := LoadModel(filepath.Join(root, "docs", "architecture"))
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := LoadPackages(root, buildTags)
	if err != nil {
		t.Fatal(err)
	}
	if len(pkgs) == 0 {
		t.Fatal("go list found no packages")
	}
	for _, v := range Check(root, m, pkgs) {
		t.Error(v)
	}
}

// WHY: the deliberate-violation fixture workspace proves that each rule actually fails when it
// should — a rule that never fires is worse than none.
func TestRulesCatchViolations(t *testing.T) {
	needTools(t)
	root := filepath.Join(repoRoot(t), "tests", "architecture", "testdata", "violations")
	m, err := LoadModel(filepath.Join(root, "arch"))
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := LoadPackages(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range Check(root, m, pkgs) {
		got = append(got, v.String())
	}
	sort.Strings(got)
	want := []string{
		"import: beta imports alpha/inner: bb-beta uses the inside of bb-alpha without requiring it",
		"import: gamma imports alpha: bb-gamma uses the inside of bb-alpha without requiring it",
		"import: omega/two imports omega/one: bb-two uses the inside of bb-one without requiring it",
		"model: interface if-beta: path gamma is not inside the path beta of its provider bb-beta",
		"model: building block bb-delta has no path",
		"owner: package stray belongs to no building block",
		"model: interface if-bad: x-realized-by bb-alpha is not a direct child of the provider bb-omega",
		"requires: building block bb-beta requires if-alpha but does not import its package alpha",
		"model: path alpha/contract.go is shared by if-alpha and if-alpha-twin",
		"model: path gamma is shared by bb-gamma and if-beta",
		"model: interface if-dir: path pure/sub is not a .go contract file",
		"purity: building block bb-pure is pure but imports example.org/x",
		// WHY: tests/tests.go imports the inside of bb-alpha on purpose and is NOT a violation —
		// actors (tests) may use anything, the contracts live inside the packages of the blocks.
		// WHY: if-bad lies on the path of its provider bb-omega, which IS allowed — an interface
		// may be the package of its provider (the pure-core pattern); only its x-realized-by fails.
	}
	for _, w := range want {
		found := false
		for _, g := range got {
			if strings.HasPrefix(g, w) {
				found = true
			}
		}
		if !found {
			t.Errorf("violation not found: %s", w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("got %d violations, want %d:\n%s", len(got), len(want), strings.Join(got, "\n"))
	}
}
