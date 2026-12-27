// WHY: the rules this check enforces live in .vibe/docs/design.md ("Code Organization
// Constraints") and arc42 chapter 5 — paths, ownership, requires and the stdlib purity allowlist.
// The model comes from the arc42 CLI itself and the imports from "go list": the check never
// parses the model with an own parser, so the model stays the single source.
package architecture

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

var Arc42CLI = []string{"npx", "-y", "@doctc/arc42@0.39.0"}

const ActorDir = "tests"

// WHY: anything outside this allowlist (os, net, C, third-party) breaks the promise that the
// core does no I/O and carries no engine. Extending the list is a deliberate architecture
// change, not a convenience.
var pureStdlib = map[string]bool{
	"cmp": true, "errors": true, "fmt": true, "maps": true, "math": true,
	"slices": true, "sort": true, "strings": true, "unicode": true, "unicode/utf8": true,
}

type Element struct {
	ID         string         `json:"id"`
	Kind       string         `json:"kind"`
	Path       string         `json:"path"`
	Parent     string         `json:"parent"`
	Provider   string         `json:"provider"`
	Technology string         `json:"technology"`
	Requires   []string       `json:"requires"`
	Extensions map[string]any `json:"extensions"`
	RealizedBy string         `json:"-"`
	Realizes   []string       `json:"-"`
	Internal   bool           `json:"-"`
	Planned    bool           `json:"-"`
	UsedBy     []string       `json:"-"`
}

type Model struct {
	Blocks     map[string]*Element
	Interfaces map[string]*Element
	Diagrams   []Diagram
}

func LoadModel(dir string) (*Model, error) {
	args := append(append([]string{}, Arc42CLI[1:]...), "--dir", dir, "get", "--format", "json")
	cmd := exec.Command(Arc42CLI[0], args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("run the arc42 CLI (%s): %v\n%s", strings.Join(Arc42CLI, " "), err, stderr.String())
	}
	var doc struct {
		Elements []*Element `json:"elements"`
	}
	if err := json.Unmarshal(out, &doc); err != nil {
		return nil, fmt.Errorf("read the arc42 model: %v", err)
	}
	m := &Model{Blocks: map[string]*Element{}, Interfaces: map[string]*Element{}}
	for _, e := range doc.Elements {
		e.Path = strings.Trim(filepath.ToSlash(e.Path), "/")
		if v, ok := e.Extensions["realized-by"].(string); ok {
			e.RealizedBy = strings.TrimSpace(v)
		}
		if v, ok := e.Extensions["realizes"].(string); ok {
			for _, id := range strings.Split(v, ",") {
				e.Realizes = append(e.Realizes, strings.TrimSpace(id))
			}
		}
		if v, ok := e.Extensions["used-by"].(string); ok {
			for _, id := range strings.Split(v, ",") {
				e.UsedBy = append(e.UsedBy, strings.TrimSpace(id))
			}
		}
		e.Internal = e.Extensions["visibility"] == "internal"
		e.Planned = e.Extensions["status"] == "planned"
		switch e.Kind {
		case "building-block":
			m.Blocks[e.ID] = e
		case "interface":
			m.Interfaces[e.ID] = e
		}
	}
	if m.Diagrams, err = loadDiagrams(dir); err != nil {
		return nil, err
	}
	return m, nil
}

type Package struct {
	Path    string
	Imports []string
	// WHY: the imports that production code really uses. A blank import binds nothing, so it must
	// not keep a relation of the model alive.
	Used []string
	// WHY: only non-test files are collected here — the purity rule judges these; test files may
	// use the standard library freely, like the actors.
	External []string
}

func LoadPackages(root string, tags []string) ([]Package, error) {
	args := []string{"list", "-e", "-json"}
	if len(tags) > 0 {
		args = append(args, "-tags", strings.Join(tags, ","))
	}
	args = append(args, "./...")
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %v\n%s", err, stderr.String())
	}
	var pkgs []Package
	dec := json.NewDecoder(bytes.NewReader(out))
	module := ""
	for dec.More() {
		var p struct {
			ImportPath   string
			Dir          string
			Module       *struct{ Path, Dir string }
			GoFiles      []string
			CgoFiles     []string
			Imports      []string
			TestImports  []string
			XTestImports []string
		}
		if err := dec.Decode(&p); err != nil {
			return nil, err
		}
		if p.Module == nil {
			continue
		}
		module = p.Module.Path
		rel, err := filepath.Rel(p.Module.Dir, p.Dir)
		if err != nil {
			return nil, err
		}
		pkg := Package{Path: filepath.ToSlash(rel)}
		seen := map[string]bool{}
		for _, list := range [][]string{p.Imports, p.TestImports, p.XTestImports} {
			for _, imp := range list {
				if imp == module || strings.HasPrefix(imp, module+"/") {
					r := strings.TrimPrefix(strings.TrimPrefix(imp, module), "/")
					if r != pkg.Path && !seen[r] {
						seen[r] = true
						pkg.Imports = append(pkg.Imports, r)
					}
				}
			}
		}
		sort.Strings(pkg.Imports)
		used, err := usedImports(p.Dir, append(p.GoFiles, p.CgoFiles...), module)
		if err != nil {
			return nil, err
		}
		pkg.Used = used
		for _, imp := range p.Imports {
			if imp != module && !strings.HasPrefix(imp, module+"/") {
				pkg.External = append(pkg.External, imp)
			}
		}
		sort.Strings(pkg.External)
		pkgs = append(pkgs, pkg)
	}
	return pkgs, nil
}

