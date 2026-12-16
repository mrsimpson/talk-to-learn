package voice

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"
)

// WHY: the stage durations are measured, never guessed (design.md), and injected so the tests
// run on scripted time — the pattern the session conductor uses. The voice block cannot import
// the session (the dependency would cycle), so it owns this small contract; the composition
// root wires the real clock.
type Clock interface {
	Now() time.Time
}

// WHY: what the voice block hands its consumer — a sentence transcribed, or the turn ended.
// The events carry the stream's own clock (durations from the stream start), so they stay plain
// data; the adapter to the conductor's input source maps them, and which text ends a turn is
// the session's decision, not the voice block's.
type Event struct {
	Kind       EventKind
	Transcript Transcript
	SpeechEnd  time.Duration
	EndedAt    time.Duration
	Took       time.Duration
}

type EventKind string

const (
	EventTranscript EventKind = "transcript"
	EventTurnEnd    EventKind = "turn-end"
)

// WHY: the turn pipeline inside the voice block (ADR 0003): frames in, events out. One
// goroutine at a time, like the engines — the segmenter, the VAD and the STT all assume a
// single caller.
type Pipeline struct {
	in        AudioIn
	seg       *Segmenter
	stt       STT
	clock     Clock
	pending   []Event
	streamDur time.Duration
	done      bool
}

func NewPipeline(in AudioIn, vad VAD, stt STT, cfg SegmenterConfig, clock Clock) *Pipeline {
	return &Pipeline{
		in:    in,
		stt:   stt,
		seg:   NewSegmenter(vad, cfg),
		clock: clock,
	}
}

// WHY: Next pulls the pipeline's work: frames in, the segmenter's rules applied, each cut
// sentence transcribed on the spot. One event per call; io.EOF ends the stream — the flush
// hands an open sentence and an armed turn first. An error is visible and stops the stream:
// the pump logs and moves on, it does not cut on a guess.
func (p *Pipeline) Next(ctx context.Context) (Event, error) {
	for len(p.pending) == 0 {
		if p.done {
			return Event{}, io.EOF
		}
		frame, err := p.in.Read(ctx)
		if errors.Is(err, io.EOF) {
			p.done = true
			for _, seg := range p.seg.Flush(p.streamDur) {
				if err := p.enqueue(ctx, seg); err != nil {
					return Event{}, err
				}
			}
			if len(p.pending) == 0 {
				return Event{}, io.EOF
			}
			continue
		}
		if err != nil {
			return Event{}, err
		}
		p.streamDur += time.Duration(len(frame)) * time.Second / SampleRate
		segs, err := p.seg.Push(frame, p.streamDur)
		if err != nil {
			return Event{}, err
		}
		for _, seg := range segs {
			if err := p.enqueue(ctx, seg); err != nil {
				return Event{}, err
			}
		}
	}
	ev := p.pending[0]
	p.pending = p.pending[1:]
	return ev, nil
}

// WHY: a sentence becomes a transcript event with its stage measured on the injected clock; a
// marker becomes the turn-end event. An STT error travels — a sentence without its text is not
// an event the conductor can use.
func (p *Pipeline) enqueue(ctx context.Context, seg Segment) error {
	if seg.TurnEnd {
		p.pending = append(p.pending, Event{Kind: EventTurnEnd, SpeechEnd: seg.SpeechEnd, EndedAt: seg.EndedAt})
		return nil
	}
	start := p.clock.Now()
	tr, err := p.stt.Transcribe(ctx, seg.Samples)
	took := p.clock.Now().Sub(start)
	if err != nil {
		return fmt.Errorf("voice: transcribe the sentence ending at %v: %w", seg.EndedAt, err)
	}
	p.pending = append(p.pending, Event{
		Kind:       EventTranscript,
		Transcript: tr,
		SpeechEnd:  seg.SpeechEnd,
		EndedAt:    seg.EndedAt,
		Took:       took,
	})
	return nil
}
