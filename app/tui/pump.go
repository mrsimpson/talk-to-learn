package tui

import (
	"context"
	"io"
	"sync"

	"github.com/mrsimpson/talk-to-learn/app/session"
)

// WHY: the pump is the thread-safe half of the shell: the typed/voice side and the key side push
// into ONE queue from any goroutine and the conductor pulls from it, so channels stay an internal
// detail of the adapter — the port contract remains channel-free (ADR 0001 §6).
type Pump struct {
	mu     sync.Mutex
	queue  []session.Input
	closed bool

	// WHY: a capacity-1 signal wakes blocked Next calls without Push ever blocking; a dropped
	// signal cannot lose a wakeup, because every consumer re-checks the whole queue before it
	// blocks again and a puller that leaves work behind re-signals for the next one.
	notify chan struct{}

	// WHY: closing this wakes EVERY blocked puller at once — the capacity-1 token reaches only
	// one — so Close ends the stream for all of them, not just the next.
	done chan struct{}
}

func NewPump() *Pump {
	return &Pump{notify: make(chan struct{}, 1), done: make(chan struct{})}
}

// WHY: a push after Close is ignored — the queue of a dead shell is dropped for good, so an
// input must never resurface in the conductor.
func (p *Pump) Push(in session.Input) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.queue = append(p.queue, in)
	p.mu.Unlock()
	p.wake()
}

// WHY: Close wakes blocked Next calls too — the stream ends for every puller, not just the next
// one — and is idempotent, so shutdown paths may close defensively.
func (p *Pump) Close() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	p.queue = nil
	close(p.done)
	p.mu.Unlock()
}

func (p *Pump) wake() {
	select {
	case p.notify <- struct{}{}:
	default:
	}
}

func (p *Pump) Next(ctx context.Context) (session.Input, error) {
	for {
		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			return session.Input{}, io.EOF
		}
		if len(p.queue) > 0 {
			in := p.queue[0]
			p.queue = p.queue[1:]
			// WHY: work left in the queue must not sit while another puller sleeps — the
			// capacity-1 signal carries a single token, so re-signal for the remainder.
			more := len(p.queue) > 0
			p.mu.Unlock()
			if more {
				p.wake()
			}
			return in, nil
		}
		p.mu.Unlock()

		select {
		case <-p.notify:
		case <-p.done:
			return session.Input{}, io.EOF
		case <-ctx.Done():
			// WHY: a push or Close may have raced with the cancellation — one last look under the
			// lock decides which outcome the caller sees.
			p.mu.Lock()
			closed, pending := p.closed, len(p.queue) > 0
			p.mu.Unlock()
			if closed {
				return session.Input{}, io.EOF
			}
			if pending {
				continue
			}
			return session.Input{}, ctx.Err()
		}
	}
}

// WHY: the drain takes turn-ends OUT and leaves commands queued, in order — a key press during an
// LLM request is not a barge-in and must not be lost — and a drained input never comes back,
// neither through Next nor through a second drain.
func (p *Pump) DrainTurnEnds() []session.Input {
	p.mu.Lock()
	defer p.mu.Unlock()
	var turnEnds []session.Input
	kept := p.queue[:0]
	for _, in := range p.queue {
		if in.Kind == session.InputTurnEnd {
			turnEnds = append(turnEnds, in)
			continue
		}
		kept = append(kept, in)
	}
	p.queue = kept
	if len(turnEnds) == 0 {
		return nil
	}
	return turnEnds
}
