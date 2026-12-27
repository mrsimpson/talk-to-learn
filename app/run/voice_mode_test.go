package run

// WHY: the voice modes (user decision, 2026-12-22): the learner chooses how much of the
// conversation the tutor speaks aloud — silent (nothing on its own; the 's' key still voices
// the practice sentence on request), conversation (the role and every sentence the learner
// shall speak, the feedback stays on screen) or hands-off (everything, feedback included). The
// mode is configuration at startup and a key toggles it mid-run; this file pins the policy —
// the resolution, the cycle and the filter — while the gated speaker underneath stays the
// wiring's half-duplex guard.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/conversation"
	"github.com/mrsimpson/talk-to-learn/app/voice"
)

func TestResolveVoiceMode(t *testing.T) {
	// WHY: empty is the default (silent — the conversation is text-first), a mode is accepted
	// case-insensitively with surrounding space trimmed, like the other configuration knobs.
	cases := []struct {
		in   string
		want VoiceMode
	}{
		{"", VoiceModeSilent},
		{"silent", VoiceModeSilent},
		{"conversation", VoiceModeConversation},
		{"  Conversation ", VoiceModeConversation},
		{"hands-off", VoiceModeHandsOff},
		{"Hands-OFF", VoiceModeHandsOff},
	}
	for _, tc := range cases {
		got, err := resolveVoiceMode(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("resolveVoiceMode(%q) = %q, %v; want %q, nil", tc.in, got, err, tc.want)
		}
	}
	// WHY: an unknown mode fails visibly and names the known ones — a typo must not silently
	// keep the default while the learner believes the mode is set.
	_, err := resolveVoiceMode("chatty")
	if err == nil {
		t.Fatal(`resolveVoiceMode("chatty") returned no error, want a failure naming the known modes`)
	}
	for _, want := range []string{"silent", "conversation", "hands-off"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("resolveVoiceMode(\"chatty\") error = %v, want it to name %q", err, want)
		}
	}
}

func TestVoiceModeStateCycles(t *testing.T) {
	// WHY: the cycle is the runtime toggle's whole contract — silent, conversation, hands-off,
	// and back — and it reports the new mode so the status bar can show it.
	st := newVoiceModeState(VoiceModeSilent)
	if got := st.Get(); got != VoiceModeSilent {
		t.Errorf("Get() = %q, want %q", got, VoiceModeSilent)
	}
	if got := st.Cycle(); got != VoiceModeConversation {
		t.Errorf("first Cycle() = %q, want %q", got, VoiceModeConversation)
	}
	if got := st.Get(); got != VoiceModeConversation {
		t.Errorf("Get() after cycling = %q, want %q", got, VoiceModeConversation)
	}
	if got := st.Cycle(); got != VoiceModeHandsOff {
		t.Errorf("second Cycle() = %q, want %q", got, VoiceModeHandsOff)
	}
	if got := st.Cycle(); got != VoiceModeSilent {
		t.Errorf("third Cycle() = %q, want %q (the cycle closes)", got, VoiceModeSilent)
	}
}

// WHY: the recording voice stands in for the gated speaker — it keeps every command it was
// told to speak, so the filter's decision is observable in one place.
type recordingVoice struct {
	spoken []voice.SpeakCommand
	err    error
}

func (r *recordingVoice) Speak(_ context.Context, cmd voice.SpeakCommand) error {
	r.spoken = append(r.spoken, cmd)
	return r.err
}

func TestModeVoiceFiltersByMode(t *testing.T) {
	// WHY: the three layers of one turn — the feedback (the reaction), the scenario (the role)
	// and the practice (the sentence to say) — plus an untagged text. The filter is the mode's
	// whole policy: silent speaks nothing, conversation speaks everything but the feedback,
	// hands-off speaks everything. An untagged text is spoken wherever the mode speaks at all:
	// the filter drops exactly the feedback in conversation mode and nothing else.
	commands := []voice.SpeakCommand{
		{Text: "Fast richtig.", Content: string(conversation.SpeakFeedback)},
		{Text: "Du bist in der Bäckerei.", Content: string(conversation.SpeakScenario)},
		{Text: "Was darf es sein?", Content: string(conversation.SpeakPartner)},
		{Text: "Ich möchte ein Brot kaufen.", Content: string(conversation.SpeakPractice)},
		{Text: "Ohne Layer.", Content: ""},
	}
	cases := []struct {
		mode VoiceMode
		want []string
	}{
		{VoiceModeSilent, nil},
		{VoiceModeConversation, []string{"Du bist in der Bäckerei.", "Was darf es sein?", "Ich möchte ein Brot kaufen.", "Ohne Layer."}},
		{VoiceModeHandsOff, []string{"Fast richtig.", "Du bist in der Bäckerei.", "Was darf es sein?", "Ich möchte ein Brot kaufen.", "Ohne Layer."}},
	}
	for _, tc := range cases {
		t.Run(string(tc.mode), func(t *testing.T) {
			inner := &recordingVoice{}
			mv := newModeVoice(inner, newVoiceModeState(tc.mode))
			for _, cmd := range commands {
				if err := mv.Speak(context.Background(), cmd); err != nil {
					t.Fatalf("Speak(%q) = %v, want nil", cmd.Text, err)
				}
			}
			var got []string
			for _, cmd := range inner.spoken {
				got = append(got, cmd.Text)
			}
			if strings.Join(got, "|") != strings.Join(tc.want, "|") {
				t.Errorf("mode %q spoke %q, want %q", tc.mode, got, tc.want)
			}
		})
	}
}

func TestModeVoicePropagatesTheInnerError(t *testing.T) {
	// WHY: a speak that fails is the run's failure to surface — the filter must not swallow it
	// or the run would continue as if the tutor had spoken.
	boom := errors.New("playback failed")
	inner := &recordingVoice{err: boom}
	mv := newModeVoice(inner, newVoiceModeState(VoiceModeHandsOff))
	if err := mv.Speak(context.Background(), voice.SpeakCommand{Text: "Sehr gut!", Content: string(conversation.SpeakFeedback)}); !errors.Is(err, boom) {
		t.Errorf("Speak = %v, want the inner error %v", err, boom)
	}
}
