package tui_test

// WHY: the D3 judge's P2 — wrapLine scans for the break space starting at width-1, so a space
// at index EXACTLY width is never considered: a word ending exactly at the width is followed
// by that space, the line before it fits, and that space is the one the break should consume —
// but the scan misses it, breaks at an earlier space (or hard-breaks), wastes a column and
// leaves a leading space on the continuation. These pins state the FIXED spec — the greedy
// scan also considers index width — so they fail against today's code; the near-miss pins
// state what a space at width+1 must NOT change to, proving the fix stays surgical. Every
// expected literal was cross-checked against an independent implementation of the wrap spec.

import (
	"strings"
	"testing"

	"charm.land/bubbletea/v2"
	"github.com/mrsimpson/talk-to-learn/app/session"
	"github.com/mrsimpson/talk-to-learn/app/tui"
)

// WHY: the boundary case, the judge's repro driven through the real view — every rendered line
// carries its marker, so the geometry is computed on the rendered line "> " + text. The 40 a's
// fill columns 2..41 and the break space sits at segment index 40 = width: the fixed scan
// consumes it, the a-line stays a full 40 columns and the b-line starts with the word, not a
// space. Today's scan misses that space, hard-breaks the a-run and leaves " bbbbbbbbbb" on the
// continuation — the leading space is the defect. The lines rejoin with the break spaces put
// back, so no character is lost or reordered.
func TestWrapUsesASpaceAtExactlyTheWidth(t *testing.T) {
	m, _, _, _ := newTestModel(t)

	text := strings.Repeat("a", 40) + " " + strings.Repeat("b", 10)
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 24})
	m.Update(tui.EventMsg{Event: session.Event{Kind: session.KindTranscript, Text: text}})

	want := strings.Join([]string{
		">",
		strings.Repeat("a", 40),
		strings.Repeat("b", 10),
	}, "\n")
	content := m.View().Content
	if content != want {
		t.Errorf("View with the boundary line:\n got: %q\nwant: %q — the space at index width is the break", content, want)
	}
	assertLinesFitWidth(t, content, 40)

	// WHY: the no-loss pin — the marker's space and the boundary space are both consumed breaks,
	// so joining the wrapped lines with one space each reproduces the original rendered line.
	lines := strings.Split(content, "\n")
	if len(lines) == 3 {
		if joined := strings.Join(lines, " "); joined != "> "+text {
			t.Errorf("the wrapped lines rejoin to %q, want the original line %q", joined, "> "+text)
		}
	}
}

// WHY: the same boundary in real German tutor text — the marker "< " counts toward the width, so
// the first word is 38 runes and ends exactly at the boundary: the space after it sits at
// rendered index 40 = width. The fixed scan consumes it and "< " + word is ONE 40-rune line;
// today's scan misses that space, finds only the marker's own space and renders an orphan "<"
// above a 38-rune word — the wasted column made visible. Every break in this text is at a word
// boundary, so no continuation may start with a space, and the lines rejoin with the consumed
// spaces put back.
func TestWrapBoundaryGermanTextEndsAtTheWidth(t *testing.T) {
	m, _, _, _ := newTestModel(t)

	const germanText = "Kraftfahrzeughaftpflichtversicherungen sind heute länger geworden, weil die Behörde die Prüfung verschärft hat."
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 24})
	m.Update(tui.EventMsg{Event: session.Event{Kind: session.KindTutorText, Text: germanText}})

	want := strings.Join([]string{
		"< Kraftfahrzeughaftpflichtversicherungen",
		"sind heute länger geworden, weil die",
		"Behörde die Prüfung verschärft hat.",
	}, "\n")
	content := m.View().Content
	if content != want {
		t.Errorf("View with the boundary German text:\n got: %q\nwant: %q", content, want)
	}
	assertLinesFitWidth(t, content, 40)

	lines := strings.Split(content, "\n")
	for i, line := range lines {
		if i > 0 && strings.HasPrefix(line, " ") {
			t.Errorf("continuation line %d starts with a space: %q — a word-boundary break consumed it", i, line)
		}
	}
	if len(lines) == 3 {
		if joined := strings.Join(lines, " "); joined != "< "+germanText {
			t.Errorf("the wrapped lines rejoin to %q, want the original line %q", joined, "< "+germanText)
		}
	}
}

// WHY: the surgical guard — a space at width+1 is NOT consumable: the fixed scan considers
// index width at most, so these lines must break exactly as today's rules give. Case one: 41
// a's push the space past the boundary, no space remains within the width, the word
// hard-breaks at 40 and the continuation keeps the leftover "a bbbbb". Case two: the 34 a's
// end at index 40 and their space falls at width+1, so the earlier space after "Wort" is the
// break and the short tail stays verbatim. Both pins pass today AND in GREEN — if the fix ever
// reaches past index width, one of them moves.
func TestWrapBoundaryNearMissesUnchanged(t *testing.T) {
	m, _, _, _ := newTestModel(t)

	firstText := strings.Repeat("a", 41) + " " + strings.Repeat("b", 5)
	secondText := "Wort " + strings.Repeat("a", 34) + " " + strings.Repeat("b", 3)
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 24})
	m.Update(tui.EventMsg{Event: session.Event{Kind: session.KindTranscript, Text: firstText}})
	m.Update(tui.EventMsg{Event: session.Event{Kind: session.KindTranscript, Text: secondText}})

	want := strings.Join([]string{
		">",
		strings.Repeat("a", 40),
		"a bbbbb",
		"> Wort",
		strings.Repeat("a", 34) + " bbb",
	}, "\n")
	content := m.View().Content
	if content != want {
		t.Errorf("View with the near-miss lines:\n got: %q\nwant: %q — a space at width+1 must not change the breaks", content, want)
	}
	assertLinesFitWidth(t, content, 40)

	// WHY: the no-loss pins — the first case's second break is a hard break and consumes
	// nothing, the second case's break consumes the single space after "Wort".
	lines := strings.Split(content, "\n")
	if len(lines) == 5 {
		if joined := lines[0] + " " + lines[1] + lines[2]; joined != "> "+firstText {
			t.Errorf("the hard-broken line rejoins to %q, want the original %q", joined, "> "+firstText)
		}
		if joined := lines[3] + " " + lines[4]; joined != "> "+secondText {
			t.Errorf("the wrapped line rejoins to %q, want the original %q", joined, "> "+secondText)
		}
	}
}
