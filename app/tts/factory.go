package tts

import (
	"context"
	"fmt"

	"github.com/mrsimpson/talk-to-learn/app/models"
	"github.com/mrsimpson/talk-to-learn/app/tts/piper"
	// WHY: the remote adapters are scaffolded, not built — the blank import keeps the parent's
	// wiring of its child in place until the factory constructs them.
	_ "github.com/mrsimpson/talk-to-learn/app/tts/remote"
	"github.com/mrsimpson/talk-to-learn/app/voice"
)

type Config struct {
	// WHY: the provider picks the engine: "local" is piper, "elevenlabs" and "openai-tts" are the
	// remote adapters, which are chosen explicitly and never by default.
	Provider string
	// WHY: the piper executable — an absolute path; the composition root resolves it.
	PiperBinary string
	// WHY: if-models — the only way the local engine reaches a voice model file.
	Models models.Catalog
	// WHY: language (ISO 639-1) → the catalog names of the voice's model and its config.
	Voices map[string]Voice
	// WHY: the key of a remote provider; empty for the local engine, which never needs one.
	APIKey string
}

type Voice struct {
	Model  string
	Config string
}

// WHY: an unknown or not yet built provider answers with a port whose every call fails visibly,
// so a misconfiguration surfaces as a failure event at the first speech, never as a silent
// fallback to another engine (engines are chosen by configuration only).
func New(cfg Config) voice.TTS {
	switch cfg.Provider {
	case "local":
		voices := make(map[string]piper.Voice, len(cfg.Voices))
		for lang, v := range cfg.Voices {
			voices[lang] = piper.Voice{Model: v.Model, Config: v.Config}
		}
		return piper.New(piper.Config{Binary: cfg.PiperBinary, Models: cfg.Models, Voices: voices})
	case "elevenlabs", "openai-tts":
		return unavailable{err: fmt.Errorf("tts: remote TTS not implemented yet")}
	default:
		return unavailable{err: fmt.Errorf("tts: unknown provider %q", cfg.Provider)}
	}
}

type unavailable struct{ err error }

func (u unavailable) Synthesize(context.Context, voice.SynthesizeCommand) ([]byte, error) {
	return nil, u.err
}
