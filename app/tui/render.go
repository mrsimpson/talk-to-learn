package tui

import (
	"fmt"

	"github.com/mrsimpson/talk-to-learn/app/session"
)

// WHY: the line vocabulary — one semantic line per event, in stream order, so nothing — a drop,
// a failure — can vanish silently. The timing is the deliberate exception (user decision, live
// test: the milliseconds are clutter): the stream still carries every measurement, the screen
// shows none. The model's View wraps these lines and styles them — styling happens after wrapping,
// so the escape codes never enter the width count.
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
