package llmtutor

import (
	"context"
	"fmt"

	"github.com/mrsimpson/talk-to-learn/app/llmtutor/anthropic"
	"github.com/mrsimpson/talk-to-learn/app/llmtutor/openai"
	"github.com/mrsimpson/talk-to-learn/app/llmtutor/shared"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

type Config struct {
	// WHY: the provider picks the wire protocol; openai, omlx and litellm all speak the
	// OpenAI-compatible chat completions API, anthropic its own Messages API.
	Provider string
	BaseURL  string
	Model    string
	APIKey   string
	// WHY: the S2-lite probes showed reasoning volume dominates the turn's latency; the effort
	// knob is passed through verbatim and left empty to defer to the server's default.
	ReasoningEffort string
	// WHY: the language pair is locked in as configuration (Key Decisions, 2026-12-18): the
	// prompts anchor the display names, the wire's bilingual fields are keyed by the ISO codes.
	MotherTongue       string
	TargetLanguage     string
	MotherTongueCode   string
	TargetLanguageCode string
	// WHY: the learner-tuned scenario prompt (TUTOR_PROMPT_FILE, read by the composition root);
	// empty renders the built-in prompt, so the zero-configuration behaviour is untouched.
	ScenarioPrompt string
}

// WHY: the composition root may import this block but not the shared child, so the template
// validation it must run at startup is exposed here — a typo'd placeholder fails the run before a
// program starts instead of reaching the model as literal braces.
func ValidateScenarioPrompt(raw string) error {
	return shared.ValidateScenarioTemplate(raw)
}

// WHY: an unknown provider answers with a port whose every call fails visibly,
// so a misconfiguration surfaces as a failure event in the TUI at the first turn, never as a
// silent fallback to another provider (engines are chosen by configuration only).
func New(cfg Config) session.LLM {
	switch cfg.Provider {
	case "openai", "omlx", "litellm":
		return openai.New(openai.Config{
			BaseURL:            cfg.BaseURL,
			Model:              cfg.Model,
			APIKey:             cfg.APIKey,
			ReasoningEffort:    cfg.ReasoningEffort,
			MotherTongue:       cfg.MotherTongue,
			TargetLanguage:     cfg.TargetLanguage,
			MotherTongueCode:   cfg.MotherTongueCode,
			TargetLanguageCode: cfg.TargetLanguageCode,
			ScenarioPrompt:     cfg.ScenarioPrompt,
		})
	case "anthropic":
		return anthropic.New(anthropic.Config{
			BaseURL:            cfg.BaseURL,
			Model:              cfg.Model,
			APIKey:             cfg.APIKey,
			ReasoningEffort:    cfg.ReasoningEffort,
			MotherTongue:       cfg.MotherTongue,
			TargetLanguage:     cfg.TargetLanguage,
			MotherTongueCode:   cfg.MotherTongueCode,
			TargetLanguageCode: cfg.TargetLanguageCode,
			ScenarioPrompt:     cfg.ScenarioPrompt,
		})
	default:
		return unavailable{err: fmt.Errorf("llm: unknown provider %q", cfg.Provider)}
	}
}

type unavailable struct{ err error }

func (u unavailable) Complete(context.Context, session.LLMRequest) (session.LLMAnswer, error) {
	return session.LLMAnswer{}, u.err
}
