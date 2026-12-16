package tui_test

// WHY: the command-sending half of if-ui is a plain interface in the session package, NO channels
// and NO func fields (ADR 0001 §6); cancel is a plain context.CancelFunc — in-process plumbing of
// the TUI, not a port contract.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/session"
	"github.com/mrsimpson/talk-to-learn/app/tui"
)

// WHY: the assertion below is the sink contract test — it fails until the contract exists with
// exactly this shape.
type fakeSink struct {
	sent []session.Command
	ctxs []context.Context
	err  error
}

func (f *fakeSink) Send(ctx context.Context, c session.Command) error {
	f.ctxs = append(f.ctxs, ctx)
	f.sent = append(f.sent, c)
	return f.err
}

var _ session.CommandSink = (*fakeSink)(nil)

func TestBindingsAreTheKeyContract(t *testing.T) {
	want := []tui.Binding{
		{Key: tui.KeyRepeatTarget, Command: session.CommandRepeatTarget},
		{Key: tui.KeyListenAgain, Command: session.CommandListenAgain},
		{Key: tui.KeyQuit, Quit: true},
	}
	if !reflect.DeepEqual(tui.Bindings, want) {
		t.Errorf("Bindings = %+v, want %+v", tui.Bindings, want)
	}
	if tui.KeyRepeatTarget != "r" || tui.KeyListenAgain != "l" || tui.KeyQuit != "q" {
		t.Errorf("the key literals moved (%q, %q, %q): the encoding of the contract is not stable",
			tui.KeyRepeatTarget, tui.KeyListenAgain, tui.KeyQuit)
	}
}

func TestEveryBindingIsExactlyOneMeaning(t *testing.T) {
	seen := map[tui.Key]bool{}
	for _, b := range tui.Bindings {
		if b.Quit == (b.Command != "") {
			t.Errorf("binding %q: a binding is either a session command or quit, got command %q and quit %v",
				b.Key, b.Command, b.Quit)
		}
		if b.Command != "" && b.Command != session.CommandRepeatTarget && b.Command != session.CommandListenAgain {
			t.Errorf("binding %q sends %q: the TUI only sends commands of the session vocabulary", b.Key, b.Command)
		}
		if seen[b.Key] {
			t.Errorf("key %q is bound twice", b.Key)
		}
		seen[b.Key] = true
	}
}

func TestBindingsHaveAStableEncoding(t *testing.T) {
	raw, err := json.Marshal(tui.Bindings)
	if err != nil {
		t.Fatalf("marshal Bindings: %v", err)
	}
	want := `[{"key":"r","command":"repeat-target"},{"key":"l","command":"listen-again"},{"key":"q","quit":true}]`
	if string(raw) != want {
		t.Errorf("Bindings encoded as %s, want %s", raw, want)
	}
	var back []tui.Binding
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&back); err != nil {
		t.Fatalf("decode the encoding back: %v", err)
	}
	if !reflect.DeepEqual(back, tui.Bindings) {
		t.Errorf("round trip = %+v, want %+v", back, tui.Bindings)
	}
}

func TestBindingFor(t *testing.T) {
	b, ok := tui.BindingFor(tui.KeyRepeatTarget)
	if !ok || b.Command != session.CommandRepeatTarget || b.Quit {
		t.Errorf("BindingFor(%q) = %+v, %v", tui.KeyRepeatTarget, b, ok)
	}
	b, ok = tui.BindingFor(tui.KeyListenAgain)
	if !ok || b.Command != session.CommandListenAgain || b.Quit {
		t.Errorf("BindingFor(%q) = %+v, %v", tui.KeyListenAgain, b, ok)
	}
	b, ok = tui.BindingFor(tui.KeyQuit)
	if !ok || !b.Quit || b.Command != "" {
		t.Errorf("BindingFor(%q) = %+v, %v: quit is a binding, not a command", tui.KeyQuit, b, ok)
	}
	for _, key := range []tui.Key{"x", "R", "ctrl+c", ""} {
		if got, ok := tui.BindingFor(key); ok {
			t.Errorf("BindingFor(%q) = %+v: an unknown key must be unbound (ignored silently)", key, got)
		}
	}
}

func TestHandleKeySendsTheBoundCommand(t *testing.T) {
	type marked string
	ctx := context.WithValue(context.Background(), marked("test"), true)
	for _, tc := range []struct {
		key  tui.Key
		want session.Command
	}{
		{tui.KeyRepeatTarget, session.CommandRepeatTarget},
		{tui.KeyListenAgain, session.CommandListenAgain},
	} {
		sink := &fakeSink{}
		canceled := false
		if err := tui.HandleKey(ctx, tc.key, sink, func() { canceled = true }); err != nil {
			t.Errorf("HandleKey(%q) = %v, want nil", tc.key, err)
		}
		if !reflect.DeepEqual(sink.sent, []session.Command{tc.want}) {
			t.Errorf("HandleKey(%q) sent %q, want exactly [%q]", tc.key, sink.sent, tc.want)
		}
		if len(sink.ctxs) != 1 || sink.ctxs[0] != ctx {
			t.Errorf("HandleKey(%q) sent with ctx %v, want the caller's ctx", tc.key, sink.ctxs)
		}
		if canceled {
			t.Errorf("HandleKey(%q) cancelled the run: a command key is not quit", tc.key)
		}
	}
}

func TestHandleKeyQuitCancelsTheRunAndSendsNothing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sink := &fakeSink{}
	if err := tui.HandleKey(ctx, tui.KeyQuit, sink, cancel); err != nil {
		t.Fatalf("HandleKey(quit) = %v, want nil", err)
	}
	if len(sink.sent) != 0 {
		t.Errorf("quit sent %q: quit is not a session command and must never reach a sink", sink.sent)
	}
	select {
	case <-ctx.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("quit did not cancel the run context")
	}
}

func TestHandleKeyUnknownKeyIsIgnored(t *testing.T) {
	for _, key := range []tui.Key{"x", "R", "", "ctrl+c"} {
		sink := &fakeSink{}
		canceled := false
		if err := tui.HandleKey(context.Background(), key, sink, func() { canceled = true }); err != nil {
			t.Errorf("HandleKey(%q) = %v, want nil: an unknown key is ignored silently", key, err)
		}
		if len(sink.sent) != 0 {
			t.Errorf("HandleKey(%q) sent %q: an unknown key must send nothing", key, sink.sent)
		}
		if canceled {
			t.Errorf("HandleKey(%q) cancelled the run: an unknown key is not quit", key)
		}
	}
}

func TestHandleKeyReturnsTheSinksError(t *testing.T) {
	sinkErr := errors.New("sink is gone")
	sink := &fakeSink{err: sinkErr}
	if err := tui.HandleKey(context.Background(), tui.KeyRepeatTarget, sink, func() {}); !errors.Is(err, sinkErr) {
		t.Errorf("HandleKey = %v, want the sink's error %v", err, sinkErr)
	}
}
