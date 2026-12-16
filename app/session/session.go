package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/conversation"
	"github.com/mrsimpson/talk-to-learn/app/voice"
)

// Clock is the injected time source; the session never reads the system clock itself.
type Clock interface {
	Now() time.Time
}

// Deps are the ports a session runs against.
type Deps struct {
	User     string
	Inputs   InputSource
	Voice    voice.Voice
	LLM      LLM
	Store    Store
	Clock    Clock
	Listener Listener
}

// Session is the conductor: it feeds the conversation machine and executes the machine's effects
// through the ports. It holds two pieces of state: the machine's state, which only
// conversation.New and conversation.Step produce, and the last text it had spoken, which
// listen-again replays. The last spoken text is machine-produced text, kept verbatim and never
// edited; it is session-level state because listen-again is a session command that does not
// step the machine.
type Session struct {
	deps       Deps
	state      conversation.State
	lastSpoken string
}

// New returns a session that has just begun.
func New(deps Deps) *Session {
	return &Session{deps: deps, state: conversation.New()}
}

// State returns the current state of the conversation machine.
func (s *Session) State() conversation.State {
	return s.state
}

// Run conducts the session until the input source ends with io.EOF (nil is returned), ctx is done
// (the ctx error is returned) or a port fails with an error the session cannot absorb. It is
// synchronous. Transcripts and commands arrive through the same source, so a command wakes Run
// while the learner is silent.
func (s *Session) Run(ctx context.Context) error {
	for {
		start := s.deps.Clock.Now()
		in, err := s.deps.Inputs.Next(ctx)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			return fmt.Errorf("input: %w", err)
		}
		switch in.Kind {
		case InputTurnEnd:
			s.publish(Event{Kind: KindTranscript, Text: in.Text})
			s.publishTiming(StageListen, start)
			err = s.step(ctx, conversation.Input{Kind: conversation.KindTranscript, Text: in.Text})
		case InputCommand:
			err = s.command(ctx, in.Command)
		}
		// An input of another kind is not part of the contract and is ignored.
		if err != nil {
			return err
		}
	}
}

// command handles a command of the learner. repeat-target is a machine step (the conductor maps
// it to the machine's vocabulary); listen-again is session-level and replays the last spoken text
// without stepping the machine; anything else is rejected here, visibly, and never reaches the
// machine.
func (s *Session) command(ctx context.Context, c Command) error {
	switch c {
	case CommandRepeatTarget:
		return s.step(ctx, conversation.Input{Kind: conversation.KindCommand, Command: conversation.CommandRepeatTarget})
	case CommandListenAgain:
		if s.lastSpoken == "" {
			s.publish(Event{Kind: KindDropped, Text: string(c), Reason: ReasonNothingSpoken})
			return nil
		}
		return s.speak(ctx, s.lastSpoken)
	default:
		s.publish(Event{Kind: KindDropped, Text: string(c), Reason: ReasonUnknownCommand})
		return nil
	}
}

// step gives the machine an input, publishes the new state and executes the effects in order.
func (s *Session) step(ctx context.Context, in conversation.Input) error {
	state, effects := conversation.Step(s.state, in)
	s.state = state
	s.publish(Event{Kind: KindState, Mode: string(state.Mode)})
	for _, e := range effects {
		var err error
		switch e.Kind {
		case conversation.EffectRequestLLM:
			err = s.requestLLM(ctx, e.Transcript)
		case conversation.EffectSpeak:
			err = s.speak(ctx, e.Text)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// requestLLM runs one LLM request and feeds the answer back into the machine. An LLM error is
// published as a failure and answered with a malformed (empty) answer, so the machine's fallback
// ends the request cycle. Transcripts that arrived meanwhile are dropped, visibly; commands that
// arrived meanwhile stay queued in the source and are delivered by the next Next.
//
// LIMITATION (M2, documented per the development plan): the conductor is synchronous, a
// sequential pull conductor, so it sees only what is queued when Complete returns: a barge-in is
// only seen then, via InputSource.DrainTurnEnds. A transcript that arrives during Speak, or after
// a fallback, is not dropped here: it comes back through Next as a normal input (a new turn in
// listening, a repeat attempt in correcting). Because Complete and Speak are synchronous calls,
// nothing can cancel them while the learner speaks — the cancellation the turn pipeline needs
// (ADR 0003) arrives with the real voice in M3, as a conductor-internal pump behind the same
// port.
func (s *Session) requestLLM(ctx context.Context, transcript string) error {
	start := s.deps.Clock.Now()
	answer, err := s.deps.LLM.Complete(ctx, LLMRequest{Transcript: transcript})
	s.publishTiming(StageLLM, start)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		s.publish(Event{Kind: KindFailure, Stage: StageLLM, Text: err.Error()})
		answer = LLMAnswer{}
	}
	for _, p := range s.deps.Inputs.DrainTurnEnds() {
		s.publish(Event{Kind: KindDropped, Text: p.Text, Reason: ReasonBargeIn})
	}
	return s.step(ctx, conversation.Input{
		Kind: conversation.KindLLMAnswer,
		Answer: conversation.Answer{
			Verdict: conversation.Verdict(answer.Verdict),
			Target:  answer.Target,
			Reply:   answer.Reply,
		},
	})
}

// speak publishes the text the learner is about to hear and says it, verbatim. A text that was
// spoken becomes the text listen-again replays.
func (s *Session) speak(ctx context.Context, text string) error {
	s.publish(Event{Kind: KindTutorText, Text: text})
	start := s.deps.Clock.Now()
	if err := s.deps.Voice.Speak(ctx, voice.SpeakCommand{Text: text}); err != nil {
		return fmt.Errorf("speak: %w", err)
	}
	s.publishTiming(StageSpeak, start)
	s.lastSpoken = text
	return nil
}

func (s *Session) publish(e Event) {
	s.deps.Listener.Publish(e)
}

func (s *Session) publishTiming(stage Stage, start time.Time) {
	d := s.deps.Clock.Now().Sub(start)
	s.publish(Event{Kind: KindTiming, Stage: stage, DurationMS: d.Milliseconds()})
}
