package voice

import (
	"context"
	"time"
)

// WHY: if-stt (chapter 5) promises one sentence of audio becomes words with timestamps and
// confidence. The data is plain so that any engine — whisper.cpp, a fake in tests, a future
// remote one — satisfies the port, and the voice pipeline can measure what it is given.
type Word struct {
	Text       string
	Start      time.Duration
	End        time.Duration
	Confidence float32
}

// WHY: the transcript is what the correction loop consumes: Text for the deterministic repeat
// check, Words for highlighting and for confidence-gated verification later.
type Transcript struct {
	Text  string
	Words []Word
}

// WHY: samples are 16 kHz mono, the shape the audio port promises. The context is checked
// before a call starts; an engine that blocks in C cannot be cancelled mid-call — adapters
// document that limitation instead of pretending otherwise.
type STT interface {
	Transcribe(ctx context.Context, samples []float32) (Transcript, error)
}
