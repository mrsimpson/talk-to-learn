package llmtutor

import (
	"context"
	"fmt"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/llmtutor/anthropic"
	"github.com/mrsimpson/talk-to-learn/app/llmtutor/openai"
	"github.com/mrsimpson/talk-to-learn/app/llmtutor/prompting"
	"github.com/mrsimpson/talk-to-learn/app/session/llm"
)

const (
	ProtocolOpenAICompatible = "openai-compatible"
	ProtocolAnthropic        = "anthropic"
)

type Config struct {
	// WHY: the protocol, not the provider: many providers speak one protocol, and which provider
	// speaks which is configuration (dec-provider-profiles).
	Protocol string
	// WHY: the deadline of one request; without it a stalled server would hang the turn forever.
	// Zero sets none.
	Timeout time.Duration
	BaseURL string
	Model   string
	APIKey  string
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

// WHY: the composition root may import this block but not the prompting child, so the template
// validation it must run at startup is exposed here — a typo'd placeholder fails the run before a
// program starts instead of reaching the model as literal braces.
func ValidateScenarioPrompt(raw string) error {
	return prompting.ValidateScenarioTemplate(raw)
}

// WHY: an unknown protocol answers with a port whose every call fails visibly,
// so a misconfiguration surfaces as a failure event in the TUI at the first turn, never as a
// silent fallback to another provider (engines are chosen by configuration only).
func New(cfg Config) llm.LLM {
	client := newClient(cfg)
	if cfg.Timeout <= 0 {
		return client
	}
	return withTimeout{inner: client, timeout: cfg.Timeout}
}

func newClient(cfg Config) llm.LLM {
	switch cfg.Protocol {
	case ProtocolOpenAICompatible:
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
	case ProtocolAnthropic:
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
		return unavailable{err: fmt.Errorf("llm: unknown wire protocol %q", cfg.Protocol)}
	}
}

type unavailable struct{ err error }

func (u unavailable) Complete(context.Context, llm.Request) (llm.Answer, error) {
	return llm.Answer{}, u.err
}

type withTimeout struct {
	inner   llm.LLM
	timeout time.Duration
}

func (t withTimeout) Complete(ctx context.Context, req llm.Request) (llm.Answer, error) {
	ctx, cancel := context.WithTimeout(ctx, t.timeout)
	defer cancel()
	return t.inner.Complete(ctx, req)
}
