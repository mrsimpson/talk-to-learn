package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mrsimpson/talk-to-learn/app/session"
)

// WHY: the transcript is a chat, not a log — each conversational event becomes one or more styled
// lines with a speaker bar, wrapped at the pane width. The machine's own status (state, difficulty)
// lives in the header, and the timings stay off the screen entirely (the stream carries them, the
// view shows none), so transcriptLines returns nil for those kinds. Wrapping happens on the plain
// text and the styling is applied per wrapped line, so escape bytes never enter the width count.

// WHY: the learner's words get their own bar and colour, the practice sentence a bold green one
// with the gloss on its own indented line (a second line reads cleaner than a mixed-style line and
// survives wrapping), and the guidance a quiet bar — the three layers the eye learns at a glance.
func transcriptLines(e session.Event, width int) []string {
	if width < 4 {
		width = 4
	}
	textW := width - 2
	switch e.Kind {
	case session.KindTranscript:
		return chatLines(stLearnerBar.Render("▎"), stLearner, e.Text, textW)
	case session.KindTutorText:
		if e.Practice {
			lines := chatLines(stPractice.Render("▎"), stPractice, e.Text, textW)
			if e.Translation != "" {
				lines = append(lines, glossLines("("+e.Translation+")", textW)...)
			}
			return lines
		}
		if e.Partner {
			return chatLines(stTutorBar.Render("▎"), stPartner, e.Text, textW)
		}
		return chatLines(stTutorBar.Render("▎"), lipgloss.NewStyle(), e.Text, textW)
	case session.KindDropped:
		line := "! dropped"
		if e.Text != "" {
			line += " " + e.Text
		}
		if e.Reason != "" {
			line += " (" + e.Reason + ")"
		}
		return []string{stDropped.Render(line)}
	case session.KindFailure:
		return []string{stFailure.Render(fmt.Sprintf("! %s: %s", e.Stage, e.Text))}
	case session.KindState:
		// WHY: the machine's step is part of the conversation's story — a faint line, not a
		// banner, so the learner watches the tutor think (awaiting-llm), judge (judging) and
		// settle (listening) without the lines shouting over what was said.
		return []string{stQuiet.Render("· " + e.Mode)}
	default:
		// WHY: difficulty and timing are the header's, the panel's and the stream's business, not
		// the conversation's — the transcript shows what was said, what the machine dropped, and
		// how it stepped.
		return nil
	}
}

// WHY: the machine's name for the correction loop, as the state event carries it.
const modeCorrecting = "correcting"

func expressionLine(p session.Part, w int) string {
	line := stWord.Render(p.Text) + stFaint.Render(" = "+p.Meaning)
	if p.Met > 1 {
		line += stFaint.Render(fmt.Sprintf(" · %d×", p.Met))
	}
	return ansi.Truncate(line, w, "…")
}

func partLines(parts []session.Part, width int) []string {
	var out []string
	for _, p := range parts {
		out = append(out, glossLines(p.Text+" = "+p.Meaning, max(width, 4)-2)...)
	}
	return out
}

// WHY: one bar, then the text wrapped under it — the bar marks the speaker, the wrapped lines are
// the speaker's words.
func chatLines(bar string, style lipgloss.Style, text string, textW int) []string {
	var out []string
	for _, l := range strings.Split(ansi.Wrap(text, textW, ""), "\n") {
		out = append(out, bar+" "+style.Render(l))
	}
	return out
}

// WHY: the gloss sits under the practice sentence, indented to the text's start (the bar and the
// space), in the quiet italic — a translation is a support, never the focus.
func glossLines(gloss string, textW int) []string {
	var out []string
	for _, l := range strings.Split(ansi.Wrap(gloss, textW, ""), "\n") {
		out = append(out, "  "+stGloss.Render(l))
	}
	return out
}
