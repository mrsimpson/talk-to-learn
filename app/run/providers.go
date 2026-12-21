package run

// WHY: RED-phase stub — the profile table, the opt-in gate and the env reading are pinned by
// providers_test.go; the implementation follows in the green phase.

// WHY: the resolved LLM engine — what the factory is fed and what the privacy notice names.
type LLMPlan struct {
	Provider string
	Adapter  string
	Protocol string
	Endpoint string
	Model    string
	Key      string
	Remote   bool
}

// WHY: the resolved TTS engine — the provider's kind, the local command or the remote endpoint
// and key, and the voice id per language.
type TTSPlan struct {
	Provider string
	Protocol string
	Command  string
	Endpoint string
	Key      string
	Voices   map[string]string
	Remote   bool
}

// WHY: the raw settings read from the environment, before the profiles resolve them.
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
}

// WHY: ReadEnv reads the new variable names and honours the old ones as deprecated aliases.
func ReadEnv(lookup func(string) (string, bool)) (EnvSettings, []string) {
	return EnvSettings{}, nil
}

// WHY: ResolveEngines turns the settings into the two engine plans, the privacy notices of the
// remote engines and the opt-in gate's error.
func ResolveEngines(llmProvider, llmEndpoint, llmModel, llmKey, ttsProvider, ttsCommand, ttsKey string, voices map[string]string) (LLMPlan, TTSPlan, []string, error) {
	return LLMPlan{}, TTSPlan{}, nil, nil
}