type Violation struct {
	Rule string
	Msg  string
}

func (v Violation) String() string { return v.Rule + ": " + v.Msg }

type owner struct {
	actor bool
	block string
}

func Check(root string, m *Model, pkgs []Package) []Violation {
	var vs []Violation
	add := func(rule, format string, a ...any) { vs = append(vs, Violation{rule, fmt.Sprintf(format, a...)}) }

	exists := func(p string) bool { _, err := os.Stat(filepath.Join(root, filepath.FromSlash(p))); return err == nil }
	for _, b := range sortedElements(m.Blocks) {
		switch {
		case b.Path == "":
			add("model", "building block %s has no path: give it exactly one path", b.ID)
			continue
		case strings.Contains(b.Path, ","):
			add("model", "building block %s has more than one path (%s): give it exactly one", b.ID, b.Path)
			continue
		case !exists(b.Path):
			add("model", "building block %s: path %s does not exist", b.ID, b.Path)
		}
		if b.Parent != "" {
			if p := m.Blocks[b.Parent]; p != nil && p.Path != "" && !under(b.Path, p.Path) {
				add("model", "building block %s: path %s is not under the path %s of its parent %s",
					b.ID, b.Path, p.Path, p.ID)
			}
		}
	}
	for _, i := range sortedElements(m.Interfaces) {
		prov := m.Blocks[i.Provider]
		switch {
		case i.Path == "":
			add("model", "interface %s has no path: give it the file where its contract is defined", i.ID)
		case strings.Contains(i.Path, ","):
			add("model", "interface %s has more than one path (%s): give it exactly one", i.ID, i.Path)
		case !exists(i.Path):
			add("model", "interface %s: path %s does not exist", i.ID, i.Path)
		case prov != nil && prov.Path != "" && !under(i.Path, prov.Path):
			add("model", "interface %s: path %s is not inside the path %s of its provider %s",
				i.ID, i.Path, prov.Path, prov.ID)
		case prov != nil && i.Path == prov.Path && !strings.Contains(prov.Technology, "(pure)") && i.RealizedBy == "":
			add("model", "interface %s: path %s is the package of its provider, which is not pure: give the "+
				"contract a package of its own", i.ID, i.Path)
		case isContractPkg(m, i):
			for _, problem := range contractProblems(filepath.Join(root, filepath.FromSlash(i.Path))) {
				add("contract", "interface %s: %s: a contract package holds only interfaces, types and constants",
					i.ID, problem)
			}
		}
		if i.RealizedBy == "" {
			continue
		}
		real := m.Blocks[i.RealizedBy]
		switch {
		case real == nil:
			add("model", "interface %s: x-realized-by %s is not a building block", i.ID, i.RealizedBy)
		case real.Parent != i.Provider:
			add("model", "interface %s: x-realized-by %s is not a direct child of the provider %s",
				i.ID, i.RealizedBy, i.Provider)
		case real.Path != "" && i.Path != "" && !under(i.Path, real.Path):
			add("model", "interface %s: path %s is not inside the path %s of %s, which realizes it",
				i.ID, i.Path, real.Path, real.ID)
		}
	}

	// WHY: every path is unique except one — an interface may share the path of its provider,
	// then the package itself is the contract (the pure-core pattern).
	byPath := map[string][]string{}
	for _, es := range []map[string]*Element{m.Blocks, m.Interfaces} {
		for _, e := range es {
			if e.Path != "" && !strings.Contains(e.Path, ",") {
				byPath[e.Path] = append(byPath[e.Path], e.ID)
			}
		}
	}
	var shared []string
	for p, ids := range byPath {
		if len(ids) < 2 {
			continue
		}
		if packageIsContract(m, ids) {
			continue // WHY: the interface is the package of its provider — allowed
		}
		shared = append(shared, p)
	}
	sort.Strings(shared)
	for _, p := range shared {
		ids := byPath[p]
		sort.Strings(ids)
		add("model", "path %s is shared by %s: give every building block its own directory and every "+
			"interface its own contract file (an interface may share only the path of its provider)",
			p, strings.Join(ids, " and "))
	}

	// WHY: the deepest matching building-block path wins — a nested block owns its packages.
	ownerOf := func(pkg string) (owner, bool) {
		if under(pkg, ActorDir) {
			return owner{actor: true}, true
		}
		block, blockLen := "", -1
		for _, b := range m.Blocks {
			if b.Path != "" && under(pkg, b.Path) && len(b.Path) > blockLen {
				block, blockLen = b.ID, len(b.Path)
			}
		}
		if blockLen >= 0 {
			return owner{block: block}, true
		}
		return owner{}, false
	}

	owners := map[string]owner{}
	for _, p := range pkgs {
		o, ok := ownerOf(p.Path)
		if !ok {
			add("owner", "package %s belongs to no building block: move it into the path of the building block "+
				"that is responsible for it, or add a building block for it", p.Path)
			continue
		}
		owners[p.Path] = o
	}

	usedBy := map[string]map[string]bool{}
	for _, p := range pkgs {
		o := owners[p.Path]
		if o.actor || o.block == "" {
			continue
		}
		if usedBy[o.block] == nil {
			usedBy[o.block] = map[string]bool{}
		}
		for _, q := range p.Used {
			usedBy[o.block][q] = true
		}
		if m.Blocks[o.block].Planned && len(p.Used) > 0 {
			add("planned", "building block %s is planned but its package %s has code: remove x-status", o.block, p.Path)
		}
	}

	// WHY: a pure block imports no engine, I/O, cgo or UI package — outside the module only the
	// stdlib allowlist; inside the module the import rules govern. Test files are exempt: the
	// actors may use anything.
	for _, b := range sortedElements(m.Blocks) {
		if !strings.Contains(b.Technology, "(pure)") {
			continue
		}
		for _, p := range pkgs {
			o := owners[p.Path]
			if o.block != b.ID {
				continue
			}
			for _, imp := range p.External {
				if !pureStdlib[imp] {
					add("purity", "building block %s is pure but imports %s: the pure core imports no engine, "+
						"I/O, cgo or third-party package; extend the stdlib allowlist of the architecture test "+
						"only deliberately", b.ID, imp)
				}
			}
		}
	}

	for _, p := range pkgs {
		op, ok := owners[p.Path]
		if !ok {
			continue
		}
		for _, q := range p.Imports {
			oq, ok := owners[q]
			if !ok {
				continue // WHY: reported as a package without owner
			}
			if msg := checkImport(m, op, oq, q); msg != "" {
				add("import", "%s imports %s: %s", p.Path, q, msg)
			}
		}
	}

	for _, b := range sortedElements(m.Blocks) {
		for _, id := range b.Realizes {
			if m.Interfaces[id] == nil {
				add("model", "building block %s: x-realizes %s is not an interface", b.ID, id)
			} else if !slices.Contains(b.Requires, id) {
				add("model", "building block %s realizes %s without requiring it: list it in requires too", b.ID, id)
			}
		}
		for _, r := range b.Requires {
			if msg := reach(m, b, r); msg != "" {
				add("reach", "building block %s requires %s: %s", b.ID, r, msg)
				continue
			}
			pkg := ""
			switch {
			case m.Interfaces[r] != nil:
				pkg = m.Interfaces[r].Path
			case m.Blocks[r] != nil:
				pkg = m.Blocks[r].Path
			}
			if pkg == "" || b.Planned {
				continue
			}
			if !usedBy[b.ID][pkg] {
				add("requires", "building block %s requires %s but does not use its package %s: "+
					"remove it from requires, or use it", b.ID, r, pkg)
			}
		}
	}
	for _, b := range sortedElements(m.Blocks) {
		for _, problem := range helperProblems(m, b) {
			add("helper", "building block %s: %s", b.ID, problem)
		}
	}
	for _, d := range m.Diagrams {
		for _, problem := range checkDiagram(m, d) {
			add("diagram", "%s: %s", d.ID, problem)
		}
	}
	return vs
}

