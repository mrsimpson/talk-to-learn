package tui_test

// The acceptance criterion of M2 — "renders the events of a scripted session at a large font
// width" — from the consumption side: the Renderer is the session.Listener of a REAL scripted
// session (the real conductor, app/session.Session, with an injected clock and a scripted input
// source), and the lines on screen are what the event stream said.
//
// This script is commands-only, on purpose. A full-turn script needs fakes for if-voice and
// if-store (app/voice, app/learner), and the architecture test counts test imports too: bb-tui
// requires only if-ui, so app/tui may not import those packages, not even in tests. The
// commands-only paths of the conductor (a machine step, a session-level command, an unknown
// command) touch no other port, so the real conductor runs here with nil Voice/LLM/Store. The
// turn paths of the stream are pinned by the vectors transcribed from the session's scripted
// vectors (render_test.go); together the two cover the acceptance.

import (
	"context"
	"io"
	"reflect"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/session"
	"github.com/mrsimpson/talk-to-learn/app/tui"
)

// scriptSource hands out a fixed script of inputs and then ends with io.EOF. It is test machinery,
// not a contract; no channels, so the test is deterministic.
type scriptSource struct{ inputs []session.Input }

func (s *scriptSource) Next(ctx context.Context) (session.Input, error) {
	if err := ctx.Err(); err != nil {
		return session.Input{}, err
	}
	if len(s.inputs) == 0 {
		return session.Input{}, io.EOF
	}
	in := s.inputs[0]
	s.inputs = s.inputs[1:]
	return in, nil
}

func (s *scriptSource) DrainTurnEnds() []session.Input { return nil }

// fixedClock: the script has no transcripts, so no duration is ever measured; the clock only has
// to exist (the conductor never reads the system clock).
type fixedClock struct{}

func (fixedClock) Now() time.Time { return time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC) }

func TestRendererConsumesARealScriptedSession(t *testing.T) {
	renderer := tui.NewRenderer(acceptanceWidth)
	src := &scriptSource{inputs: []session.Input{
		// repeat-target in the fresh machine: a machine step, so the (unchanged) state is
		// published — the screen shows the turn state.
		{Kind: session.InputCommand, Command: session.CommandRepeatTarget},
		// listen-again before anything was spoken: dropped visibly, reason nothing-spoken.
		{Kind: session.InputCommand, Command: session.CommandListenAgain},
		// A command outside the session vocabulary: the session rejects it visibly; the screen
		// shows the rejection with the command as sent.
		{Kind: session.InputCommand, Command: session.Command("rewind")},
	}}

	s := session.New(session.Deps{
		User:     "learner-1",
		Inputs:   src,
		Clock:    fixedClock{},
		Listener: renderer,
		// Voice, LLM and Store are nil: this script touches no other port.
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Run(ctx); err != nil {
		t.Fatalf("Run = %v, want a clean end of the script", err)
	}

	want := []string{
		"[listening]",
		"! dropped listen-again (nothing-spoken)",
		"! dropped rewind (unknown-command)",
	}
	got := renderer.Lines()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the screen after the scripted session:\n got:\n%s\nwant:\n%s", formatLines(got), formatLines(want))
	}
}
