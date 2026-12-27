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
	// WHY: three uses are NOT violations and must stay silent: tests/tests.go imports the inside of
	// bb-alpha, because tests stand outside the program, bb-omega uses its child bb-one,
	// and bb-friend uses the helper that names it.
	want := []string{
		"contract: interface if-alpha-logic: logic.go declares a variable",
		"contract: interface if-alpha-logic: logic.go declares the function Do",
		`diagram: fixture-diagram: the arrow "bb-gamma implements bb-alpha if-alpha" is not in the model`,
		`diagram: fixture-diagram: the arrow "bb-beta implements bb-alpha if-alpha-logic" is missing`,
		`diagram: fixture-diagram: the arrow "bb-beta calls bb-alpha if-alpha-secret" is missing`,
		`diagram: fixture-diagram: the arrow "bb-beta calls bb-alpha if-alpha-wire" is missing`,
		"helper: building block bb-helper: a helper with x-used-by must be pure",
		"helper: building block bb-helper: a helper with x-used-by must not require anything",
		"helper: building block bb-helper: x-used-by names bb-gamma, which does not require it",
		"import: stranger imports helper: bb-helper may be used only by bb-friend, bb-gamma",
		"reach: building block bb-stranger requires bb-helper: bb-helper does not name it in x-used-by",
		"requires: building block bb-helper requires bb-pure but does not use its package pure",
		"import: beta imports alpha/inner: bb-beta uses the inside of bb-alpha",
		"import: gamma imports alpha/port: bb-gamma uses if-alpha without requiring it",
		"import: gamma imports alpha/secret: if-alpha-secret is internal to bb-alpha",
		"import: later imports alpha/port: bb-later uses if-alpha without requiring it",
		"import: omega/two imports omega/one: bb-two uses the inside of bb-one",
		"model: building block bb-beta both requires and realizes if-alpha:",
		"realizes: building block bb-beta realizes if-alpha but does not use its package alpha/port",
		"realizes: building block bb-beta realizes if-alpha-logic but does not use its package alpha/logic",
		"model: building block bb-delta has no path",
		"model: interface if-bad: path omega is the package of its provider, which is not pure",
		"model: interface if-beta: path gamma is not inside the path beta of its provider bb-beta",
		"model: interface if-impure: path impure is the package of its provider, which is not pure",
		"model: path alpha/port is shared by if-alpha and if-alpha-twin",
		"model: path gamma is shared by bb-gamma and if-beta",
		"owner: package stray belongs to no building block",
		"planned: building block bb-later is planned but its package later has code",
		"purity: building block bb-pure is pure but imports example.org/x",
		"reach: building block bb-beta requires bb-one: bb-one is not a sibling",
		"reach: building block bb-beta requires if-alpha-secret: it is internal to bb-alpha",
		"reach: building block bb-beta requires if-alpha-wire: it is the format of an outside partner",
		"requires: building block bb-beta requires if-alpha but does not use its package alpha/port",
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
