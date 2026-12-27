package voice_test

// WHY: if-audio-in (chapter 5) promises a source of 20 ms frames of 16 kHz mono audio — a
// microphone, a WAV file in tests, later a network stream. The contract suite pins the shape
// every source shares against fakes: frames in order, io.EOF as the clean end, and the context
// flowing through so a blocking source stops when the run is cancelled.

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/voice/audioin"
)

type scriptSource struct {
	frames [][]float32
	i      int
	gotCtx []context.Context
}

func (s *scriptSource) Read(ctx context.Context) ([]float32, error) {
	s.gotCtx = append(s.gotCtx, ctx)
	if s.i >= len(s.frames) {
		return nil, io.EOF
	}
	f := s.frames[s.i]
	s.i++
	return f, nil
}

// WHY: the port's frame promise — 20 ms at 16 kHz is 320 samples; the sources and the tests
// slice by this number.
func TestAudioInFrameSize(t *testing.T) {
	if audioin.AudioFrameSamples != 320 {
		t.Errorf("AudioFrameSamples = %d, want 320: 20 ms at 16 kHz is the chapter-5 frame promise", audioin.AudioFrameSamples)
	}
}

func TestAudioInContractFramesThenEOF(t *testing.T) {
	f1 := []float32{0.1, 0.2}
	f2 := []float32{0.3}
	src := &scriptSource{frames: [][]float32{f1, f2}}
	var in audioin.AudioIn = src

	got, err := in.Read(context.Background())
	if err != nil || len(got) != 2 || got[0] != 0.1 {
		t.Errorf("first Read = %v, %v: want the first frame", got, err)
	}
	got, err = in.Read(context.Background())
	if err != nil || len(got) != 1 || got[0] != 0.3 {
		t.Errorf("second Read = %v, %v: want the second frame", got, err)
	}
	if _, err := in.Read(context.Background()); !errors.Is(err, io.EOF) {
		t.Errorf("third Read error = %v, want io.EOF: the clean end of the stream", err)
	}
}

// WHY: the context flows through to the source — a microphone or network source blocks on it,
// and a cancelled run must stop the stream, not hang the conductor.
func TestAudioInContractContextReachesTheSource(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	src := &ctxCheckingSource{}
	var in audioin.AudioIn = src

	if _, err := in.Read(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Read with a cancelled context = %v, want the context error: a blocking source must stop", err)
	}
}

type ctxCheckingSource struct{}

func (s *ctxCheckingSource) Read(ctx context.Context) ([]float32, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return []float32{0}, nil
}
