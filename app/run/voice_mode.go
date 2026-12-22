package run

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/mrsimpson/talk-to-learn/app/conversation"
	"github.com/mrsimpson/talk-to-learn/app/voice"
)

// WHY: how much of the conversation the tutor speaks aloud is a learning preference the
// learner sets — the text-first conversation (live run 10) stays the floor, and the modes
// raise it: silent keeps it, conversation voices the role and the sentences to say, hands-off
// voices the whole tutoring. The mode is configuration at startup (VOICE_MODE) and a key
// toggles it mid-run; the choice lives here at the composition root, because the conductor
// speaks every text and only the wiring decides how much of it reaches the air.
type VoiceMode string

const (
	// WHY: silent — nothing is spoken on its own; the 's' key still voices the last practice
	// sentence on request, through the Speaker the mode never touches.
	VoiceModeSilent VoiceMode = "silent"
	// WHY: conversation — the tutor speaks the role (the scenario narration) and every
	// sentence the learner shall speak; the feedback stays on screen.
	VoiceModeConversation VoiceMode = "conversation"
	// WHY: hands-off — the whole tutoring is spoken: the feedback included, so the learner can
	// follow without reading.
	VoiceModeHandsOff VoiceMode = "hands-off"
)

// WHY: the known modes in cycle order — the resolver lists them in an error and the toggle
// walks them, so one slice keeps the error and the cycle from drifting apart.
var voiceModes = []VoiceMode{VoiceModeSilent, VoiceModeConversation, VoiceModeHandsOff}

// WHY: empty is the default (silent — the conversation is text-first); a configured mode is
// accepted case-insensitively with surrounding space trimmed, like the other knobs. An unknown
// mode fails visibly naming the known ones: a typo must not silently keep the default while the
// learner believes the mode is set.
func resolveVoiceMode(value string) (VoiceMode, error) {
	v := VoiceMode(strings.ToLower(strings.TrimSpace(value)))
	if v == "" {
		return VoiceModeSilent, nil
	}
	for _, m := range voiceModes {
		if v == m {
			return v, nil
		}
	}
	names := make([]string, 0, len(voiceModes))
	for _, m := range voiceModes {
		names = append(names, string(m))
	}
	return "", fmt.Errorf("unknown voice mode %q (known modes: %s)", value, strings.Join(names, ", "))
}

// WHY: the mode state is shared by the filter (which reads it for every speak) and the runtime
// toggle (which cycles it from the UI goroutine) — the two run on different goroutines, so the
// mode is guarded. It is wiring: created at startup with the configured mode, never a global.
type voiceModeState struct {
	mu   sync.Mutex
	mode VoiceMode
}

func newVoiceModeState(mode VoiceMode) *voiceModeState {
	return &voiceModeState{mode: mode}
}

func (s *voiceModeState) Get() VoiceMode {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mode
}

// WHY: Cycle advances to the next mode and returns the new one, so the caller (the status bar)
// shows what the key just set. The cycle closes: hands-off returns to silent.
func (s *voiceModeState) Cycle() VoiceMode {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch s.mode {
	case VoiceModeSilent:
		s.mode = VoiceModeConversation
	case VoiceModeConversation:
		s.mode = VoiceModeHandsOff
	default:
		s.mode = VoiceModeSilent
	}
	return s.mode
}

// WHY: speaks is the mode's whole policy, one question per spoken text: silent voices nothing
// on its own, conversation voices everything but the feedback (the reaction to the learner's
// last utterance stays on screen, the role and the sentence to say are spoken), hands-off
// voices everything. An untagged text is spoken wherever the mode speaks at all — the filter
// drops exactly the feedback in conversation mode and nothing else it cannot place.
func (s *voiceModeState) speaks(content string) bool {
	switch s.Get() {
	case VoiceModeSilent:
		return false
	case VoiceModeConversation:
		return content != string(conversation.SpeakFeedback)
	default:
		return true
	}
}

// WHY: the compile pin — the mode voice is a voice like any other; the tree fails here and not
// at a call site if the port drifts.
var _ voice.Voice = (*modeVoice)(nil)

// WHY: modeVoice is the voice the conversation flows through — it applies the mode's filter and
// delegates to the inner voice (the gated speaker). A dropped text never reaches the inner
// voice, so the half-duplex gate stays shut for it: the microphone must not be locked for a
// word nobody hears.
type modeVoice struct {
	inner voice.Voice
	state *voiceModeState
}

func newModeVoice(inner voice.Voice, state *voiceModeState) *modeVoice {
	return &modeVoice{inner: inner, state: state}
}

func (m *modeVoice) Speak(ctx context.Context, cmd voice.SpeakCommand) error {
	if !m.state.speaks(cmd.Content) {
		return nil
	}
	return m.inner.Speak(ctx, cmd)
}
