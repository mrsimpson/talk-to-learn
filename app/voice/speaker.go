package voice

import "context"

// WHY: the speaker composes the sentence splitter with the TTS and playback ports so an utterance
// starts playing with its first sentence (ADR 0003): sentence i+1 is synthesized while sentence i
// plays, and a cancelled run stops everything — the synthesis and the sound.
type Speaker struct {
	tts    TTS
	player Playback
}

func NewSpeaker(tts TTS, player Playback) *Speaker {
	return &Speaker{tts: tts, player: player}
}

func (s *Speaker) Speak(ctx context.Context, cmd SpeakCommand) error {
	// WHY: red phase — the contract is pinned; the implementation lands in the green phase.
	return nil
}

type synthesis struct {
	result chan synthResult
	cancel context.CancelFunc
}

type synthResult struct {
	audio []byte
	err   error
}

func (s *synthesis) await(ctx context.Context) ([]byte, error) {
	select {
	case <-ctx.Done():
		s.cancel()
		return nil, ctx.Err()
	default:
	}
	select {
	case r := <-s.result:
		return r.audio, r.err
	case <-ctx.Done():
		s.cancel()
		return nil, ctx.Err()
	}
}
