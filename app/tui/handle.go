// The in-process handling of a key press: it applies the if-terminal table (keys.go) to the
// session's command vocabulary. This is TUI plumbing, not part of the contract: the contract is
// the plain-data table, and the CancelFunc below is in-process wiring that cannot cross a
// process boundary.
package tui

import (
	"context"

	"github.com/mrsimpson/talk-to-learn/app/session"
)

// HandleKey applies one key press: a command binding sends the command to the sink with the
// caller's ctx and returns the sink's error; the quit binding calls cancel and sends NOTHING
// (quit is not a session command); an unknown key is ignored silently — no command, no crash, nil
// error. The TUI sends only commands of the session vocabulary; it does not validate them (the
// session rejects unknown commands visibly, ReasonUnknownCommand).
func HandleKey(ctx context.Context, key Key, sink session.CommandSink, cancel context.CancelFunc) error {
	b, ok := BindingFor(key)
	if !ok {
		return nil
	}
	if b.Quit {
		cancel()
		return nil
	}
	return sink.Send(ctx, b.Command)
}
