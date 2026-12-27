package session

import (
	"context"
	"io"
	"sync"

	"github.com/mrsimpson/talk-to-learn/app/session/input"
)

// WHY: every client of the session pushes into ONE queue: the terminal and the voice push
// into it from any goroutine and the conductor pulls from it, so channels stay an internal
// detail of the session — the input contract remains channel-free (ADR 0001 §6).
type Queue struct {
	mu     sync.Mutex
	queue  []input.Input
	closed bool

	// WHY: a capacity-1 signal wakes blocked Next calls without Push ever blocking; a dropped
	// signal cannot lose a wakeup, because every consumer re-checks the whole queue before it
	// blocks again and a puller that leaves work behind re-signals for the next one.
	notify chan struct{}

	// WHY: closing this wakes EVERY blocked puller at once — the capacity-1 token reaches only
	// one — so Close ends the stream for all of them, not just the next.
	done chan struct{}
}

func NewQueue() *Queue {
	return &Queue{notify: make(chan struct{}, 1), done: make(chan struct{})}
}

// WHY: a push after Close is ignored — the queue of a dead shell is dropped for good, so an
// input must never resurface in the conductor.
func (p *Queue) Push(in input.Input) {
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
func (p *Queue) Close() {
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

func (p *Queue) wake() {
	select {
	case p.notify <- struct{}{}:
	default:
	}
}

func (p *Queue) Next(ctx context.Context) (input.Input, error) {
	for {
		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			return input.Input{}, io.EOF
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
			return input.Input{}, io.EOF
		case <-ctx.Done():
			// WHY: a push or Close may have raced with the cancellation — one last look under the
			// lock decides which outcome the caller sees.
			p.mu.Lock()
			closed, pending := p.closed, len(p.queue) > 0
			p.mu.Unlock()
			if closed {
				return input.Input{}, io.EOF
			}
			if pending {
				continue
			}
			return input.Input{}, ctx.Err()
		}
	}
}
