package tui_test

// WHY: the first live run showed the tutor's replies cut at ~78 columns — nothing wrapped, so the
// width parameter was a promise without behavior. D3 makes the width real at the tea boundary:
// Model.View wraps the shell's lines at the window width, while Shell.View stays the semantic
// one-line-per-event stream, so the existing shell and render pins are untouched by construction.
// The wrap is greedy — every line ends at the last space that fits within the width — a word
// longer than the width is hard-broken at exactly the width, prefix markers ("> ", "< ", "[", "(")
// count toward the width, continuation lines carry no marker and no indent, lines at or under the
// width stay byte-identical, width <= 0 disables wrapping, and wrapping never loses or reorders a
// character. The tests drive the real Model headlessly — Update delivers the messages, View is
// read as a string — so every pin below is observable behavior, not an implementation detail.

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	"charm.land/bubbletea/v2"
	"github.com/mrsimpson/talk-to-learn/app/session"
	"github.com/mrsimpson/talk-to-learn/app/tui"
)

// WHY: the tutor text for the wrap pins: German with umlauts before the first break, so the pinned
// break positions count the width in RUNES (byte counting would break a column earlier — every
// umlaut shifts the columns by one), and no word is long enough to be hard-broken. The same text
// also serves the non-positive-width pin.
const longTutorText = "Grüß dich, ich habe eine Frage zu den vier Umlauten in diesem deutschen Beispielsatz, denn sie sind so schön schwer auszusprechen."

// WHY: the learner's line for the input-line pin: starts with a letter that is no command key —
// on an empty line r, l and q are commands, so the first rune must be text.
const longInputLine = "Ich möchte heute Abend eine leckere Suppe kochen und dafür frisches Gemüse aus dem Garten kaufen."

// WHY: 60 runes including an umlaut — longer than every width the tests set and without a space
// inside, so only a hard break can fit it on screen.
const oversizedWord = "Donaudampfschifffahrtsgesellschaftskapitänswartegesellschaft"

// WHY: the initial-width pin's two texts — the first renders to 87 columns (longer than 80, so a
// model-internal default of 80 would wrap it, while the shell's width is 120 and it stays), the
// second to 150 columns, which must break at 120.
const (
	initialWidthMidText  = "Ein Satz der länger ist als vierzig Zeichen, aber deutlich kürzer als hundertzwanzig."
	initialWidthLongText = "Heute üben wir wieder den Konjunktiv, und du solltest dabei daran denken, dass die Verben am Ende des Satzes stehen und die Höflichkeit immer zählt."
)

// WHY: the screen counts columns, not bytes — every wrapped line must fit the width measured in
// runes; the exact pins catch a wrong break today, this invariant keeps catching it if the pins
// are ever relaxed.
func assertLinesFitWidth(t *testing.T, content string, width int) {
	t.Helper()
	for i, line := range strings.Split(content, "\n") {
		if n := utf8.RuneCountInString(line); n > width {
			t.Errorf("wrapped line %d holds %d runes, more than the width %d: %q", i, n, width, line)
		}
	}
}

// WHY: the core pin — a WindowSizeMsg sets the width the View wraps at. The tutor line is longer
// than 40 columns, so the view breaks it greedily: every line ends at the last space that fits
// within 40 columns, the marker "< " counts toward the width, the continuation lines carry no
// marker and no indent, and the lines rejoin — with the break spaces put back — to the original
// rendered line: no character is lost or reordered.
func TestModelViewWrapsLongLinesAtWindowSize(t *testing.T) {
	m, _, _, _ := newTestModel(t)

	m.Update(tea.WindowSizeMsg{Width: 40, Height: 24})
	m.Update(tui.EventMsg{Event: session.Event{Kind: session.KindTutorText, Text: longTutorText}})

	want := strings.Join([]string{
		"< Grüß dich, ich habe eine Frage zu den",
		"vier Umlauten in diesem deutschen",
		"Beispielsatz, denn sie sind so schön",
		"schwer auszusprechen.",
	}, "\n")
	content := m.View().Content
	if content != want {
		t.Errorf("View after WindowSizeMsg(40):\n got: %q\nwant: %q", content, want)
	}
	assertLinesFitWidth(t, content, 40)

	// WHY: the no-loss pin — every break in this line is a single consumed space, so joining the
	// wrapped lines with one space each must reproduce the original rendered line exactly.
	rendered := "< " + longTutorText
	if joined := strings.Join(strings.Split(content, "\n"), " "); joined != rendered {
		t.Errorf("the wrapped lines rejoin to %q, want the original line %q", joined, rendered)
	}
}

