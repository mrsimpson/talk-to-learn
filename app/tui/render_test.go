package tui_test

// The rendering contract of bb-tui, in the eyes of its client:
//
//	tui.Render(events []session.Event, width int) []string
//	                     the pure function: the same events at the same width always render the
//	                     same lines. Rendering is a client of the event stream: it holds no domain
//	                     logic, it shows what the stream says. Every event produces exactly one
//	                     line, in stream order, so nothing — a timing, a drop, a failure — can
//	                     vanish silently. Width is the terminal width in columns; at the widths of
//	                     the vectors (a large font: 120 columns) the lines are verbatim. Word
//	                     wrapping and the real terminal layout come with the Bubble Tea wiring
//	                     (GREEN); the width parameter is part of the contract from the start.
//
//	tui.NewRenderer(width int) *tui.Renderer
//	tui.Renderer              a session.Listener (Publish) that accumulates the events and whose
//	                         Lines() is Render of them. Publish never blocks: it is the synchronous
//	                         consumption point of the stream; the forwarding to a real terminal
//	                         (Bubble Tea program) comes in GREEN. No Bubble Tea type appears in
//	                         this contract.
//
// The line per event kind (pinned by the vectors in testdata/render):
//
//	transcript   "> " + text                          the learner's words
//	tutor-text   "< " + text                          the text to be spoken, verbatim: leading and
//	                                                  trailing whitespace is part of the text
//	state        "[" + mode + "]"                     the turn state; the last one is the current
//	timing       "(" + stage + " " + duration_ms + "ms)"
//	dropped      "! dropped " + text + " (" + reason + ")"   with text; without text (the empty
//	                                                          command): "! dropped (" + reason + ")"
//	failure      "! failure " + stage + ": " + text
//	anything     "? " + kind, ": " + text when the event carries text — a kind this renderer does
//	else           not know must stay visible, never vanish
//
// The vectors are event sequences transcribed from the scripted session vectors of
// app/session/testdata (the acceptance test of the session milestone); the full-turn event stream
// of a scripted session is what this package renders. The app/tui tests import app/session,
// app/tui and stdlib only: the architecture test counts test imports, and bb-tui requires only
// if-ui, so a full-turn scripted run with faked voice/LLM/store (which would need app/voice and
// app/learner) is not possible here — scripted_render_test.go runs the commands-only paths of the
// real conductor, the turn paths are pinned by the transcribed vectors.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/session"
	"github.com/mrsimpson/talk-to-learn/app/tui"
)

// acceptanceWidth is the large font width of the M2 acceptance ("renders the events of a scripted
// session at a large font width"): a large terminal font shows few columns, and the layout must
// work there. 120 columns is the width every render vector pins.
const acceptanceWidth = 120

// renderVector is the vector format: an event sequence (the if-ui wire encoding, decoded
// strictly into session.Event) and the screen lines it must render to, at a pinned width.
type renderVector struct {
	Description string          `json:"description"`
	Width       int             `json:"width"`
	Events      []session.Event `json:"events"`
	Lines       []string        `json:"lines"`
}

func loadRenderVector(t *testing.T, name string) renderVector {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "render", name))
	if err != nil {
		t.Fatalf("read render vector: %v", err)
	}
	var v renderVector
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("decode render vector %s: %v", name, err)
	}
	if v.Width < 100 {
		t.Fatalf("render vector %s pins width %d: the acceptance is a large font width (100+ columns)", name, v.Width)
	}
	if len(v.Events) == 0 || len(v.Lines) == 0 {
		t.Fatalf("render vector %s is empty", name)
	}
	return v
}

func renderVectorNames(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join("testdata", "render"))
	if err != nil {
		t.Fatalf("read testdata/render: %v", err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		t.Fatal("no render vectors in testdata/render")
	}
	return names
}

func formatLines(lines []string) string {
	var b strings.Builder
	for i, l := range lines {
		fmt.Fprintf(&b, "  %d: %q\n", i, l)
	}
	return b.String()
}

// TestRenderVectors is the rendering acceptance, vector-driven: every vector is the event stream
// of a scripted session (transcribed from app/session/testdata) and the exact screen at its
// pinned large font width.
func TestRenderVectors(t *testing.T) {
	for _, name := range renderVectorNames(t) {
		t.Run(name, func(t *testing.T) {
			v := loadRenderVector(t, name)
			got := tui.Render(v.Events, v.Width)
			if len(got) != len(v.Events) {
				t.Errorf("Render gave %d lines for %d events: every event must produce exactly one line\n%s",
					len(got), len(v.Events), formatLines(got))
			}
			if !reflect.DeepEqual(got, v.Lines) {
				t.Errorf("Render(events, %d):\n got:\n%s\nwant:\n%s", v.Width, formatLines(got), formatLines(v.Lines))
			}
		})
	}
}

