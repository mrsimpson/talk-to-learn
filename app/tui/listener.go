package tui

import (
	"sync"

	"charm.land/bubbletea/v2"

	"github.com/mrsimpson/talk-to-learn/app/session/events"
)

// WHY: Shell.Publish is an unlocked append on the UI goroutine, so the conductor's events cross
// into it through program.Send, never as direct Publish calls. The done guard drops events once
// the program is finished; bubbletea's Send is itself non-blocking after termination, but the
// guard keeps the drop explicit instead of relying on library behaviour.
type ProgramListener struct {
	program *tea.Program
	done    chan struct{}
	once    sync.Once
}

func (l *ProgramListener) Publish(e events.Event) {
	select {
	case <-l.done:
		return
	default:
	}
	l.program.Send(EventMsg{Event: e})
}

func (l *ProgramListener) Close() {
	l.once.Do(func() { close(l.done) })
}

var _ events.Listener = (*ProgramListener)(nil)

func NewProgramListener(program *tea.Program) *ProgramListener {
	return &ProgramListener{program: program, done: make(chan struct{})}
}