// WHY: the input line is part of the view and the "> " marker counts toward the width like every
// other marker; after Submit the committed line returns as the conductor's transcript event and
// must wrap exactly the way the input line wrapped — same marker, same breaks.
func TestModelViewWrapsTheInputLine(t *testing.T) {
	shell, pump, _, _ := newTestShell(t)
	m := tui.NewModel(shell)

	for _, r := range longInputLine {
		m.Update(pressRune(r))
	}
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 24})

	wrapped := strings.Join([]string{
		"> Ich möchte heute Abend eine leckere",
		"Suppe kochen und dafür frisches Gemüse",
		"aus dem Garten kaufen.",
	}, "\n")
	if got := m.View().Content; got != wrapped {
		t.Errorf("View with the typed line:\n got: %q\nwant: %q", got, wrapped)
	}
	assertLinesFitWidth(t, m.View().Content, 40)

	m.Update(pressEnter())
	got := awaitNext(t, startNext(pump, context.Background()))
	if got.err != nil {
		t.Fatalf("Next = %v, want the submitted line", got.err)
	}
	if got.in.Text != longInputLine {
		t.Errorf("the pump received %q, want the typed line verbatim %q", got.in.Text, longInputLine)
	}

	m.Update(tui.EventMsg{Event: session.Event{Kind: session.KindTranscript, Text: longInputLine}})
	if after := m.View().Content; after != wrapped {
		t.Errorf("View after Submit and the transcript event:\n got: %q\nwant: %q — the committed line must wrap like the input line did", after, wrapped)
	}
}

// WHY: a word longer than the width has no space to break at — it is hard-broken at exactly the
// width. The marker's own space is the last space that fits within 40 columns, so the marker keeps
// its own line and the oversized word starts on the next: the 60-rune word becomes chunks of
// exactly 40 and 20 runes. No character is lost: the marker line, the consumed marker space and
// the two word chunks rejoin to the original rendered line.
func TestModelViewHardBreaksOversizedWords(t *testing.T) {
	m, _, _, _ := newTestModel(t)

	m.Update(tea.WindowSizeMsg{Width: 40, Height: 24})
	m.Update(tui.EventMsg{Event: session.Event{Kind: session.KindTutorText, Text: oversizedWord}})

	want := strings.Join([]string{
		"<",
		"Donaudampfschifffahrtsgesellschaftskapit",
		"änswartegesellschaft",
	}, "\n")
	content := m.View().Content
	if content != want {
		t.Errorf("View with the oversized word:\n got: %q\nwant: %q", content, want)
	}
	assertLinesFitWidth(t, content, 40)

	// WHY: the no-loss pin — the soft break consumed the marker's space and the hard break
	// consumes nothing: marker + " " + chunk + chunk must be the original rendered line.
	lines := strings.Split(content, "\n")
	if len(lines) == 3 {
		if joined := lines[0] + " " + lines[1] + lines[2]; joined != "< "+oversizedWord {
			t.Errorf("the hard-broken line rejoins to %q, want the original %q", joined, "< "+oversizedWord)
		}
	}
}

