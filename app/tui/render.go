// The screen of if-terminal: the event stream rendered to lines. Rendering is a client of the
// event stream: it holds no domain logic, it shows what the stream says.
package tui

import (
	"fmt"

	"github.com/mrsimpson/talk-to-learn/app/session"
)

// Render renders the events of the stream to screen lines: one line per event, in stream order, so
// nothing — a timing, a drop, a failure — can vanish silently. Width is the terminal width in
// columns and is CURRENTLY NOT USED: every line is verbatim and may exceed it. Word wrapping and
// the real terminal layout come with the Bubble Tea wiring; the parameter is part of the contract
// from the start so callers do not change when wrapping lands.
func Render(events []session.Event, width int) []string {
	lines := make([]string, 0, len(events))
	for _, e := range events {
		lines = append(lines, renderLine(e))
	}
	return lines
}

// renderLine renders one event to exactly one line. The tutor text is verbatim: leading and
// trailing whitespace is part of the text. A kind this renderer does not know renders as a visible
// placeholder — a kind the vocabulary grows into must never vanish.
func renderLine(e session.Event) string {
	switch e.Kind {
	case session.KindTranscript:
		return "> " + e.Text
	case session.KindTutorText:
		return "< " + e.Text
	case session.KindState:
		return "[" + e.Mode + "]"
	case session.KindTiming:
		return fmt.Sprintf("(%s %dms)", e.Stage, e.DurationMS)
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

// Renderer is the session.Listener of the stream: it accumulates the events it is given, and its
// Lines are Render of them. Publish never blocks — it is the synchronous consumption point of the
// stream; the forwarding to a real terminal (a Bubble Tea program) comes with the wiring.
//
// SINGLE GOROUTINE (M2): Publish is an unlocked append. It is safe for the synchronous conductor
// and for tests, but NOT for concurrent Publish and Lines from different goroutines, and the
// accumulator grows without bound. The shell increment forwards into the Bubble Tea program
// instead of accumulating here and bounds the view.
type Renderer struct {
	width  int
	events []session.Event
}

// NewRenderer returns a Renderer that renders the stream at the given terminal width.
func NewRenderer(width int) *Renderer {
	return &Renderer{width: width}
}

// Publish implements session.Listener: it accumulates one event of the stream. It does not block.
func (r *Renderer) Publish(e session.Event) {
	r.events = append(r.events, e)
}

// Lines renders the events published so far.
func (r *Renderer) Lines() []string {
	return Render(r.events, r.width)
}
