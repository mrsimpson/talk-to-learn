package run

import (
	"sync"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/session"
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
