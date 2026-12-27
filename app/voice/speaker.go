package voice

import (
	"context"

	"github.com/mrsimpson/talk-to-learn/app/session/speech"
	"github.com/mrsimpson/talk-to-learn/app/voice/playback"
	"github.com/mrsimpson/talk-to-learn/app/voice/tts"
)

// WHY: the speaker composes the sentence splitter with the TTS and playback ports so an utterance
// starts playing with its first sentence (ADR 0003): sentence i+1 is synthesized while sentence i
// plays, and a cancelled run stops everything — the synthesis and the sound.
type Speaker struct {
	tts    tts.TTS
	player playback.Playback
}

// WHY: the compile pin — the speaker is the voice the conductor speaks through, or the tree fails
// here and not at a call site.
var _ speech.Speaker = (*Speaker)(nil)

func NewSpeaker(tts tts.TTS, player playback.Playback) *Speaker {
	return &Speaker{tts: tts, player: player}
}

func (s *Speaker) Speak(ctx context.Context, cmd speech.SpeakCommand) error {
	sentences := SplitSentences(cmd.Text)
	if len(sentences) == 0 {
		return nil
	}
	// WHY: the pipeline — the first sentence is synthesized before the loop and every sentence
	// is synthesized while the previous one plays, so playback starts with the first synthesized
	// sentence (ADR 0003) instead of waiting for the whole reply.
	pending := s.startSynthesis(ctx, sentences[0], cmd.Language)
	for i := range sentences {
		audio, err := pending.await(ctx)
		if err != nil {
			return err
		}
		var next *pendingSynthesis
		if i+1 < len(sentences) {
			next = s.startSynthesis(ctx, sentences[i+1], cmd.Language)
		}
		if err := s.player.Play(ctx, audio); err != nil {
			if next != nil {
				// WHY: the failed utterance ends — the sentence already being synthesized for
				// it stops too, so no engine keeps working for a sound nobody will hear.
				next.cancel()
			}
			return err
		}
		pending = next
	}
	return nil
}

// WHY: the synthesis runs on its own goroutine and reports through a buffered channel, so the
// speaker can hold the next sentence in flight while the current one plays; the child context
// ties the engine to the run — cancelling the run kills the work in flight.
func (s *Speaker) startSynthesis(ctx context.Context, sentence, language string) *pendingSynthesis {
	synCtx, cancel := context.WithCancel(ctx)
	result := make(chan synthResult, 1)
	go func() {
		audio, err := s.tts.Synthesize(synCtx, tts.SynthesizeCommand{Text: sentence, Language: language})
		result <- synthResult{audio: audio, err: err}
	}()
	return &pendingSynthesis{result: result, cancel: cancel}
}

type pendingSynthesis struct {
	result chan synthResult
	cancel context.CancelFunc
}

type synthResult struct {
	audio []byte
	err   error
}

func (s *pendingSynthesis) await(ctx context.Context) ([]byte, error) {
	select {
	case <-ctx.Done():
		s.cancel()
		return nil, ctx.Err()
	default:
	}
	select {
	case r := <-s.result:
		// WHY: the goroutine has reported — the child context has served its purpose and is
		// released, so a long run does not accumulate them.
		s.cancel()
		return r.audio, r.err
	case <-ctx.Done():
		s.cancel()
		return nil, ctx.Err()
	}
}
