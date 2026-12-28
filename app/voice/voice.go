package voice

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/models/catalog"
	"github.com/mrsimpson/talk-to-learn/app/session/input"
	"github.com/mrsimpson/talk-to-learn/app/session/speech"
	"github.com/mrsimpson/talk-to-learn/app/voice/audioin"
	"github.com/mrsimpson/talk-to-learn/app/voice/coreaudio"
	"github.com/mrsimpson/talk-to-learn/app/voice/mic"
	"github.com/mrsimpson/talk-to-learn/app/voice/silero"
	"github.com/mrsimpson/talk-to-learn/app/voice/stt"
	"github.com/mrsimpson/talk-to-learn/app/voice/synthesis"
	"github.com/mrsimpson/talk-to-learn/app/voice/vad"
	"github.com/mrsimpson/talk-to-learn/app/voice/whisper"
)

type Config struct {
	// WHY: the audio source and the engines are overridable so the voice can be driven headlessly;
	// nil builds the real one: the microphone, Silero and whisper.cpp.
	AudioIn audioin.AudioIn
	VAD     vad.VAD
	STT     stt.STT

	// WHY: the catalogue names of the models; a name missing from the catalogue, or a download that
	// fails, ends the start visibly.
	WhisperModel string
	SileroModel  string
	Models       catalog.Catalog

	// WHY: language code (ISO 639-1) → the provider's voice. Empty keeps the voice silent: the
	// keyboard-only session and the tests.
	TTSVoices   map[string]string
	TTSProvider string
	TTSKey      string
	// WHY: a path or a command name; empty takes piper and afplay from PATH. afplay exists on macOS
	// only, so a headless run on another platform needs the override.
	PiperBinary  string
	PlayerBinary string

	// WHY: how much of the conversation the tutor speaks aloud; empty takes silent.
	Mode string

	MotherTongueCode   string
	TargetLanguageCode string
	Clock              Clock
}

func (c Config) listens() bool {
	return c.AudioIn != nil || c.VAD != nil || c.STT != nil ||
		c.WhisperModel != "" || c.SileroModel != "" || len(c.TTSVoices) > 0
}

// WHY: a sentinel, because the remedy names a variable of the configuration, which only the caller
// knows.
var ErrNoVoices = errors.New("no TTS voices are configured")

// WHY: apart from New, so that the caller can refuse a bad configuration before it opens a store or
// loads a model.
func (c Config) Validate() error {
	mode, err := resolveMode(c.Mode)
	if err != nil {
		return err
	}
	if mode != ModeSilent && len(c.TTSVoices) == 0 {
		return fmt.Errorf("the voice mode %q speaks, but %w", mode, ErrNoVoices)
	}
	return nil
}

// WHY: both directions of the audio in one block, because they depend on each other: while the
// tutor speaks, the microphone hears the tutor.
type Voice struct {
	pipeline *Pipeline
	gate     *speechGate
	mute     *micMute
	mode     *modeState
	spoken   speech.Speaker
	onDemand speech.Speaker
	closers  []func() error
}

var _ speech.Speaker = (*Voice)(nil)

// WHY: a missing recorder, binary or model fails here, before a user interface exists that could
// not listen or speak. An error closes what was already built. Injected engines belong to the
// caller and are never closed here.
func New(ctx context.Context, cfg Config) (v *Voice, err error) {
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("voice: %w", err)
	}
	mode, err := resolveMode(cfg.Mode)
	if err != nil {
		return nil, fmt.Errorf("voice: %w", err)
	}
	v = &Voice{
		gate:   newSpeechGate(cfg.Clock),
		mute:   &micMute{},
		mode:   newModeState(mode),
		spoken: silent{},
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, v.Close())
			v = nil
		}
	}()
	if cfg.listens() {
		if err := v.buildInput(ctx, cfg); err != nil {
			return v, err
		}
	}
	if len(cfg.TTSVoices) > 0 {
		if err := v.buildOutput(ctx, cfg); err != nil {
			return v, err
		}
	}
	return v, nil
}

func (v *Voice) buildInput(ctx context.Context, cfg Config) error {
	in := cfg.AudioIn
	if in == nil {
		rec, err := mic.FindRecorder("")
		if err != nil {
			return err
		}
		in = mic.New(rec)
	}
	recognizer := cfg.STT
	if recognizer == nil {
		if cfg.WhisperModel == "" {
			return errors.New("voice: voice input is on but no speech-to-text model is named")
		}
		path, err := cfg.Models.Ensure(ctx, cfg.WhisperModel)
		if err != nil {
			return err
		}
		client, err := whisper.New(path, whisper.Config{MotherTongue: cfg.MotherTongueCode, TargetLanguage: cfg.TargetLanguageCode})
		if err != nil {
			return err
		}
		recognizer = client
		v.closers = append(v.closers, client.Close)
	}
	detector := cfg.VAD
	if detector == nil {
		if cfg.SileroModel == "" {
			return errors.New("voice: voice input is on but no voice-activity model is named")
		}
		path, err := cfg.Models.Ensure(ctx, cfg.SileroModel)
		if err != nil {
			return err
		}
		client, err := silero.New(path)
		if err != nil {
			return err
		}
		detector = client
		v.closers = append(v.closers, client.Close)
	}
	v.pipeline = NewPipeline(in, detector, recognizer, segmenterConfig(), cfg.Clock)
	return nil
}

