package tts

import (
	"context"
	"fmt"

	"github.com/mrsimpson/talk-to-learn/app/models"
	"github.com/mrsimpson/talk-to-learn/app/tts/piper"
	"github.com/mrsimpson/talk-to-learn/app/tts/remote"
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
	// WHY: language (ISO 639-1) → the provider's voice id. For the local engine the id is the
	// catalog name of the voice's model (its config is the name plus ".json"); a remote provider
	// takes the id as its own voice identifier.
	Voices map[string]string
	// WHY: the key of a remote provider; empty for the local engine, which never needs one.
	APIKey string
	// WHY: the base URL of a remote provider; empty takes the adapter's documented default.
	Endpoint string
}

// WHY: an unknown provider answers with a port whose every call fails visibly,
// so a misconfiguration surfaces as a failure event at the first speech, never as a silent
// fallback to another engine (engines are chosen by configuration only).
func New(cfg Config) voice.TTS {
	switch cfg.Provider {
	case "local":
		voices := make(map[string]piper.Voice, len(cfg.Voices))
		for lang, model := range cfg.Voices {
			// WHY: the catalogue carries the config beside the model (name + ".json") — piper
			// discovers it next to the model, and both are verified files.
			voices[lang] = piper.Voice{Model: model, Config: model + ".json"}
		}
		return piper.New(piper.Config{Binary: cfg.PiperBinary, Models: cfg.Models, Voices: voices})
	case "elevenlabs":
		return remote.NewElevenLabs(remote.Config{APIKey: cfg.APIKey, BaseURL: cfg.Endpoint, Voices: cfg.Voices})
	case "openai-tts":
		return remote.NewOpenAI(remote.Config{APIKey: cfg.APIKey, BaseURL: cfg.Endpoint, Voices: cfg.Voices})
	default:
		return unavailable{err: fmt.Errorf("tts: unknown provider %q", cfg.Provider)}
	}
}

type unavailable struct{ err error }

func (u unavailable) Synthesize(context.Context, voice.SynthesizeCommand) ([]byte, error) {
	return nil, u.err
}
