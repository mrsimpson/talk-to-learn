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
// coordination between the gated voice (the 's' on-demand speech) and the bridge; both are
// wiring, neither is the core.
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

// WHY: the gated voice — the on-demand speech behind the 's' command (user decision, live run
// 10): the conversation itself is text-first, and pressing 's' voices the last practice sentence
// once. Every speak opens the half-duplex gate for the utterance and closes it a whisper-lag tail
// after, so the tutor never hears itself while it says the sentence aloud. There is no mode and no
// "on from thereon" — each press is one sentence, then silence again.
type gatedVoice struct {
	speaker voice.Voice
	gate    *speechGate
}

func newGatedVoice(speaker voice.Voice, gate *speechGate) *gatedVoice {
	return &gatedVoice{speaker: speaker, gate: gate}
}

func (g *gatedVoice) Speak(ctx context.Context, cmd voice.SpeakCommand) error {
	// WHY: the gate opens for the whole utterance and closes a beat after it — the tail is
	// whisper's lag, the time the last sentence's transcript still needs to reach the bridge.
	g.gate.begin()
	defer g.gate.end(speechTail)
	return g.speaker.Speak(ctx, cmd)
}

// WHY: the tail — whisper's lag between the audio's end and the last transcript event reaching
// the bridge; tuned against the live chain, revisited if an echo leaks past it.
const speechTail = 1500 * time.Millisecond

// WHY: the microphone mute (live run 10) — the user disables the mic with 'm' and the bridge drops
// every transcript while it is on, so the tutor stops listening; the voice output is untouched ('s'
// still voices the last practice sentence). It is separate from the speech gate on purpose: the
// gate suppresses input because the tutor is speaking (echo), the mute because the user asked for
// silence — different reasons, one effect at the bridge. The mic hardware keeps capturing while
// muted; the transcripts are dropped, not prevented at the source — a true hardware mic-off is a
// follow-up.
type micMute struct {
	mu    sync.Mutex
	muted bool
}

// WHY: Toggle returns the new state — the shell shows the mute in the status bar.
func (m *micMute) Toggle() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.muted = !m.muted
	return m.muted
}

func (m *micMute) IsMuted() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.muted
}
