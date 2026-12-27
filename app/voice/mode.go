package voice

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/mrsimpson/talk-to-learn/app/session/speech"
)

// WHY: how much of the conversation the tutor speaks aloud is a learning preference the
// learner sets — the text-first conversation (live run 10) stays the floor, and the modes
// raise it: silent keeps it, conversation voices the role and the sentences to say, hands-off
// voices the whole tutoring. The mode is configuration at startup (VOICE_MODE) and a key
// toggles it mid-run; the choice lives here in the voice: the session says what kind of text it is,
// and the voice alone decides how much of it reaches the air.
type Mode string

const (
	// WHY: silent — nothing is spoken on its own; the 's' key still voices the last practice
	// sentence on request, through the Speaker the mode never touches.
	ModeSilent Mode = "silent"
	// WHY: conversation — the tutor speaks its role: the scenario and the partner's line.
	// The learner's own sentence stays on screen, so they can answer before they hear it ('s').
	ModeConversation Mode = "conversation"
	// WHY: hands-off — the whole tutoring is spoken: the feedback included, so the learner can
	// follow without reading.
	ModeHandsOff Mode = "hands-off"
)

// WHY: the known modes in cycle order — the resolver lists them in an error and the toggle
// walks them, so one slice keeps the error and the cycle from drifting apart.
var modes = []Mode{ModeSilent, ModeConversation, ModeHandsOff}

// WHY: empty is the default (silent — the conversation is text-first); a configured mode is
// accepted case-insensitively with surrounding space trimmed, like the other knobs. An unknown
// mode fails visibly naming the known ones: a typo must not silently keep the default while the
// learner believes the mode is set.
func resolveMode(value string) (Mode, error) {
	v := Mode(strings.ToLower(strings.TrimSpace(value)))
	if v == "" {
		return ModeSilent, nil
	}
	for _, m := range modes {
		if v == m {
			return v, nil
		}
	}
	names := make([]string, 0, len(modes))
	for _, m := range modes {
		names = append(names, string(m))
	}
	return "", fmt.Errorf("unknown voice mode %q (known modes: %s)", value, strings.Join(names, ", "))
}

// WHY: the mode state is shared by the filter (which reads it for every speak) and the runtime
// toggle (which cycles it from the UI goroutine) — the two run on different goroutines, so the
// mode is guarded. It is created at startup with the configured mode, never a global.
type modeState struct {
	mu   sync.Mutex
	mode Mode
}

func newModeState(mode Mode) *modeState {
	return &modeState{mode: mode}
}

func (s *modeState) Get() Mode {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mode
}

// WHY: Cycle advances to the next mode and returns the new one, so the caller (the status bar)
// shows what the key just set. The cycle closes: hands-off returns to silent.
func (s *modeState) Cycle() Mode {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch s.mode {
	case ModeSilent:
		s.mode = ModeConversation
	case ModeConversation:
		s.mode = ModeHandsOff
	default:
		s.mode = ModeSilent
	}
	return s.mode
}

// WHY: speaks is the mode's whole policy, one question per spoken text: silent voices nothing
// on its own, conversation voices everything but the feedback and the learner's own sentence,
// hands-off voices everything. An untagged text is spoken wherever the mode speaks at all — the filter
// drops exactly these two in conversation mode and nothing else it cannot place.
func (s *modeState) speaks(content speech.Content) bool {
	switch s.Get() {
	case ModeSilent:
		return false
	case ModeConversation:
		return content != speech.ContentFeedback && content != speech.ContentPractice
	default:
		return true
	}
}

// WHY: the compile pin — the mode voice is a voice like any other; the tree fails here and not
// at a call site if the port drifts.
var _ speech.Speaker = (*modeVoice)(nil)

// WHY: modeVoice is the voice the conversation flows through — it applies the mode's filter and
// delegates to the inner voice (the gated speaker). A dropped text never reaches the inner
// voice, so the half-duplex gate stays shut for it: the microphone must not be locked for a
// word nobody hears.
type modeVoice struct {
	inner speech.Speaker
	state *modeState
}

func newModeVoice(inner speech.Speaker, state *modeState) *modeVoice {
	return &modeVoice{inner: inner, state: state}
}

func (m *modeVoice) Speak(ctx context.Context, cmd speech.SpeakCommand) error {
	if !m.state.speaks(cmd.Content) {
		return nil
	}
	return m.inner.Speak(ctx, cmd)
}
