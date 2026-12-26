package tui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/mrsimpson/talk-to-learn/app/session"
)

// WHY: the panel is the machine's other face — what the capability model holds (the level, the
// learned words) and what the run is actually wired to (the LLM, the speech engines, the mic). The
// conductor never sees the engine config (it is composition-root state, not conversation state), so
// it arrives injected as Config; the learned words ride the difficulty event. The learned words are
// the flexible section: they fit into whatever the fixed sections leave, so the engines — the
// config the learner asked to see — are never pushed off the bottom.

// WHY: the newest difficulty event is the capability model's current state; earlier ones are the
// history the transcript does not show. Nil until the first turn loads the profile.
func (m *Model) latestDifficulty() *session.Event {
	events := m.shell.Events()
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == session.KindDifficulty {
			e := events[i]
			return &e
		}
	}
	return nil
}

// WHY: says why the step is what it is, in the learner's words. "Last" is every unaided answer on
// the step, which is what the model counts.
func standingLine(e session.Event) string {
	switch {
	case e.Pinned:
		return "fixed by your settings"
	case e.AnswersNeeded == 0:
		return ""
	case e.AnswersCounted < e.AnswersNeeded:
		return fmt.Sprintf("getting to know you: %d of %d free answers", e.AnswersCounted, e.AnswersNeeded)
	default:
		return fmt.Sprintf("%d of your last %d free answers were right", e.AnswersRight, e.AnswersCounted)
	}
}

func (m *Model) panelLines(w, h int) []string {
	if w < 1 || h < 1 {
		return nil
	}
	diff := m.latestDifficulty()

	capHead := []string{stLabel.Render("CAPABILITY")}
	if diff != nil {
		capHead = append(capHead,
			stDifficulty.Render(diff.Level)+stFaint.Render(fmt.Sprintf(" · max %d words", diff.MaxSentenceWords)),
			stFaint.Render(fmt.Sprintf("%d known words", diff.KnownWords)))
		if line := standingLine(*diff); line != "" {
			for _, l := range strings.Split(ansi.Wrap(line, w, ""), "\n") {
				capHead = append(capHead, stFaint.Render(l))
			}
		}
	} else {
		capHead = append(capHead, stFaint.Render("loads with the first turn"))
	}

	engine := append([]string{stLabel.Render("ENGINES")}, m.engineLines(w)...)

	// WHY: the words are the only section that grows, so they take exactly the room the fixed
	// sections leave — one blank line before ENGINES reserved — and give way ("… more") when they
	// overflow, never the engines below them.
	var words []string
	budget := h - len(capHead) - len(engine) - 1
	if diff != nil && budget >= 1 && len(diff.Words) > 0 {
		wrapped := strings.Split(ansi.Wrap(strings.Join(diff.Words, " · "), w, ""), "\n")
		if len(wrapped) > budget {
			for _, l := range wrapped[:budget-1] {
				words = append(words, stWord.Render(l))
			}
			words = append(words, stFaint.Render("… more"))
		} else {
			for _, l := range wrapped {
				words = append(words, stWord.Render(l))
			}
		}
	}

	out := append(capHead, words...)
	out = append(out, "")
	out = append(out, engine...)

	for i := range out {
		out[i] = fit(out[i], w)
	}
	if len(out) > h {
		out = out[:h]
		out[h-1] = fit(stFaint.Render("…"), w)
	}
	for len(out) < h {
		out = append(out, "")
	}
	return out
}

// WHY: one engine per line, label aligned, value wrapped under the label's width — a voice name is
// long and the panel is narrow, so a value that does not fit breaks to the next line rather than
// vanishing behind a truncation.
func (m *Model) engineLines(w int) []string {
	var out []string
	vw := w - 5
	if vw < 8 {
		vw = 8
	}
	add := func(label, value string) {
		lines := strings.Split(ansi.Wrap(value, vw, ""), "\n")
		out = append(out, stFaint.Render(fmt.Sprintf("%-4s", label))+" "+lines[0])
		for _, l := range lines[1:] {
			out = append(out, "     "+l)
		}
	}
	llm := orDash(m.cfg.LLMModel)
	if m.cfg.LLMEffort != "" {
		llm += " (" + m.cfg.LLMEffort + ")"
	}
	// WHY: the provider leads the value so the learner sees local versus remote first; an empty
	// provider (zero config, tests) shows the model alone.
	if m.cfg.LLMProvider != "" {
		llm = m.cfg.LLMProvider + " · " + llm
	}
	add("llm", llm)
	add("api", orDash(m.cfg.LLMBase))
	add("stt", orDash(m.cfg.STTModel))
	add("vad", orDash(m.cfg.VADModel))
	if len(m.cfg.TTSVoices) == 0 {
		add("tts", "silent (text-first)")
	} else {
		langs := make([]string, 0, len(m.cfg.TTSVoices))
		for l := range m.cfg.TTSVoices {
			langs = append(langs, l)
		}
		sort.Strings(langs)
		parts := make([]string, 0, len(langs))
		for _, l := range langs {
			parts = append(parts, l+" "+m.cfg.TTSVoices[l])
		}
		if m.cfg.TTSProvider != "" {
			parts = append([]string{m.cfg.TTSProvider}, parts...)
		}
		add("tts", strings.Join(parts, " · "))
	}
	add("lang", m.cfg.MotherTongue+" → "+m.cfg.TargetLanguage)
	// WHY: the voice mode is runtime state, not config — the panel shows the mode the run is in
	// right now, which 'v' changes; the keyboard-only runs have no mode and show no line.
	if m.shell.HasVoiceModes() {
		add("voice", m.shell.VoiceMode())
	}
	if m.shell.HasMic() {
		add("mic", "wired")
	} else {
		add("mic", "none (keyboard)")
	}
	return out
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
