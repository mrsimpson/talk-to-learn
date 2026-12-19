package tui_test

// WHY: the architecture test counts test imports and bb-tui requires only if-ui, so app/tui may
// not import voice/learner fakes, not even in tests — the turn paths are pinned by the vectors
// transcribed from the session's scripted vectors, the commands-only paths run in
// scripted_render_test.go.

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

// WHY: a large terminal font shows few columns and the layout must work there; 120 is the width
// every render vector pins.
const acceptanceWidth = 120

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

func TestRenderVectors(t *testing.T) {
	for _, name := range renderVectorNames(t) {
		t.Run(name, func(t *testing.T) {
			v := loadRenderVector(t, name)
			got := tui.Render(v.Events, v.Width)
			// WHY: the timing is the one event without a line on screen (the live test called the
			// millisecond noise clutter) — every other event still produces exactly one line.
			wantLines := 0
			for _, e := range v.Events {
				if e.Kind != session.KindTiming {
					wantLines++
				}
			}
			if len(got) != wantLines {
				t.Errorf("Render gave %d lines for %d events: every event but a timing must produce exactly one line\n%s",
					len(got), wantLines, formatLines(got))
			}
			if !reflect.DeepEqual(got, v.Lines) {
				t.Errorf("Render(events, %d):\n got:\n%s\nwant:\n%s", v.Width, formatLines(got), formatLines(v.Lines))
			}
		})
	}
}

// WHY: a new event kind without a vector fails here — nothing may vanish silently.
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
	for _, reason := range []string{session.ReasonUnknownCommand, session.ReasonNothingSpoken} {
		if !seenReasons[reason] {
			t.Errorf("no render vector renders a dropped event with reason %q", reason)
		}
	}
}

// WHY: the tutor text must appear verbatim — whitespace included, never normalized (the case
// defeats trimming).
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

// WHY: the timing lines left the screen after the live test ("useless and clutter it") — the
// stream still carries every timing for measurement, but the view renders none of them.
func TestRenderHidesTimingLines(t *testing.T) {
	events := []session.Event{
		{Kind: session.KindTranscript, Text: "hallo"},
		{Kind: session.KindTiming, Stage: session.StageListen, DurationMS: 1200},
		{Kind: session.KindState, Mode: "awaiting-llm"},
		{Kind: session.KindTiming, Stage: session.StageLLM, DurationMS: 800},
		{Kind: session.KindTutorText, Text: "Sehr gut"},
		{Kind: session.KindTiming, Stage: session.StageSpeak, DurationMS: 600},
	}
	want := []string{"> hallo", "[awaiting-llm]", "< Sehr gut"}
	if got := tui.Render(events, acceptanceWidth); !reflect.DeepEqual(got, want) {
		t.Errorf("Render = %q, want %q: a timing event must produce no line", got, want)
	}
}

// WHY: the event vocabulary of if-ui can grow; an unknown kind must stay visible, never vanish.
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
