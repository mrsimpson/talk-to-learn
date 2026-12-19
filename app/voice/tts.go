package voice

import "context"

// WHY: if-tts — text becomes speech audio. The engine's native audio container comes back as
// bytes (piper writes WAV); the caller never parses it, playback does. One call synthesizes one
// sentence: the speaker pipelines sentence-sized calls, so the engine sees text that is already
// a sentence.
type SynthesizeCommand struct {
	// WHY: the sentence to speak — verbatim; cleaning the text for speech is the engine's job.
	Text string
	// WHY: the language the text is written in, as an ISO 639-1 code — the engine picks the voice
	// for it. Empty takes the engine's default voice. The conductor tags it from the practice
	// marker: the practice sentence is the target language, the guidance the mother tongue.
	Language string
}

type TTS interface {
	// WHY: Synthesize blocks until the sentence is synthesized or ctx is cancelled — a cancelled
	// run must surface the context error, never a half-produced audio.
	Synthesize(ctx context.Context, cmd SynthesizeCommand) (audio []byte, err error)
}
