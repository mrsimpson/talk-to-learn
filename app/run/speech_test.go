package run

// WHY: the speech switch (user decision, live run 10): the tutor does not speak by default — the
// learner makes it talk with the 's' key, and when it speaks, the half-duplex gate is active so
// the tutor never hears itself. These tests pin the switch's side: silence by default, speech and
// gating when on, and the gate closing after the tail.

import (
	"context"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/voice"
)

// WHY: the speaker fake records what it was told to speak and whether the gate was active while
// it spoke — the switch's whole contract in one observation.
type fakeSpeaker struct {
	spoke       []string
	gate        *speechGate
	gatedDuring []bool
}

func (f *fakeSpeaker) Speak(ctx context.Context, cmd voice.SpeakCommand) error {
	f.spoke = append(f.spoke, cmd.Text)
	if f.gate != nil {
		f.gatedDuring = append(f.gatedDuring, f.gate.active())
	}
	return nil
}

func TestSpeechSwitchStaysSilentByDefaultAndGatesWhenOn(t *testing.T) {
	clock := &fakeGateClock{now: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)}
	gate := newSpeechGate(clock)
	speaker := &fakeSpeaker{gate: gate}
	sw := newSpeechSwitch(speaker, gate)
	ctx := context.Background()

	// WHY: the default — the tutor does not speak; the learner's words reach the conductor, the
	// speaker stays untouched.
	if err := sw.Speak(ctx, voice.SpeakCommand{Text: "Fast richtig."}); err != nil {
		t.Fatalf("Speak = %v, want nil", err)
	}
	if len(speaker.spoke) != 0 {
		t.Errorf("the tutor spoke %q by default, want silence until the learner asks", speaker.spoke)
	}

	// WHY: the learner presses 's' — the switch flips, and the next speak goes to the speaker
	// with the gate active around it.
	if on := sw.Toggle(); !on {
		t.Fatal("Toggle = false, want the switch on")
	}
	if err := sw.Speak(ctx, voice.SpeakCommand{Text: "Sehr gut!"}); err != nil {
		t.Fatalf("Speak = %v, want nil", err)
	}
	if len(speaker.spoke) != 1 || speaker.spoke[0] != "Sehr gut!" {
		t.Errorf("speaker spoke %q, want the one utterance", speaker.spoke)
	}
	if !speaker.gatedDuring[0] {
		t.Error("the gate was not active while the tutor spoke — the echo would reach the conductor")
	}

	// WHY: the gate closes after the tail — whisper's lag is over, the microphone is free.
	clock.now = clock.now.Add(2 * time.Second)
	if gate.active() {
		t.Error("the gate is still active after the tail — the microphone would stay locked")
	}
}
