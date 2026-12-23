package run

import (
	"fmt"
	"strings"
)

// WHY: the factory names the LLM profiles resolve to — the wire protocol families an adapter
// speaks. The names are the composition root's own; the core never sees a provider name.
const (
	protocolOpenAICompatible = "openai-compatible"
	protocolAnthropic        = "anthropic"
	protocolLocalCommand     = "local-command"
	protocolElevenLabs       = "elevenlabs"
	protocolOpenAITTS        = "openai-tts"
)

// WHY: a provider is a profile, not a URL (design-engine-configuration, principle 3): the profile
// bundles what actually varies — the adapter the factory builds, the wire protocol, the default
// endpoint — and whether the engine leaves the machine. Remote implies a required key; a local
// profile (including the loopback oMLX) may run keyless.
type llmProfile struct {
	adapter  string
	protocol string
	endpoint string
	remote   bool
}

var llmProfiles = map[string]llmProfile{
	// WHY: "local" has no adapter of its own yet; until an embedded engine exists it is the
	// OpenAI-compatible client on the local default endpoint.
	"local":     {adapter: "openai", protocol: protocolOpenAICompatible, endpoint: "http://127.0.0.1:8000/v1"},
	"omlx":      {adapter: "omlx", protocol: protocolOpenAICompatible, endpoint: "http://127.0.0.1:8000/v1"},
	"litellm":   {adapter: "litellm", protocol: protocolOpenAICompatible, endpoint: "http://127.0.0.1:4000/v1", remote: true},
	"openai":    {adapter: "openai", protocol: protocolOpenAICompatible, endpoint: "https://api.openai.com/v1", remote: true},
	"anthropic": {adapter: "anthropic", protocol: protocolAnthropic, endpoint: "https://api.anthropic.com", remote: true},
}

type ttsProfile struct {
	protocol string
	endpoint string
	remote   bool
}

var ttsProfiles = map[string]ttsProfile{
	"local":      {protocol: protocolLocalCommand},
	"elevenlabs": {protocol: protocolElevenLabs, endpoint: "https://api.elevenlabs.io", remote: true},
	"openai-tts": {protocol: protocolOpenAITTS, endpoint: "https://api.openai.com/v1", remote: true},
}

// WHY: the piper voices the app speaks with when nothing else is configured — one per language the
// catalogue carries, so any pair the configuration names is voiceable on the local engine without
// further setup. They are catalogue names of the local engine, so only the local provider defaults
// to them; a remote provider's voice ids are its own.
var defaultLocalVoices = map[string]string{
	"en": "en_US-lessac-medium",
	"de": "de_DE-thorsten-medium",
	"es": "es_ES-sharvard-medium",
}

// WHY: the resolved LLM engine — what the factory is fed and what the privacy notice names.
// Adapter is the factory's provider name; Provider is what the learner chose.
type LLMPlan struct {
	Provider string
	Adapter  string
	Protocol string
	Endpoint string
	Model    string
	Key      string
	Remote   bool
}

// WHY: the resolved TTS engine — a local engine is named by its command, a remote one by its
// endpoint and key; Voices maps the ISO language code to the provider's voice id.
type TTSPlan struct {
	Provider string
	Protocol string
	Command  string
	Endpoint string
	Key      string
	Voices   map[string]string
	Remote   bool
}

