package voice

// WHY: the gated voice (user decision, live run 10): the conversation is text-first, and the 's'
// key voices the last practice sentence once — through this voice, with the half-duplex gate open
// so the tutor never hears itself. There is no mode: each press is one sentence, then silence.

import (
	"context"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/session/speech"
)

// WHY: the speaker fake records what it was told to speak and whether the gate was active while
// it spoke — the gated voice's whole contract in one observation.
type fakeSpeaker struct {
	spoke       []string
	gate        *speechGate
	gatedDuring []bool
}

func (f *fakeSpeaker) Speak(ctx context.Context, cmd speech.SpeakCommand) error {
	f.spoke = append(f.spoke, cmd.Text)
	if f.gate != nil {
		f.gatedDuring = append(f.gatedDuring, f.gate.active())
	}
	return nil
}

func TestGatedVoiceVoicesAndGatesAroundTheSpeak(t *testing.T) {
	clock := &fakeGateClock{now: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)}
	gate := newSpeechGate(clock)
	speaker := &fakeSpeaker{gate: gate}
	gv := newGatedVoice(speaker, gate)

	if err := gv.Speak(context.Background(), speech.SpeakCommand{Text: "Sehr gut!"}); err != nil {
		t.Fatalf("Speak = %v, want nil", err)
	}
	if len(speaker.spoke) != 1 || speaker.spoke[0] != "Sehr gut!" {
		t.Errorf("speaker spoke %q, want the one utterance", speaker.spoke)
	}
	if !speaker.gatedDuring[0] {
		t.Error("the gate was not active while the tutor spoke — the echo would reach the conductor")
	}

	// WHY: the gate closes after the tail — whisper's lag is over, the microphone is free again.
	clock.now = clock.now.Add(2 * time.Second)
	if gate.active() {
		t.Error("the gate is still active after the tail — the microphone would stay locked")
	}
}
