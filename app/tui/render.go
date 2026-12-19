package tui

import (
	"fmt"

	"github.com/mrsimpson/talk-to-learn/app/session"
)

// WHY: one line per event, in stream order, so nothing — a drop, a failure — can vanish
// silently. The timing is the deliberate exception (user decision, live test: the milliseconds
// are clutter): the stream still carries every measurement, the screen shows none. Width is part
// of the contract but stays unused here: the wrapping landed at the tea boundary instead (see
// Model.View) — Render renders the semantic lines, the VIEW wraps them, and this verbatim
// one-line-per-event output is what every render pin holds.
func Render(events []session.Event, width int) []string {
	lines := make([]string, 0, len(events))
	for _, e := range events {
		if e.Kind == session.KindTiming {
			continue
		}
		lines = append(lines, renderLine(e))
	}
	return lines
}

// WHY: the tutor text is verbatim — leading and trailing whitespace is part of the text; a kind
// the vocabulary grows into renders as a visible placeholder, it must never vanish.
func renderLine(e session.Event) string {
	switch e.Kind {
	case session.KindTranscript:
		return "> " + e.Text
	case session.KindTutorText:
		// WHY: the practice sentence — the one the learner must say — gets its own arrow line,
		// distinct from the mother-tongue guidance, so the learner can see at a glance what to
		// say; guidance stays the "<" tutor line. The gloss, when the event carries one, follows
		// in brackets (user's live test: the full translation beside the sentence).
		if e.Practice {
			if e.Translation != "" {
				return "→ " + e.Text + " (" + e.Translation + ")"
			}
			return "→ " + e.Text
		}
		return "< " + e.Text
	case session.KindState:
		return "[" + e.Mode + "]"
	case session.KindDifficulty:
		// WHY: the capability model's current target as a status line — the level, the sentence
		// cap and the count of demonstrated words, so the learner watches the adaptation happen
		// (the count grows when a repeat demonstrates the target).
		return fmt.Sprintf("[difficulty %s, max %d words, %d known]", e.Level, e.MaxSentenceWords, e.KnownWords)
	case session.KindDropped:
		if e.Text == "" {
			return "! dropped (" + e.Reason + ")"
		}
		return "! dropped " + e.Text + " (" + e.Reason + ")"
	case session.KindFailure:
		return fmt.Sprintf("! failure %s: %s", e.Stage, e.Text)
	default:
		if e.Text != "" {
			return "? " + string(e.Kind) + ": " + e.Text
		}
		return "? " + string(e.Kind)
	}
}

// WHY: SINGLE GOROUTINE (M2) — Publish is an unlocked append: safe for the synchronous conductor
// and for tests, NOT for concurrent Publish and Lines, and the accumulator grows without bound;
// the real shell forwards into the Bubble Tea program instead of accumulating here.
type Renderer struct {
	width  int
	events []session.Event
}

func NewRenderer(width int) *Renderer {
	return &Renderer{width: width}
}

func (r *Renderer) Publish(e session.Event) {
	r.events = append(r.events, e)
}

func (r *Renderer) Lines() []string {
	return Render(r.events, r.width)
}
