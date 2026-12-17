package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/conversation"
	"github.com/mrsimpson/talk-to-learn/app/voice"
)

// WHY: injected — the session never reads the system clock itself, so every measured duration
// is deterministic in the tests.
type Clock interface {
	Now() time.Time
}

type Deps struct {
	User     string
	Inputs   InputSource
	Voice    voice.Voice
	LLM      LLM
	Store    Store
	Clock    Clock
	Listener Listener
}

// WHY: conductor-local state beside the machine's state: the last spoken text is machine-
// produced text, kept verbatim and never edited, and listen-again is a session command that
// does not step the machine; the history is the log of what the conductor itself stepped and
// the tutor itself spoke, because the pure machine holds no conversation.
type Session struct {
	deps       Deps
	state      conversation.State
	lastSpoken string
	history    []Message
}

func New(deps Deps) *Session {
	return &Session{deps: deps, state: conversation.New()}
}

func (s *Session) State() conversation.State {
	return s.state
}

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
		// WHY: an input outside the contract is ignored, not an error.
		if err != nil {
			return err
		}
	}
}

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

// WHY: the log records what the conductor stepped and what the tutor spoke, in order: a stepped
// transcript becomes ONE user message, the executed batch's speaks become ONE assistant message
// with the spoken texts joined by a space. The history snapshot for the request is cloned BEFORE
// the transcript is appended — requestLLM nests the answer step inside this one, so the current
// utterance travels in the transcript, never duplicated into the history, and the nested batch
// appends its assistant message after the outer user message.
func (s *Session) step(ctx context.Context, in conversation.Input) error {
	state, effects := conversation.Step(s.state, in)
	s.state = state
	s.publish(Event{Kind: KindState, Mode: string(state.Mode)})
	history := cloneMessages(s.history)
	if in.Kind == conversation.KindTranscript {
		s.history = append(s.history, Message{Role: RoleUser, Content: in.Text})
	}
	var spoken []string
	for _, e := range effects {
		var err error
		switch e.Kind {
		case conversation.EffectRequestLLM:
			err = s.requestLLM(ctx, LLMRequest{History: history, Transcript: e.Transcript})
		case conversation.EffectJudge:
			// WHY: a near-miss repeat is judged against the target the machine carries in
			// 'judging' — one call, no history (the judge compares the repeat to the target, not to
			// the scenario). The verdict comes back through the same nested answer step as any LLM
			// answer: correct ends the cycle with the reaction as the continuation, wrong re-speaks
			// the target.
			err = s.requestLLM(ctx, LLMRequest{Transcript: e.Transcript, Target: s.state.Expected})
		case conversation.EffectSpeak:
			err = s.speak(ctx, e.Text)
			spoken = append(spoken, e.Text)
		}
		if err != nil {
			return err
		}
	}
	if len(spoken) > 0 {
		s.history = append(s.history, Message{Role: RoleAssistant, Content: strings.Join(spoken, " ")})
	}
	return nil
}

// WHY: the snapshot goes out to the LLM port, which may keep the request alive past this step;
// a later append to the log must never rewrite what an already-sent request saw.
func cloneMessages(msgs []Message) []Message {
	clone := make([]Message, len(msgs))
	copy(clone, msgs)
	return clone
}

// WHY: an LLM error is answered with a malformed (empty) answer so the machine's fallback ends
// the request cycle instead of stalling it.
//
// WHY: LIMITATION (M2, per the development plan): the synchronous conductor sees only what is
// queued when Complete returns — a barge-in is noticed then, via DrainTurnEnds; a transcript
// that arrives during Speak comes back through Next as a normal input. Nothing can cancel
// Complete or Speak mid-call — the cancellation the turn pipeline needs (ADR 0003) arrives
// with the real voice in M3, as a conductor-internal pump behind the same port.
func (s *Session) requestLLM(ctx context.Context, req LLMRequest) error {
	start := s.deps.Clock.Now()
	answer, err := s.deps.LLM.Complete(ctx, req)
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
