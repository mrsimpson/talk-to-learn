// WHY: in-process plumbing, not contract — the CancelFunc cannot cross a process boundary; the
// contract is the plain-data table in keys.go.
package tui

import (
	"context"

	"github.com/mrsimpson/talk-to-learn/app/session/input"
)

// WHY: quit calls cancel and sends NOTHING — it is not a session command; commands are never
// validated here, the session rejects unknown ones visibly (ReasonUnknownCommand).
func HandleKey(ctx context.Context, key Key, sink input.Sink, cancel context.CancelFunc) error {
	b, ok := BindingFor(key)
	if !ok {
		return nil
	}
	if b.Quit {
		cancel()
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	sink.Push(input.Input{Kind: input.KindCommand, Command: b.Command})
	return nil
}
