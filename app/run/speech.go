package run

import (
	"context"
	"sync"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/session"
	"github.com/mrsimpson/talk-to-learn/app/voice"
)

// WHY: the half-duplex gate (live run 10): the microphone stays open while the tutor speaks, so
// the tutor would hear itself — its own words transcribed as learner turns, the conversation
// driving itself and never waiting for the learner. While the gate is active the bridge does not
// hand transcripts to the conductor. The tail after speech covers whisper's lag — the last
// sentence's transcript can reach the bridge after the playback ended. The gate is the run's
// coordination between the speaker and the bridge; both are wiring, neither is the core.
type speechGate struct {
	mu       sync.Mutex
	speaking bool
	until    time.Time
	clock    session.Clock
}

func newSpeechGate(clock session.Clock) *speechGate {
	return &speechGate{clock: clock}
}

// WHY: the gate opens when the speaker starts an utterance.
func (g *speechGate) begin() {
	g.mu.Lock()
	g.speaking = true
	g.until = time.Time{}
	g.mu.Unlock()
}

// WHY: the gate closes when the utterance is done — but stays active for the tail, whisper's
// lag between the audio's end and the last transcript event reaching the bridge.
func (g *speechGate) end(tail time.Duration) {
	g.mu.Lock()
	g.speaking = false
	g.until = g.clock.Now().Add(tail)
	g.mu.Unlock()
}

// WHY: the bridge asks before buffering — active means the microphone is hearing the tutor, not
// the learner.
func (g *speechGate) active() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.speaking || g.clock.Now().Before(g.until)
}

// WHY: the speech switch — the tutor does not speak by default (user decision, live run 10): the
// 's' key flips it, and the switch routes every speak to the speaker (piper + playback, gated) or
// to silence. The text reaches the screen either way — the conductor publishes the tutor-text
// event before the voice is asked.
type speechSwitch struct {
	speaker voice.Voice
	gate    *speechGate
	mu      sync.Mutex
	on      bool
}

func newSpeechSwitch(speaker voice.Voice, gate *speechGate) *speechSwitch {
	return &speechSwitch{speaker: speaker, gate: gate}
}

func (s *speechSwitch) Speak(ctx context.Context, cmd voice.SpeakCommand) error {
	s.mu.Lock()
	on := s.on
	s.mu.Unlock()
	if !on {
		return nil
	}
	// WHY: the gate opens for the whole utterance and closes a beat after it — the tail is
	// whisper's lag, the time the last sentence's transcript still needs to reach the bridge.
	s.gate.begin()
	defer s.gate.end(speechTail)
	return s.speaker.Speak(ctx, cmd)
}

// WHY: the tail — whisper's lag between the audio's end and the last transcript event reaching
// the bridge; tuned against the live chain, revisited if an echo leaks past it.
const speechTail = 1500 * time.Millisecond

// WHY: Toggle returns the new state — the shell shows it in the status bar.
func (s *speechSwitch) Toggle() bool {
	s.mu.Lock()
	s.on = !s.on
	on := s.on
	s.mu.Unlock()
	return on
}