func packageIsContract(m *Model, ids []string) bool {
	if len(ids) != 2 {
		return false
	}
	var iface, block *Element
	for _, id := range ids {
		if i := m.Interfaces[id]; i != nil {
			iface = i
		} else if b := m.Blocks[id]; b != nil {
			block = b
		}
	}
	return iface != nil && block != nil && iface.Provider == block.ID
}

// WHY: a .go path marks the format of an outside partner, such as a wire format or the keys of the
// terminal. It is documented for that partner and is no contract between blocks.
func isContractPkg(m *Model, i *Element) bool {
	prov := m.Blocks[i.Provider]
	return prov != nil && i.Path != prov.Path && !strings.HasSuffix(i.Path, ".go")
}

// WHY: a helper is used across the borders of blocks without a contract, which nothing else may be. It
// stays harmless only while it is pure, depends on nothing and names its users itself, so that a new
// user is a decision about the helper and not only about the user.
func helperProblems(m *Model, b *Element) []string {
	if b.UsedBy == nil {
		return nil
	}
	var problems []string
	if !strings.Contains(b.Technology, "(pure)") {
		problems = append(problems, "a helper with x-used-by must be pure")
	}
	if len(b.Requires) > 0 {
		problems = append(problems, "a helper with x-used-by must not require anything")
	}
	for _, id := range b.UsedBy {
		if user := m.Blocks[id]; user == nil || !slices.Contains(user.Requires, b.ID) {
			problems = append(problems, fmt.Sprintf("x-used-by names %s, which does not require it", id))
		}
	}
	return problems
}