// TestRenderCoversEveryEventKind pins the coverage of the vector set: every event kind of if-ui
// and every drop reason is rendered by at least one vector. A new event kind without a vector
// fails here: nothing may vanish silently.
func TestRenderCoversEveryEventKind(t *testing.T) {
	seenKinds := map[session.EventKind]bool{}
	seenReasons := map[string]bool{}
	for _, name := range renderVectorNames(t) {
		v := loadRenderVector(t, name)
		for _, e := range v.Events {
			seenKinds[e.Kind] = true
			if e.Kind == session.KindDropped {
				seenReasons[e.Reason] = true
			}
		}
	}
	for _, kind := range []session.EventKind{
		session.KindTranscript, session.KindState, session.KindTiming,
		session.KindTutorText, session.KindDropped, session.KindFailure,
	} {
		if !seenKinds[kind] {
			t.Errorf("no render vector renders a %q event", kind)
		}
	}
	for _, reason := range []string{session.ReasonBargeIn, session.ReasonUnknownCommand, session.ReasonNothingSpoken} {
		if !seenReasons[reason] {
			t.Errorf("no render vector renders a dropped event with reason %q", reason)
		}
	}
}

// TestRenderScriptedSessionAtLargeFontWidth is the M2 acceptance in one place: the event stream
// of a scripted session (one full turn, transcribed from the session's scripted vectors) rendered
// at the large font width, with the tutor text verbatim — whitespace included, never normalized.
func TestRenderScriptedSessionAtLargeFontWidth(t *testing.T) {
	v := loadRenderVector(t, "turn_end_to_end.json")
	got := tui.Render(v.Events, acceptanceWidth)
	if !reflect.DeepEqual(got, v.Lines) {
		t.Errorf("Render(events, %d):\n got:\n%s\nwant:\n%s", acceptanceWidth, formatLines(got), formatLines(v.Lines))
	}
	const tutorLine = "< Sehr gut,  du möchtest ein Brot kaufen. "
	found := false
	for _, l := range got {
		if l == tutorLine {
			found = true
		}
	}
	if !found {
		t.Errorf("the tutor text is not on screen verbatim (double space and trailing space included): %s", formatLines(got))
	}
}

func TestRenderEmptyStream(t *testing.T) {
	if lines := tui.Render(nil, acceptanceWidth); len(lines) != 0 {
		t.Errorf("Render(nil) = %q, want no lines", lines)
	}
}

// TestRenderUnknownEventKindStaysVisible: the event vocabulary of if-ui can grow; a kind this
// renderer does not know must render as a visible placeholder, never vanish.
func TestRenderUnknownEventKindStaysVisible(t *testing.T) {
	got := tui.Render([]session.Event{{Kind: session.EventKind("level-up")}}, acceptanceWidth)
	want := []string{"? level-up"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Render = %q, want %q", got, want)
	}
	got = tui.Render([]session.Event{{Kind: session.EventKind("level-up"), Text: "B1"}}, acceptanceWidth)
	want = []string{"? level-up: B1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Render = %q, want %q", got, want)
	}
}

// TestRendererIsTheListenerOfTheStream pins the consumption point: the Renderer is a
// session.Listener (the session calls Publish synchronously and it must not block), and its
// Lines are exactly Render of the published events.
func TestRendererIsTheListenerOfTheStream(t *testing.T) {
	var _ session.Listener = (*tui.Renderer)(nil)

	if lines := tui.NewRenderer(acceptanceWidth).Lines(); len(lines) != 0 {
		t.Errorf("a fresh Renderer renders %q, want no lines", lines)
	}

	v := loadRenderVector(t, "llm_failure.json")
	r := tui.NewRenderer(acceptanceWidth)
	for _, e := range v.Events {
		r.Publish(e)
	}
	got := r.Lines()
	if !reflect.DeepEqual(got, v.Lines) {
		t.Errorf("Renderer.Lines after the stream:\n got:\n%s\nwant:\n%s", formatLines(got), formatLines(v.Lines))
	}
}
