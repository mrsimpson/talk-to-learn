package tui_test

// WHY: the one place the learner is told where they stand; its wording is the interface's alone,
// so it is pinned on the rendered screen.

import (
	"context"
	"strings"
	"testing"

	"charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mrsimpson/talk-to-learn/app/session"
	"github.com/mrsimpson/talk-to-learn/app/tui"
)

func screen(e session.Event) string {
	m := tui.NewModel(tui.NewShell(context.Background(), 120, tui.NewPump(), nil, func() {}))
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	m.Update(tui.EventMsg{Event: e})
	// WHY: the panel wraps the line, so the words are compared without the frame and the breaks.
	var panel, all []string
	for _, row := range strings.Split(ansi.Strip(m.View().Content), "\n") {
		all = append(all, row)
		if cells := strings.Split(row, "│"); len(cells) >= 2 {
			panel = append(panel, strings.Fields(cells[len(cells)-2])...)
		}
	}
	return strings.Join(panel, " ") + "\n" + strings.Join(all, "\n")
}

func TestThePanelExplainsWhereTheLearnerStands(t *testing.T) {
	difficulty := session.Event{Kind: session.KindDifficulty, Level: "A2", MaxSentenceWords: 7}
	for _, c := range []struct {
		name                   string
		right, counted, needed int
		pinned                 bool
		want                   string
	}{
		{"too few answers", 5, 7, 20, false, "getting to know you: 7 of 20 free answers"},
		{"none yet", 0, 0, 20, false, "getting to know you: 0 of 20 free answers"},
		{"enough answers", 31, 40, 20, false, "31 of your last 40 free answers were right"},
		{"fixed", 0, 0, 0, true, "fixed by your settings"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := difficulty
			e.AnswersRight, e.AnswersCounted, e.AnswersNeeded, e.Pinned = c.right, c.counted, c.needed, c.pinned
			if got := screen(e); !strings.Contains(got, c.want) {
				t.Errorf("screen = %s, want %q in the panel", got, c.want)
			}
		})
	}
}

func TestAChangedStepIsSaidOnce(t *testing.T) {
	e := session.Event{Kind: session.KindDifficulty, Level: "A2", MaxSentenceWords: 7}
	if got := screen(e); strings.Contains(got, "practice is now") {
		t.Errorf("screen = %s, want no notice without a change", got)
	}
	e.Moved = true
	if got := screen(e); strings.Count(got, "practice is now A2, 7 words") != 1 {
		t.Errorf("screen = %s, want the notice once", got)
	}
}