func ancestors(m *Model, id string) []string {
	var ids []string
	for b := m.Blocks[id]; b != nil && !slices.Contains(ids, b.ID); b = m.Blocks[b.Parent] {
		ids = append(ids, b.ID)
	}
	return ids
}

// WHY: declaring a relation must not be a way around the encapsulation: a parent hides its children
// from everybody outside it, however openly they name them in requires.
func reach(m *Model, b *Element, r string) string {
	outer := ancestors(m, b.ID)
	if i := m.Interfaces[r]; i != nil {
		prov := m.Blocks[i.Provider]
		switch {
		case prov == nil:
			return ""
		case strings.HasSuffix(i.Path, ".go"):
			return "it is the format of an outside partner, not a contract between blocks"
		case i.Internal && !slices.Contains(outer, prov.ID):
			return "it is internal to " + prov.ID
		case !slices.Contains(outer, prov.ID) && !slices.ContainsFunc(outer, func(id string) bool {
			return m.Blocks[id].Parent == prov.Parent
		}):
			return prov.ID + " is encapsulated by " + prov.Parent
		}
		return ""
	}
	if c := m.Blocks[r]; c != nil && c.UsedBy != nil {
		if !slices.Contains(c.UsedBy, b.ID) {
			return c.ID + " does not name it in x-used-by"
		}
		return ""
	}
	if c := m.Blocks[r]; c != nil && c.Parent != b.Parent {
		return c.ID + " is not a sibling: only its parent and its siblings may use a block"
	}
	return ""
}

func checkImport(m *Model, op, oq owner, q string) string {
	switch {
	case op.actor:
		return "" // WHY: an actor (tests) may use anything; it stands outside the program
	case oq.actor:
		return "a building block depends on a test; remove the import"
	case op.block == oq.block:
		return ""
	}
	b, target := m.Blocks[op.block], m.Blocks[oq.block]
	if target.UsedBy != nil && !slices.Contains(target.UsedBy, b.ID) {
		return fmt.Sprintf("%s may be used only by %s", target.ID, strings.Join(target.UsedBy, ", "))
	}
	for _, i := range sortedElements(m.Interfaces) {
		if i.Path != q {
			continue
		}
		switch {
		case slices.Contains(b.Requires, i.ID):
			return "" // WHY: whether the relation itself is allowed is judged once, in reach
		case i.Internal:
			return fmt.Sprintf("%s is internal to %s", i.ID, target.ID)
		case target.Parent == b.ID:
			return "" // WHY: the parent hands the parts of its children to each other
		}
		return fmt.Sprintf("%s uses %s without requiring it; add it to the requires of %s", op.block, i.ID, op.block)
	}
	if target.Parent == b.ID || slices.Contains(b.Requires, target.ID) {
		return ""
	}
	return fmt.Sprintf("%s uses the inside of %s; use one of its contracts, or remove the import", op.block, target.ID)
}

func under(p, dir string) bool { return p == dir || strings.HasPrefix(p, dir+"/") }

func sortedElements(m map[string]*Element) []*Element {
	var es []*Element
	for _, e := range m {
		es = append(es, e)
	}
	sort.Slice(es, func(i, j int) bool { return es[i].ID < es[j].ID })
	return es
}
