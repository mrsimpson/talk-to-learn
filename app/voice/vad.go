package voice

// WHY: if-vad (chapter 5) promises the speech probability of one window of audio — exactly
// VADWindowSamples samples of 16 kHz mono, in [0, 1], with the model's state kept between
// calls (streaming). The port is deliberately thin: no thresholds, no segmentation, no
// timing — the voice block owns the endpointing rules on top, and the engine stays behind
// plain data. Process takes no context because a window is a sub-millisecond CPU call with
// nothing to block on; the blocking calls of the pipeline carry one. Reset forgets the
// state, and the endpointing rules call it between utterances: without it one sentence's
// state leaks into the next.
type VAD interface {
	Process(window []float32) (float32, error)
	Reset()
}

// WHY: 512 samples at 16 kHz are 32 ms — the window the Silero model consumes; the port owns
// the size so callers and engines slice by one number.
const VADWindowSamples = 512
