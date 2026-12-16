package tui_test

// WHY: the pump serves the interactive shell (increment C1), and the increment-B judge found its
// P2: Close wakes only ONE blocked puller, because the capacity-1 notify channel carries a single
// token and the woken Next consumes it without re-signalling. The conductor is the main puller
// today, but the stream must end for EVERY puller — a second puller left blocked after Close is a
// hang, not a contract — and an input must never sit queued while a puller sleeps.

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/tui"
)

// WHY: test machinery — turns "is this puller really still blocked?" into a 100 ms check instead
// of a hang, mirroring the blocking checks in pump_test.go.
func awaitBlocked(t *testing.T, done <-chan nextResult) {
	t.Helper()
	select {
	case r := <-done:
		t.Fatalf("Next returned (%+v, %v) from an empty pump: it must block until a push or Close", r.in, r.err)
	case <-time.After(100 * time.Millisecond):
	}
}

// WHY: the shutdown order is pinned across increments: quit cancels the run context, the
// conductor's Run returns, and the pump is Closed only after Run returned — EOF must never race
// the cancel. This pins the pump-side half: after Close, EVERY blocked puller wakes with io.EOF,
// not just the one that happened to take the single token.
func TestPumpCloseWakesEveryBlockedPuller(t *testing.T) {
	p := tui.NewPump()
	done1 := startNext(p, context.Background())
	done2 := startNext(p, context.Background())
	awaitBlocked(t, done1)
	awaitBlocked(t, done2)

	p.Close()

	for i, done := range []<-chan nextResult{done1, done2} {
		got := awaitNext(t, done)
		if !errors.Is(got.err, io.EOF) {
			t.Errorf("puller %d after Close: Next = (%+v, %v), want io.EOF", i+1, got.in, got.err)
		}
	}
}

// WHY: two pushes must wake both pullers: the capacity-1 signal can carry only one token, so two
// pushes before any puller woke would hand both items to ONE puller and leave the other asleep —
// an input sitting in the queue while a puller sleeps. Either puller may take either input; each
// must take exactly one, and afterwards a fresh puller must block instead of finding a leftover.
func TestPumpTwoPushesWakeBothPullers(t *testing.T) {
	p := tui.NewPump()
	done1 := startNext(p, context.Background())
	done2 := startNext(p, context.Background())
	awaitBlocked(t, done1)
	awaitBlocked(t, done2)

	p.Push(inputHallo)
	p.Push(inputWieder)

	r1 := awaitNext(t, done1)
	r2 := awaitNext(t, done2)
	if r1.err != nil || r2.err != nil {
		t.Fatalf("the two pulls returned (%+v, %v) and (%+v, %v), want the two pushed inputs", r1.in, r1.err, r2.in, r2.err)
	}
	bothDelivered := (r1.in == inputHallo && r2.in == inputWieder) || (r1.in == inputWieder && r2.in == inputHallo)
	if !bothDelivered {
		t.Errorf("the two pushes delivered %+v and %+v, want hallo and wieder exactly once each", r1.in, r2.in)
	}

	// WHY: "never sit queued while a puller sleeps" — with both inputs delivered the queue is
	// empty, so a fresh puller has to block until the next push or Close.
	awaitBlocked(t, startNext(p, context.Background()))
}
