package integration

// WHY: the plan's M3 acceptance — WAV-driven tests produce sentence events — on the REAL
// engines: the real Silero VAD scores the fixture's windows, the real whisper transcribes the
// cut sentence, and the pipeline hands the transcript and the turn-end to the consumer. This
// lives in tests/ because the voice block must not import its engines (the architecture test
// enforces the direction): an actor may wire the whole chain, an engine package may not.

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/voice"
	"github.com/mrsimpson/talk-to-learn/app/voice/audioin"
	"github.com/mrsimpson/talk-to-learn/app/voice/silero"
	"github.com/mrsimpson/talk-to-learn/app/voice/whisper"
)

// WHY: the silence after the sentence is what lets the cut and the turn rules fire, and a
// real microphone never stops — the source keeps serving zero frames after its inner source
// is done, then ends.
type paddedSource struct {
	in     audioin.AudioIn
	pad    int
	served int
	done   bool
}

func (s *paddedSource) Read(ctx context.Context) ([]float32, error) {
	if !s.done {
		f, err := s.in.Read(ctx)
		if err == nil {
			return f, nil
		}
		if !errors.Is(err, io.EOF) {
			return nil, err
		}
		s.done = true
	}
	if s.served >= s.pad {
		return nil, io.EOF
	}
	s.served++
	return make([]float32, audioin.AudioFrameSamples), nil
}

// WHY: the same config the voice block's own tests pin — the thresholds and silence rules the
// pipeline runs on; the fixture's tail is too short for the cut and the turn, so 100 silence
// frames carry the stream to the rules' fires (the last voiced window sits near window 55,
// the turn fires near window 92, the padding ends near window 120).
func TestPipelineRealModelProducesTheSentenceAndTheTurn(t *testing.T) {
	models := os.Getenv("TALK_TO_LEARN_MODELS")
	if models == "" {
		t.Skip("set TALK_TO_LEARN_MODELS to run the real-model pipeline test")
	}
	vadModel := filepath.Join(models, "ggml-silero-v6.2.0.bin")
	sttModel := filepath.Join(models, "ggml-small.bin")
	for _, m := range []string{vadModel, sttModel} {
		if _, err := os.Stat(m); err != nil {
			t.Skipf("no model at %s: %v", m, err)
		}
	}

	vad, err := silero.New(vadModel)
	if err != nil {
		t.Fatalf("silero.New = %v", err)
	}
	defer vad.Close()
	stt, err := whisper.New(sttModel, whisper.Config{MotherTongue: "en", TargetLanguage: "de"})
	if err != nil {
		t.Fatalf("whisper.New = %v", err)
	}
	defer stt.Close()

	wavSrc, err := voice.NewWAVSource(filepath.Join("..", "..", "app", "voice", "whisper", "testdata", "brot.wav"))
	if err != nil {
		t.Fatalf("NewWAVSource = %v", err)
	}
	defer wavSrc.Close()
	src := &paddedSource{in: wavSrc, pad: 100}

	cfg := voice.SegmenterConfig{
		Threshold:    0.5,
		NegThreshold: 0.35,
		EndSilence:   500 * time.Millisecond,
		TurnSilence:  1200 * time.Millisecond,
		MinSpeech:    250 * time.Millisecond,
		MaxSpeech:    25 * time.Second,
		PreRoll:      300 * time.Millisecond,
	}
	p := voice.NewPipeline(src, vad, stt, cfg, realClock{})

	ev, err := p.Next(context.Background())
	if err != nil {
		t.Fatalf("first Next = %v", err)
	}
	if ev.Kind != voice.EventTranscript {
		t.Fatalf("first event Kind = %q, want %q", ev.Kind, voice.EventTranscript)
	}
	if !strings.Contains(ev.Transcript.Text, "Brot") || !strings.Contains(ev.Transcript.Text, "kaufen") {
		t.Errorf("Transcript.Text = %q, want it to contain the spoken sentence", ev.Transcript.Text)
	}
	if len(ev.Transcript.Words) == 0 {
		t.Error("Transcript.Words is empty: the contract promises words with timestamps")
	}
	if ev.Took <= 0 {
		t.Errorf("Took = %v, want a positive duration: the stage was measured", ev.Took)
	}

	ev, err = p.Next(context.Background())
	if err != nil {
		t.Fatalf("second Next = %v", err)
	}
	if ev.Kind != voice.EventTurnEnd {
		t.Errorf("second event Kind = %q, want %q", ev.Kind, voice.EventTurnEnd)
	}

	if _, err := p.Next(context.Background()); !errors.Is(err, io.EOF) {
		t.Errorf("third Next = %v, want io.EOF", err)
	}
}