// WHY: the voices are fetched here, before a user interface exists, because a download at the first
// spoken sentence would be a silence that nothing explains. Only the languages of the pair are ever
// spoken, so a voice configured for another language costs no download. Piper finds the config of a
// voice beside its model, so both are fetched.
func voiceFiles(ctx context.Context, cfg Config) (map[string]string, error) {
	files := map[string]string{}
	for _, language := range []string{cfg.MotherTongueCode, cfg.TargetLanguageCode} {
		name, ok := cfg.TTSVoices[language]
		if !ok {
			continue
		}
		path, err := cfg.Models.Ensure(ctx, name)
		if err != nil {
			return nil, err
		}
		if _, err := cfg.Models.Ensure(ctx, name+".json"); err != nil {
			return nil, err
		}
		files[language] = path
	}
	return files, nil
}

func (v *Voice) buildOutput(ctx context.Context, cfg Config) error {
	provider := cfg.TTSProvider
	if provider == "" {
		provider = "local"
	}
	var piperBinary string
	if provider == "local" {
		var err error
		if piperBinary, err = findBinary(cfg.PiperBinary, "piper"); err != nil {
			return err
		}
	}
	player, err := findBinary(cfg.PlayerBinary, "afplay")
	if err != nil {
		return err
	}
	voices := cfg.TTSVoices
	if provider == "local" {
		if voices, err = voiceFiles(ctx, cfg); err != nil {
			return err
		}
	}
	engine := synthesis.New(synthesis.Config{
		Provider: provider, PiperBinary: piperBinary, Voices: voices, APIKey: cfg.TTSKey,
	})
	gated := newGatedVoice(NewSpeaker(engine, coreaudio.New(coreaudio.Config{Player: player})), v.gate)
	v.onDemand = gated
	v.spoken = newModeVoice(gated, v.mode)
	return nil
}

func (v *Voice) Speak(ctx context.Context, cmd speech.SpeakCommand) error {
	return v.spoken.Speak(ctx, cmd)
}

// WHY: the learner asked for this sentence by key, so it is heard in every mode. Nil without
// voices: there is nothing to ask.
func (v *Voice) OnDemand() speech.Speaker { return v.onDemand }

func (v *Voice) CanListen() bool { return v.pipeline != nil }

func (v *Voice) CanSpeak() bool { return v.onDemand != nil }

// WHY: blocks until the stream of audio ends, the voice gives up on a dead microphone or ctx is
// cancelled, so the caller owns the goroutine and knows when no engine runs any more.
func (v *Voice) Listen(ctx context.Context, sink input.Sink, logf func(format string, args ...any)) {
	if v.pipeline == nil {
		return
	}
	b := &bridge{sink: sink, events: v.pipeline, gate: v.gate, mute: v.mute, logf: logf}
	b.run(ctx)
}

func (v *Voice) ToggleMute() bool { return v.mute.Toggle() }

func (v *Voice) Mode() string { return string(v.mode.Get()) }

func (v *Voice) CycleMode() string { return string(v.mode.Cycle()) }

func (v *Voice) Close() error {
	var errs []error
	for _, fn := range v.closers {
		errs = append(errs, fn())
	}
	v.closers = nil
	return errors.Join(errs...)
}

// WHY: the voice of a run without voices: the texts reach the screen, not the air.
type silent struct{}

func (silent) Speak(context.Context, speech.SpeakCommand) error { return nil }

func findBinary(override, name string) (string, error) {
	if strings.ContainsRune(override, filepath.Separator) {
		return override, nil
	}
	if override != "" {
		name = override
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("voice: the %s binary is not on PATH: %w", name, err)
	}
	return path, nil
}

// WHY: the endpointing geometry the voice block's tests pin — the thresholds and the silence
// rules the segmenter runs on; F3 varies the silence durations per level, and this is the
// canonical set until then.
func segmenterConfig() SegmenterConfig {
	return SegmenterConfig{
		Threshold:    0.5,
		NegThreshold: 0.35,
		EndSilence:   500 * time.Millisecond,
		TurnSilence:  1200 * time.Millisecond,
		MinSpeech:    250 * time.Millisecond,
		MaxSpeech:    25 * time.Second,
		PreRoll:      300 * time.Millisecond,
	}
}
