package tui_test

// WHY: commands-only on purpose — the architecture test counts test imports and bb-tui requires
// only if-ui, so app/tui may not import voice/learner fakes, not even in tests. The commands-only
// paths touch no other port, so the REAL conductor runs here with nil Voice/LLM/Store; the turn
// paths are pinned by the vectors transcribed from the session's scripted vectors.

import (
	"context"
	"io"
	"reflect"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/session"
	"github.com/mrsimpson/talk-to-learn/app/tui"
)

// WHY: test machinery, not a contract — no channels, so the test is deterministic.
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

// WHY: the script has no transcripts, so no duration is ever measured; the clock only has to
// exist — the conductor never reads the system clock.
type fixedClock struct{}

func (fixedClock) Now() time.Time { return time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC) }

func TestRendererConsumesARealScriptedSession(t *testing.T) {
	renderer := tui.NewRenderer(acceptanceWidth)
	src := &scriptSource{inputs: []session.Input{
		{Kind: session.InputCommand, Command: session.CommandRepeatTarget},
		{Kind: session.InputCommand, Command: session.CommandListenAgain},
		{Kind: session.InputCommand, Command: session.Command("rewind")},
	}}

	s := session.New(session.Deps{
		User:     "learner-1",
		Inputs:   src,
		Clock:    fixedClock{},
		Listener: renderer,
		// WHY: nil is safe — this script touches no other port.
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
