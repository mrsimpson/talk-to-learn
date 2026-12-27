package architecture

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// WHY: the arc42 CLI checks that the names in a diagram exist, but not that its arrows are true, and
// the CLI does not hand out the source of a diagram. An arrow that nobody checks is the first thing
// to go stale, and the diagram is the first thing people read.
type Diagram struct {
	ID      string
	Aliases map[string]string
	Arrows  []Arrow
}

type Arrow struct {
	From, To, Label string
	Implements      bool
}

var (
	diagramBlock = regexp.MustCompile("(?s)```arc42\n(?::::ignore [^\n]*\n)*:::diagram\n(.*?)\n:::\n```\\s*```mermaid\n(.*?)```")
	arrowLine    = regexp.MustCompile(`^\s*(\w+) (-->|-\.->)\|([^|]*)\| (\w+)\s*$`)
)

func loadDiagrams(dir string) ([]Diagram, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.arc42.md"))
	if err != nil {
		return nil, err
	}
	var ds []Diagram
	for _, name := range files {
		raw, err := os.ReadFile(name)
		if err != nil {
			return nil, err
		}
		for _, match := range diagramBlock.FindAllStringSubmatch(string(raw), -1) {
			d := Diagram{Aliases: map[string]string{}}
			buildingBlocks := false
			for _, line := range strings.Split(match[1], "\n") {
				key, value, _ := strings.Cut(line, ": ")
				switch key {
				case "id":
					d.ID = value
				case "view":
					buildingBlocks = value == "building-block"
				case "aliases":
					for _, pair := range strings.Split(value, ",") {
						alias, id, _ := strings.Cut(strings.TrimSpace(pair), "=")
						d.Aliases[alias] = id
					}
				}
			}
			if !buildingBlocks {
				continue
			}
			for _, line := range strings.Split(match[2], "\n") {
				if a := arrowLine.FindStringSubmatch(line); a != nil {
					d.Arrows = append(d.Arrows, Arrow{From: a[1], Implements: a[2] == "-.->", Label: a[3], To: a[4]})
				}
			}
			ds = append(ds, d)
		}
	}
	return ds, nil
}

// WHY: a diagram shows a part of the blocks. A block that is not in it is stood for by its nearest
// parent that is, so the relations of hidden children appear at the parent and the diagram stays true
// without showing them. The frame of the program stands for nothing: it holds everything.
func checkDiagram(m *Model, d Diagram) []string {
	parents := map[string]bool{}
	for _, b := range m.Blocks {
		parents[b.Parent] = true
	}
	shown := map[string]bool{}
	for _, id := range d.Aliases {
		if b := m.Blocks[id]; b != nil && (b.Parent != "" || !parents[id]) {
			shown[id] = true
		}
	}
	stand := func(id string) string {
		for _, a := range ancestors(m, id) {
			if shown[a] {
				return a
			}
		}
		return ""
	}

	want := map[string]bool{}
	for _, b := range m.Blocks {
		from := stand(b.ID)
		if from == "" || b.Planned {
			continue
		}
		for _, r := range b.Requires {
			label, target := r, r
			if i := m.Interfaces[r]; i != nil {
				target = i.Provider
			} else {
				label = ""
			}
			to := stand(target)
			if to == "" || to == from {
				continue
			}
			want[arrowKey(from, to, label, slices.Contains(b.Realizes, r))] = true
		}
	}
	// WHY: one block implements a contract while its hidden child also uses the types of it; the
	// implementation says it all.
	for key := range want {
		if strings.Contains(key, " implements ") {
			delete(want, strings.Replace(key, " implements ", " calls ", 1))
		}
	}

	var problems []string
	for _, a := range d.Arrows {
		from, to, label := d.Aliases[a.From], d.Aliases[a.To], a.Label
		if m.Interfaces[label] == nil {
			label = ""
		}
		key := arrowKey(from, to, label, a.Implements)
		if !want[key] {
			problems = append(problems, fmt.Sprintf("the arrow %q is not in the model, or is drawn twice", key))
		}
		delete(want, key)
	}
	for key := range want {
		problems = append(problems, fmt.Sprintf("the arrow %q is missing", key))
	}
	sort.Strings(problems)
	return problems
}

func arrowKey(from, to, label string, implements bool) string {
	verb := " calls "
	if implements {
		verb = " implements "
	}
	return strings.TrimSpace(from + verb + to + " " + label)
}