// WHY: the regression pin against gratuitous rewrapping — a line at or under the width is
// byte-identical to the shell's own join, double spaces included: the view never normalizes,
// trims or re-breaks a line that fits. The transcript line holds exactly 40 columns and pins the
// boundary: exactly the width fits, verbatim.
func TestModelViewKeepsShortLinesVerbatim(t *testing.T) {
	m, shell, _, _ := newTestModel(t)

	m.Update(tea.WindowSizeMsg{Width: 40, Height: 24})
	m.Update(tui.EventMsg{Event: session.Event{Kind: session.KindState, Mode: "listening"}})
	m.Update(tui.EventMsg{Event: session.Event{Kind: session.KindTiming, Stage: session.StageLLM, DurationMS: 700}})
	m.Update(tui.EventMsg{Event: session.Event{Kind: session.KindTutorText, Text: "Sehr gut,  du hast es gut gemacht."}})
	m.Update(tui.EventMsg{Event: session.Event{Kind: session.KindTranscript, Text: "Übe bitte laut und deutlich jeden Laut"}})
	for _, r := range "hallo" {
		m.Update(pressRune(r))
	}

	want := strings.Join([]string{
		"[listening]",
		"(llm 700ms)",
		"< Sehr gut,  du hast es gut gemacht.",
		"> Übe bitte laut und deutlich jeden Laut",
		"> hallo",
	}, "\n")
	content := m.View().Content
	if content != want {
		t.Errorf("View:\n got: %q\nwant: %q", content, want)
	}
	if joined := strings.Join(shell.View(), "\n"); content != joined {
		t.Errorf("View = %q, want exactly the shell's lines joined: %q", content, joined)
	}
}

// WHY: before any WindowSizeMsg the Model wraps at the width the shell was constructed with — the
// production wiring constructs the shell at the configured initial width (run.Config.InitialWidth,
// 80 from main), so the first frames wrap at the configured width instead of a default of the
// model's own. The pin: the test shell is constructed at the acceptance width 120, so a line of
// 87 runes stays verbatim — ruling out a narrower default like 80 — and the 150-rune line breaks
// at 120.
func TestModelViewWithoutWindowSizeUsesInitialWidth(t *testing.T) {
	m, _, _, _ := newTestModel(t)

	m.Update(tui.EventMsg{Event: session.Event{Kind: session.KindTutorText, Text: initialWidthMidText}})
	m.Update(tui.EventMsg{Event: session.Event{Kind: session.KindTutorText, Text: initialWidthLongText}})

	want := strings.Join([]string{
		"< Ein Satz der länger ist als vierzig Zeichen, aber deutlich kürzer als hundertzwanzig.",
		"< Heute üben wir wieder den Konjunktiv, und du solltest dabei daran denken, dass die Verben am Ende des Satzes stehen",
		"und die Höflichkeit immer zählt.",
	}, "\n")
	content := m.View().Content
	if content != want {
		t.Errorf("View without any WindowSizeMsg:\n got: %q\nwant: %q", content, want)
	}
	assertLinesFitWidth(t, content, acceptanceWidth)

	// WHY: the no-loss pin for the 120-column break — the two halves rejoin with the consumed
	// space put back.
	lines := strings.Split(content, "\n")
	if len(lines) == 3 {
		if joined := lines[1] + " " + lines[2]; joined != "< "+initialWidthLongText {
			t.Errorf("the wrapped line rejoins to %q, want the original %q", joined, "< "+initialWidthLongText)
		}
	}
}

// WHY: width <= 0 is the defensive off switch — a terminal reporting a zero or broken size must
// not collapse every line to nothing: the view keeps every line verbatim, exactly as the view
// looked before wrapping existed.
func TestModelViewNonPositiveWidthDisablesWrapping(t *testing.T) {
	m, _, _, _ := newTestModel(t)

	verbatim := "< " + longTutorText
	m.Update(tui.EventMsg{Event: session.Event{Kind: session.KindTutorText, Text: longTutorText}})

	m.Update(tea.WindowSizeMsg{Width: 0, Height: 24})
	if got := m.View().Content; got != verbatim {
		t.Errorf("View after WindowSizeMsg(0):\n got: %q\nwant: the line verbatim %q", got, verbatim)
	}

	m.Update(tea.WindowSizeMsg{Width: -10, Height: 24})
	if got := m.View().Content; got != verbatim {
		t.Errorf("View after WindowSizeMsg(-10):\n got: %q\nwant: the line still verbatim %q", got, verbatim)
	}
}
