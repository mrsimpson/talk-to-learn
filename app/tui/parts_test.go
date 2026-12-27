package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mrsimpson/talk-to-learn/app/session/events"
	"github.com/mrsimpson/talk-to-learn/app/session/input"
)

func TestPartsAreShownOnlyOnRequest(t *testing.T) {
	m := NewModel(NewShell(context.Background(), 100, nil, func() {}))
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	say := func(text string, parts ...events.Part) {
		m.Update(EventMsg{Event: events.Event{Kind: events.KindTutorText, Text: text, Practice: true, Parts: parts}})
	}
	plus := func() { m.Update(tea.KeyPressMsg{Code: '+', Text: "+"}) }
	shown := func(part string) bool { return strings.Contains(ansi.Strip(m.render()), part) }

	say("Mit Milch oder Zitrone?", events.Part{Text: "mit Milch", Meaning: "with milk"})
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
	say("Sonst noch etwas?", events.Part{Text: "sonst noch etwas", Meaning: "anything else"})
	if shown("anything else") {
		t.Error("a new sentence starts with its parts on screen")
	}

	say("Danke!")
	plus()
	if shown("anything else") {
		t.Error("the key opens an older sentence when the newest has no parts")
	}
}

type commandSink struct{ commands []input.Command }

func (c *commandSink) Push(in input.Input) {
	if in.Kind == input.KindCommand {
		c.commands = append(c.commands, in.Command)
	}
}

func (c *commandSink) Close() {}

func TestTheListOfExpressionsReplacesTheTranscript(t *testing.T) {
	for _, width := range []int{70, 120} {
		sink := &commandSink{}
		m := NewModel(NewShell(context.Background(), width, sink, func() {}))
		m.Update(tea.WindowSizeMsg{Width: width, Height: 24})
		hash := func() { m.Update(tea.KeyPressMsg{Code: '#', Text: "#"}) }
		shown := func(s string) bool { return strings.Contains(ansi.Strip(m.render()), s) }
		m.Update(EventMsg{Event: events.Event{Kind: events.KindTutorText, Text: "Guten Morgen!"}})

		hash()
		if len(sink.commands) != 1 || sink.commands[0] != input.CommandListExpressions {
			t.Fatalf("commands = %v, want the list asked for once", sink.commands)
		}
		m.Update(EventMsg{Event: events.Event{Kind: events.KindExpressions}})
		if !shown("Nothing yet") {
			t.Error("an empty list does not say so")
		}
		m.Update(EventMsg{Event: events.Event{Kind: events.KindExpressions, Expressions: []events.Part{
			{Text: "mit Milch", Meaning: "with milk", Met: 2}, {Text: "Zitrone", Meaning: "lemon", Met: 1},
		}}})
		if !shown("mit Milch = with milk · 2×") || !shown("Zitrone = lemon") {
			t.Errorf("width %d: the list does not show the expressions:\n%s", width, ansi.Strip(m.render()))
		}
		if shown("Guten Morgen!") {
			t.Error("the transcript is still there")
		}
		hash()
		if !shown("Guten Morgen!") || shown("with milk") {
			t.Error("the key does not bring the transcript back")
		}
		hash()
		if len(sink.commands) != 1 {
			t.Errorf("commands = %v, want no second request: the session sends every change", sink.commands)
		}
	}
}

func TestALongListScrollsWithinItsEnds(t *testing.T) {
	m := NewModel(NewShell(context.Background(), 70, &commandSink{}, func() {}))
	m.Update(tea.WindowSizeMsg{Width: 70, Height: 24})
	var list []events.Part
	for i := range 60 {
		list = append(list, events.Part{Text: fmt.Sprintf("Wort%02d", i), Meaning: "word"})
	}
	m.Update(EventMsg{Event: events.Event{Kind: events.KindExpressions, Expressions: list}})
	press := func(code rune) string {
		m.Update(tea.KeyPressMsg{Code: code})
		return ansi.Strip(m.render())
	}
	m.Update(tea.KeyPressMsg{Code: '#', Text: "#"})
	if got := press(tea.KeyUp); !strings.Contains(got, "Wort00") {
		t.Error("scrolling above the top loses the first entry")
	}
	if got := press(tea.KeyEnd); !strings.Contains(got, "Wort59") || strings.Contains(got, "Wort00") {
		t.Error("end does not show the last entry")
	}
	if got := press(tea.KeyHome); !strings.Contains(got, "Wort00") {
		t.Error("home does not show the first entry")
	}
}

func TestASentenceToRepeatIsMarked(t *testing.T) {
	m := NewModel(NewShell(context.Background(), 100, nil, func() {}))
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	say := func(mode string) string {
		m.Update(EventMsg{Event: events.Event{Kind: events.KindState, Mode: mode}})
		m.Update(EventMsg{Event: events.Event{Kind: events.KindTutorText, Text: "Einen Tee, bitte.", Practice: true}})
		return ansi.Strip(m.render())
	}
	if strings.Contains(say("listening"), "please say") {
		t.Error("the partner's own line asks for a repeat")
	}
	if !strings.Contains(say(modeCorrecting), "please say this sentence") {
		t.Error("the sentence to repeat is not marked")
	}
}

func TestTheTurnShowsWhoSaysWhat(t *testing.T) {
	m := NewModel(NewShell(context.Background(), 100, nil, func() {}))
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	m.Update(EventMsg{Event: events.Event{Kind: events.KindTutorText, Text: "Haben Sie einen Termin?", Partner: true, Translation: "Do you have an appointment?"}})
	m.Update(EventMsg{Event: events.Event{Kind: events.KindTutorText, Text: "Ja, um zehn Uhr.", Practice: true, Translation: "Yes, at ten.", Parts: []events.Part{{Text: "um zehn Uhr", Meaning: "at ten"}}}})
	screen := func() string { return ansi.Strip(m.render()) }
	at := func(s string) int { return strings.Index(screen(), s) }

	if p, l, o := at("Haben Sie"), at("you can say:"), at("Ja, um zehn"); p < 0 || p >= l || l >= o {
		t.Errorf("want the partner, the label, then the learner's sentence:\n%s", screen())
	}
	if at("Do you have") >= 0 {
		t.Error("the partner's line is translated before the learner asks")
	}
	m.Update(tea.KeyPressMsg{Code: '+', Text: "+"})
	if at("(Do you have an appointment?)") < 0 || at("um zehn Uhr = at ten") < 0 {
		t.Errorf("the key does not explain both sentences:\n%s", screen())
	}
	m.Update(tea.KeyPressMsg{Code: '+', Text: "+"})
	if at("Do you have") >= 0 || at("= at ten") >= 0 {
		t.Error("the key does not hide both again")
	}
}