// WHY: ResolveEngines turns the settings into the two engine plans and is the opt-in gate: a
// remote engine without a key is an error that names the engine and the provider — never a
// silent fall back to a local engine. Each active remote engine yields one privacy notice with
// the endpoint and the engine type; the key is never part of it, and local engines yield none.
// An empty provider takes the local default (omlx, local piper), an empty endpoint the
// profile's, an empty command "piper".
func ResolveEngines(llmProvider, llmEndpoint, llmModel, llmKey, ttsProvider, ttsCommand, ttsKey string, voices map[string]string) (LLMPlan, TTSPlan, []string, error) {
	if llmProvider == "" {
		llmProvider = "omlx"
	}
	if ttsProvider == "" {
		ttsProvider = "local"
	}
	lp, ok := llmProfiles[llmProvider]
	if !ok {
		return LLMPlan{}, TTSPlan{}, nil, fmt.Errorf("run: unknown LLM provider %q", llmProvider)
	}
	tp, ok := ttsProfiles[ttsProvider]
	if !ok {
		return LLMPlan{}, TTSPlan{}, nil, fmt.Errorf("run: unknown TTS provider %q", ttsProvider)
	}
	if lp.remote && llmKey == "" {
		return LLMPlan{}, TTSPlan{}, nil, fmt.Errorf("run: the %s LLM provider is remote and needs a key: set LLM_KEY", llmProvider)
	}
	if tp.remote && ttsKey == "" {
		return LLMPlan{}, TTSPlan{}, nil, fmt.Errorf("run: the %s TTS provider is remote and needs a key: set TTS_KEY", ttsProvider)
	}

	llm := LLMPlan{
		Provider: llmProvider,
		Adapter:  lp.adapter,
		Protocol: lp.protocol,
		Endpoint: firstNonEmpty(llmEndpoint, lp.endpoint),
		Model:    llmModel,
		Key:      llmKey,
		Remote:   lp.remote,
	}
	tts := TTSPlan{
		Provider: ttsProvider,
		Protocol: tp.protocol,
		Voices:   map[string]string{},
		Remote:   tp.remote,
	}
	if tp.remote {
		tts.Endpoint = tp.endpoint
		tts.Key = ttsKey
	} else {
		tts.Command = firstNonEmpty(ttsCommand, "piper")
		for lang, id := range defaultLocalVoices {
			tts.Voices[lang] = id
		}
	}
	for lang, id := range voices {
		if id != "" {
			tts.Voices[lang] = id
		}
	}

	var notices []string
	if llm.Remote {
		notices = append(notices, fmt.Sprintf("talk-to-learn: the LLM runs remotely at %s (%s)", llm.Endpoint, llm.Provider))
	}
	if tts.Remote {
		notices = append(notices, fmt.Sprintf("talk-to-learn: the TTS runs remotely at %s (%s)", tts.Endpoint, tts.Provider))
	}
	return llm, tts, notices, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// WHY: the raw settings of the environment, before the profiles resolve them: the new variable
// names with the defaults that keep the zero configuration local (omlx, local piper).
type EnvSettings struct {
	LLMProvider string
	LLMEndpoint string
	LLMModel    string
	LLMKey      string
	TTSProvider string
	TTSCommand  string
	TTSKey      string
	Voices      map[string]string
	ModelsDir   string
	MicCommand  string
	// WHY: the file the learner-tuned tutor prompt is read from; empty takes the built-in prompt.
	ScenarioPromptFile string
	// WHY: the language pair (i18n): the display names the prompts, the schema and the engines
	// anchor on; empty takes the MVP default the wiring applies.
	MotherTongue   string
	TargetLanguage string
	// WHY: how much of the conversation the tutor speaks aloud (VOICE_MODE: silent,
	// conversation, hands-off); empty takes the wiring's default — silent, the text-first
	// conversation. The reader carries the raw value; the resolver owns the validation.
	VoiceMode string
	// WHY: the CEFR level the practice is fixed at (LEVEL); empty takes the stored level —
	// A1 on the first run. The reader carries the raw value; the run's CEFR gate owns the
	// validation, and the flag beats the variable like every other knob.
	Level string
	// WHY: the maximum words per practice sentence (MAX_WORDS); empty takes the flag's default
	// and the stored cap. The reader carries the raw value; the wiring parses it and a
	// non-numeric value fails the run visibly.
	MaxWords string
}

// WHY: the old names are deprecated aliases for one release: honoured, but loudly, so a setup
// that exports them keeps working and learns the new name. The new name wins when both are set.
var renamedVariables = []struct{ old, new string }{
	{"TALK_TO_LEARN_PIPER", "TTS_COMMAND"},
	{"TALK_TO_LEARN_MODELS", "MODELS_DIR"},
	{"TALK_TO_LEARN_MIC_COMMAND", "MIC_COMMAND"},
}

// WHY: ReadEnv reads the configuration from lookup (os.LookupEnv in the binary, a map in the
// tests); an empty value counts as unset, so "LLM_PROVIDER=" in a file means the default. The
// returned warnings name each old variable that is set. OMLX_KEY, the key the app has always
// read, stays the LLM key for the OpenAI-compatible providers when LLM_KEY is not set; the
// Anthropic profile ignores it because the key belongs to another service.
func ReadEnv(lookup func(string) (string, bool)) (EnvSettings, []string) {
	get := func(name string) string {
		v, _ := lookup(name)
		return strings.TrimSpace(v)
	}
	var warnings []string
	renamed := func(old, new string) string {
		if v := get(old); v != "" {
			warnings = append(warnings, fmt.Sprintf("talk-to-learn: %s is renamed to %s", old, new))
		}
		return firstNonEmpty(get(new), get(old))
	}

	s := EnvSettings{
		LLMProvider: firstNonEmpty(get("LLM_PROVIDER"), "omlx"),
		LLMEndpoint: get("LLM_ENDPOINT"),
		LLMModel:    get("LLM_MODEL"),
		LLMKey:      get("LLM_KEY"),
		TTSProvider: firstNonEmpty(get("TTS_PROVIDER"), "local"),
		TTSKey:      get("TTS_KEY"),
		Voices:      map[string]string{},
	}
	s.TTSCommand = firstNonEmpty(renamed(renamedVariables[0].old, renamedVariables[0].new), "piper")
	s.ModelsDir = renamed(renamedVariables[1].old, renamedVariables[1].new)
	s.MicCommand = renamed(renamedVariables[2].old, renamedVariables[2].new)
	s.ScenarioPromptFile = get("TUTOR_PROMPT_FILE")
	s.MotherTongue = get("MOTHER_TONGUE")
	s.TargetLanguage = get("TARGET_LANGUAGE")
	s.VoiceMode = get("VOICE_MODE")
	s.Level = get("LEVEL")
	s.MaxWords = get("MAX_WORDS")

	if s.LLMKey == "" {
		if p, ok := llmProfiles[s.LLMProvider]; ok && p.protocol == protocolOpenAICompatible {
			s.LLMKey = get("OMLX_KEY")
		}
	}
	// WHY: the voice variables follow the known languages: every code a pair may name gets its
	// TTS_VOICE_<CODE>, and no other variable is read — a typo cannot create a voice the app
	// cannot use, and the set of voice variables is exactly the set of languages on offer.
	for _, code := range languageCodes {
		if v := get("TTS_VOICE_" + strings.ToUpper(code)); v != "" {
			s.Voices[code] = v
		}
	}
	return s, warnings
}
