package run

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/mrsimpson/talk-to-learn/app/session"
	"github.com/mrsimpson/talk-to-learn/app/tui"
	"github.com/mrsimpson/talk-to-learn/app/voice"
)

// WHY: the bridge sits between the voice pipeline and the conductor's input queue (the pump).
// It translates events into inputs and keeps the pump's single-queue, single-puller contract:
// the goroutine merge happens here, inside the adapter, and channels stay out of every contract
// (design.md). The pipeline is pulled by the bridge's goroutine; the conductor keeps pulling the
// pump, so a command wakes the conductor while the learner is silent.
type voiceBridge struct {
	pump   *tui.Pump
	events voiceEvents
	logf   func(format string, args ...any)
	// WHY: the half-duplex gate — while it is active the microphone hears the tutor, not the
	// learner; the bridge drops those transcripts instead of buffering them.
	gate *speechGate
	buf  strings.Builder
}

// WHY: the events source the bridge pulls — *voice.Pipeline satisfies it, and the tests script
// it; a consumer-defined seam, not a chapter-5 port.
type voiceEvents interface {
	Next(ctx context.Context) (voice.Event, error)
}

// WHY: three consecutive errors with no event between them give up — a permanently dead
// microphone ends the session cleanly (the pump closes, the conductor's Run returns) instead of
// hot-looping or log-spamming; the log says why. An event resets the counter, so a glitchy
// microphone that still delivers keeps the session alive.
const bridgeGiveUpAfter = 3

// WHY: the bridge runs until the stream ends (io.EOF), the context is cancelled, or it gives
// up. A transcript accumulates in the buffer; the turn-end marker is the ONLY thing that
// delivers it — the endpointing rules own turn boundaries, so a sentence the rules never cut is
// not a completed turn, and an undelivered buffer at stream-end or give-up is dropped.
func (b *voiceBridge) run(ctx context.Context) {
	consecutive := 0
	for {
		if ctx.Err() != nil {
			return
		}
		ev, err := b.events.Next(ctx)
		if err != nil {
			if errors.Is(err, io.EOF) || ctx.Err() != nil {
				return
			}
			b.logf("voice: %v", err)
			consecutive++
			if consecutive >= bridgeGiveUpAfter {
				b.logf("voice: giving up after %d consecutive failures", bridgeGiveUpAfter)
				b.pump.Close()
				return
			}
			continue
		}
		consecutive = 0
		switch ev.Kind {
		case voice.EventTranscript:
			// WHY: while the gate is active the microphone hears the tutor, not the learner —
			// the echo is dropped, never buffered, so it can never become a learner turn. A
			// turn-end still delivers whatever the buffer holds from before the gate: the
			// recorded barge-in (a transcript from while the LLM call ran) survives it.
			if b.gate.active() {
				continue
			}
			b.buf.WriteString(ev.Transcript.Text)
			b.buf.WriteByte(' ')
		case voice.EventTurnEnd:
			text := strings.TrimSpace(b.buf.String())
			b.buf.Reset()
			if text != "" {
				b.pump.Push(session.Input{Kind: session.InputTurnEnd, Text: text})
			}
		}
	}
}
