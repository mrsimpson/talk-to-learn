package integration

// WHY: the M3 wiring acceptance — the microphone chain feeds the conductor. Scripted audio
// runs through the REAL pipeline (segmenter, bridge, pump), a fake VAD that "hears" speech and
// a fake STT that hands a fixed transcript: no mic, no model, no cgo — the composition itself
// is what is under test: a spoken turn reaches the conductor, the LLM sees it, and its reply
// renders. The real engines are pinned by the pipeline test; this pins that the wiring uses
// them at all, and that a voice turn exits the run cleanly.

import (
	"context"
	"errors"
	"io"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"charm.land/bubbletea/v2"

	"github.com/mrsimpson/talk-to-learn/app/voice"
	"github.com/mrsimpson/talk-to-learn/app/voice/stt"
)

// WHY: the fake VAD "hears" a fixed number of speech windows and silence forever after — the
// segmenter's rules cut the sentence and arm the turn on the script alone, the fixture's
// content is irrelevant.
type scriptedVAD struct {
	speechWindows int
	calls         int
}

func (v *scriptedVAD) Process(window []float32) (float32, error) {
	v.calls++
	if v.calls <= v.speechWindows {
		return 0.9, nil
	}
	return 0.0, nil
}

func (v *scriptedVAD) Reset() {}

// WHY: the fake STT answers every sentence with the same fixed transcript and counts its
// calls — one cut sentence means one transcription; a second call would mean the rules cut
// twice.
type fixedSTT struct {
	calls int
}

func (s *fixedSTT) Transcribe(_ context.Context, _ []float32) (stt.Transcript, error) {
	s.calls++
	return stt.Transcript{
		Text:  "Ich möchte ein Brot kaufen.",
		Words: []stt.Word{{Text: "Ich", Start: 0, End: 500 * time.Millisecond, Confidence: 0.9}},
	}, nil
}

func TestRunWiresTheVoiceInputToTheConductor(t *testing.T) {
	llm := &fakeLLM{}
	srv := httptest.NewServer(llm.handler())
	defer srv.Close()

	wavSrc, err := voice.NewWAVSource(filepath.Join("..", "..", "app", "voice", "whisper", "testdata", "brot.wav"))
	if err != nil {
		t.Fatalf("NewWAVSource = %v", err)
	}
	defer wavSrc.Close()
	// WHY: the silence padding lets the turn rules fire — the pipeline test's geometry, with
	// room for the fake script's cut (after 60 speech windows) and its turn marker.
	src := &paddedSource{in: wavSrc, pad: 150}

	vad := &scriptedVAD{speechWindows: 60}
	stt := &fixedSTT{}

	keysR, keysW := io.Pipe()
	defer keysW.Close()
	frames := &syncBuffer{}

	cfg := runConfig(t, srv.URL)
	cfg.Voice = voice.Config{AudioIn: src, VAD: vad, STT: stt}

	done := startRun(cfg,
		tea.WithInput(keysR),
		tea.WithOutput(frames),
		tea.WithWindowSize(shutdownWidth, shutdownHeight),
		tea.WithoutSignalHandler(),
	)

	// WHY: no keystroke delivers the turn — the voice chain does; the tutor's reply on screen
	// is the end-to-end proof the scripted sentence reached the LLM.
	awaitText(t, frames, "Sehr gut!")

	typeKeys(keysW, "q\r")
	err = awaitRun(t, done, runReturnLimit)
	if err != nil && !errors.Is(err, context.Canceled) {
		t.Errorf("run.Run = %v, want nil or the context error: q after a voice turn exits cleanly", err)
	}
	if tr := llm.transcripts(); len(tr) != 1 || tr[0] != "Ich möchte ein Brot kaufen." {
		t.Errorf("the LLM server received %q, want exactly the spoken sentence", tr)
	}
	if stt.calls != 1 {
		t.Errorf("the STT was called %d times, want 1: one sentence, one transcription", stt.calls)
	}
}
