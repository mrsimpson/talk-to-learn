package audioin

import "context"

// WHY: if-audio-in (chapter 5): a source of 20 ms frames of 16 kHz mono audio — a microphone,
// a WAV file in tests, later a network stream. Read returns the next frame; io.EOF is the
// clean end. The context flows through so a blocking source (a microphone, a network stream)
// stops when the run is cancelled; a file source never blocks. Sources honour the frame size —
// the segmenter carries any frame shape, but the pipeline's timing is measured in frames.
type AudioIn interface {
	Read(ctx context.Context) ([]float32, error)
}

// WHY: 20 ms at 16 kHz are 320 samples — the port's frame promise, the slice the WAV source
// serves and the number the tests count in.
const AudioFrameSamples = 320
