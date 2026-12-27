package tui

import (
	"context"
	"strings"
	"testing"

	"charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mrsimpson/talk-to-learn/app/session"
)

func TestPartsAreShownOnlyOnRequest(t *testing.T) {
	m := NewModel(NewShell(context.Background(), 100, NewPump(), nil, func() {}))
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	say := func(text string, parts ...session.Part) {
		m.Update(EventMsg{Event: session.Event{Kind: session.KindTutorText, Text: text, Practice: true, Parts: parts}})
	}
	plus := func() { m.Update(tea.KeyPressMsg{Code: '+', Text: "+"}) }
	shown := func(part string) bool { return strings.Contains(ansi.Strip(m.render()), part) }

	say("Mit Milch oder Zitrone?", session.Part{Text: "mit Milch", Meaning: "with milk"})
	if shown("with milk") {
		t.Error("the parts are on screen before the key")
	}
	plus()
	if !shown("mit Milch = with milk") {
		t.Error("the key does not show the parts")
	}
	plus()
	if shown("with milk") {
		t.Error("the key does not hide the parts again")
	}

	plus()
	say("Sonst noch etwas?", session.Part{Text: "sonst noch etwas", Meaning: "anything else"})
	if shown("anything else") {
		t.Error("a new sentence starts with its parts on screen")
	}

	say("Danke!")
	plus()
	if shown("anything else") {
		t.Error("the key opens an older sentence when the newest has no parts")
	}
}
