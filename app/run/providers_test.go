package run

// WHY: the provider profiles, the opt-in gate and the env reading — the promise that a remote
// engine is active only on an explicit provider plus a key, and that the user is told.

import (
	"strings"
	"testing"
)

func TestLLMProfiles(t *testing.T) {
	tests := []struct {
		provider     string
		adapter      string
		protocol     string
		endpoint     string
		remote       bool
		needsKey     bool
		wantNoticeIn string
	}{
		{"local", "openai", "openai-compatible", "http://127.0.0.1:8000/v1", false, false, ""},
		{"omlx", "omlx", "openai-compatible", "http://127.0.0.1:8000/v1", false, false, ""},
		{"litellm", "litellm", "openai-compatible", "http://127.0.0.1:4000/v1", true, true, "http://127.0.0.1:4000/v1"},
		{"openai", "openai", "openai-compatible", "https://api.openai.com/v1", true, true, "https://api.openai.com/v1"},
		{"anthropic", "anthropic", "anthropic", "https://api.anthropic.com", true, true, "https://api.anthropic.com"},
	}
	for _, tt := range tests {
		t.Run(tt.provider, func(t *testing.T) {
			llm, _, notices, err := ResolveEngines(tt.provider, "", "m", "the-key", "local", "", "", nil)
			if err != nil {
				t.Fatal(err)
			}
			if llm.Provider != tt.provider || llm.Adapter != tt.adapter || llm.Protocol != tt.protocol {
				t.Errorf("plan = %+v, want provider %s adapter %s protocol %s", llm, tt.provider, tt.adapter, tt.protocol)
			}
			if llm.Endpoint != tt.endpoint {
				t.Errorf("endpoint = %q, want the profile default %q", llm.Endpoint, tt.endpoint)
			}
			if llm.Remote != tt.remote {
				t.Errorf("remote = %v, want %v", llm.Remote, tt.remote)
			}
			if llm.Model != "m" || llm.Key != "the-key" {
				t.Errorf("model/key = %q/%q, want m/the-key", llm.Model, llm.Key)
			}
			if tt.remote {
				if len(notices) != 1 || !strings.Contains(notices[0], tt.wantNoticeIn) || !strings.Contains(notices[0], tt.provider) {
					t.Errorf("notices = %v, want one naming %s and %s", notices, tt.wantNoticeIn, tt.provider)
				}
			} else if len(notices) != 0 {
				t.Errorf("notices = %v, a local engine prints none", notices)
			}
		})
	}
}

func TestLLMEndpointOverrideWins(t *testing.T) {
	llm, _, _, err := ResolveEngines("openai", "https://proxy.example/v1", "m", "k", "local", "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if llm.Endpoint != "https://proxy.example/v1" {
		t.Errorf("endpoint = %q, want the override", llm.Endpoint)
	}
}

func TestEmptyProvidersTakeTheLocalDefaults(t *testing.T) {
	llm, tts, notices, err := ResolveEngines("", "", "m", "", "", "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if llm.Provider != "omlx" || llm.Endpoint != "http://127.0.0.1:8000/v1" || llm.Remote {
		t.Errorf("llm = %+v, want local omlx at 127.0.0.1:8000", llm)
	}
	if tts.Provider != "local" || tts.Command != "piper" || tts.Remote {
		t.Errorf("tts = %+v, want local piper", tts)
	}
	if len(notices) != 0 {
		t.Errorf("notices = %v, want none", notices)
	}
}

func TestLocalLLMNeedsNoKey(t *testing.T) {
	for _, p := range []string{"local", "omlx"} {
		if _, _, _, err := ResolveEngines(p, "", "m", "", "local", "", "", nil); err != nil {
			t.Errorf("%s with no key: %v, want none", p, err)
		}
	}
}

func TestRemoteLLMWithoutKeyFailsVisibly(t *testing.T) {
	for _, p := range []string{"litellm", "openai", "anthropic"} {
		_, _, _, err := ResolveEngines(p, "", "m", "", "local", "", "", nil)
		if err == nil {
			t.Fatalf("%s with no key: no error — the opt-in gate must not fall back silently", p)
		}
		want := "run: the " + p + " LLM provider is remote and needs a key: set LLM_KEY"
		if err.Error() != want {
			t.Errorf("error = %q, want %q", err, want)
		}
	}
}

func TestUnknownProvidersFail(t *testing.T) {
	if _, _, _, err := ResolveEngines("nope", "", "m", "k", "local", "", "", nil); err == nil || !strings.Contains(err.Error(), `"nope"`) {
		t.Errorf("unknown LLM provider error = %v, want one naming it", err)
	}
	if _, _, _, err := ResolveEngines("omlx", "", "m", "", "nope", "", "", nil); err == nil || !strings.Contains(err.Error(), `"nope"`) {
		t.Errorf("unknown TTS provider error = %v, want one naming it", err)
	}
}

func TestTTSProfiles(t *testing.T) {
	tests := []struct {
		provider string
		protocol string
		endpoint string
	}{
		{"elevenlabs", "elevenlabs", "https://api.elevenlabs.io"},
		{"openai-tts", "openai-tts", "https://api.openai.com/v1"},
	}
	for _, tt := range tests {
		t.Run(tt.provider, func(t *testing.T) {
			_, tts, notices, err := ResolveEngines("omlx", "", "m", "", tt.provider, "", "tts-secret", map[string]string{"de": "voice-de"})
			if err != nil {
				t.Fatal(err)
			}
			if !tts.Remote || tts.Provider != tt.provider || tts.Protocol != tt.protocol || tts.Endpoint != tt.endpoint || tts.Key != "tts-secret" {
				t.Errorf("plan = %+v, want remote %s at %s", tts, tt.provider, tt.endpoint)
			}
			if tts.Voices["de"] != "voice-de" {
				t.Errorf("voices = %v, want the given voice kept", tts.Voices)
			}
			if len(notices) != 1 || !strings.Contains(notices[0], tt.endpoint) || !strings.Contains(notices[0], "TTS") {
				t.Errorf("notices = %v, want one naming the TTS engine and %s", notices, tt.endpoint)
			}
		})
	}
}

func TestRemoteTTSWithoutKeyFailsVisibly(t *testing.T) {
	for _, p := range []string{"elevenlabs", "openai-tts"} {
		_, _, _, err := ResolveEngines("omlx", "", "m", "", p, "", "", nil)
		want := "run: the " + p + " TTS provider is remote and needs a key: set TTS_KEY"
		if err == nil || err.Error() != want {
			t.Errorf("error = %v, want %q", err, want)
		}
	}
}

func TestLocalTTSKeepsPiperDefaults(t *testing.T) {
	_, tts, _, err := ResolveEngines("omlx", "", "m", "", "local", "/opt/piper", "", map[string]string{"de": "de-custom"})
	if err != nil {
		t.Fatal(err)
	}
	if tts.Command != "/opt/piper" {
		t.Errorf("command = %q, want /opt/piper", tts.Command)
	}
	if tts.Voices["de"] != "de-custom" || tts.Voices["en"] != "en_US-lessac-medium" {
		t.Errorf("voices = %v, want de overridden and en defaulted to the piper voice", tts.Voices)
	}
	// WHY: the pair is configuration (i18n) — the local defaults must cover a Spanish target too,
	// so a de→es run on the local engine voices the practice sentence without any configuration.
	if tts.Voices["es"] != "es_ES-sharvard-medium" {
		t.Errorf("voices = %v, want es defaulted to the piper voice too", tts.Voices)
	}
}

func TestNoticesNeverContainKeys(t *testing.T) {
	_, _, notices, err := ResolveEngines("openai", "", "m", "sk-llm-secret", "elevenlabs", "", "xi-tts-secret", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(notices) != 2 {
		t.Fatalf("notices = %v, want one per remote engine", notices)
	}
	for _, n := range notices {
		if strings.Contains(n, "secret") || !strings.HasPrefix(n, "talk-to-learn: ") {
			t.Errorf("notice = %q, want the talk-to-learn: prefix and no key", n)
		}
	}
	if !strings.Contains(notices[0], "LLM runs remotely at https://api.openai.com/v1 (openai)") {
		t.Errorf("LLM notice = %q", notices[0])
	}
}

func lookupFrom(env map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	}
}

func TestReadEnvDefaults(t *testing.T) {
	s, warnings := ReadEnv(lookupFrom(nil))
	if s.LLMProvider != "omlx" || s.TTSProvider != "local" || s.TTSCommand != "piper" {
		t.Errorf("settings = %+v, want omlx / local / piper", s)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %v, want none", warnings)
	}
}

// WHY: the voice mode is configuration like the language pair — read from the environment,
// empty when unset so the wiring applies its default (silent); the resolver owns the validation,
// the reader only carries the raw value.
func TestReadEnvVoiceMode(t *testing.T) {
	s, _ := ReadEnv(lookupFrom(map[string]string{"VOICE_MODE": "conversation"}))
	if s.VoiceMode != "conversation" {
		t.Errorf("VoiceMode = %q, want %q", s.VoiceMode, "conversation")
	}
	d, _ := ReadEnv(lookupFrom(nil))
	if d.VoiceMode != "" {
		t.Errorf("VoiceMode = %q, want empty: unset means the wiring's default", d.VoiceMode)
	}
}

// WHY: the level is configuration like the pair and the voice mode — read from the environment,
// empty when unset so the wiring resumes the stored level (A1 on the first run); the run's CEFR
// gate owns the validation, the reader only carries the raw value.
func TestReadEnvLevel(t *testing.T) {
	s, _ := ReadEnv(lookupFrom(map[string]string{"LEVEL": "B2"}))
	if s.Level != "B2" {
		t.Errorf("Level = %q, want %q", s.Level, "B2")
	}
	d, _ := ReadEnv(lookupFrom(nil))
	if d.Level != "" {
		t.Errorf("Level = %q, want empty: unset means the stored level resumes", d.Level)
	}
}

// WHY: the sentence cap is configuration like the level — the reader carries the raw value, empty
// when unset so the flag's default (and the stored cap) take over; the wiring parses it, and a
// non-numeric value fails the run visibly.
func TestReadEnvMaxWords(t *testing.T) {
	s, _ := ReadEnv(lookupFrom(map[string]string{"MAX_WORDS": "10"}))
	if s.MaxWords != "10" {
		t.Errorf("MaxWords = %q, want %q", s.MaxWords, "10")
	}
	d, _ := ReadEnv(lookupFrom(nil))
	if d.MaxWords != "" {
		t.Errorf("MaxWords = %q, want empty: unset means the flag default and the stored cap", d.MaxWords)
	}
}

func TestReadEnvNewNames(t *testing.T) {
	s, warnings := ReadEnv(lookupFrom(map[string]string{
		"LLM_PROVIDER": "openai", "LLM_ENDPOINT": "https://e/v1", "LLM_MODEL": "gpt", "LLM_KEY": "k",
		"TTS_PROVIDER": "elevenlabs", "TTS_COMMAND": "kokoro", "TTS_KEY": "tk",
		"TTS_VOICE_DE": "vde", "TTS_VOICE_EN": "ven", "MODELS_DIR": "/m", "MIC_COMMAND": "rec",
		"TUTOR_PROMPT_FILE": "~/tutor.md",
	}))
	want := EnvSettings{
		LLMProvider: "openai", LLMEndpoint: "https://e/v1", LLMModel: "gpt", LLMKey: "k",
		TTSProvider: "elevenlabs", TTSCommand: "kokoro", TTSKey: "tk",
		Voices:    map[string]string{"de": "vde", "en": "ven"},
		ModelsDir: "/m", MicCommand: "rec", ScenarioPromptFile: "~/tutor.md",
	}
	if s.LLMProvider != want.LLMProvider || s.LLMEndpoint != want.LLMEndpoint || s.LLMModel != want.LLMModel ||
		s.LLMKey != want.LLMKey || s.TTSProvider != want.TTSProvider || s.TTSCommand != want.TTSCommand ||
		s.TTSKey != want.TTSKey || s.ModelsDir != want.ModelsDir || s.MicCommand != want.MicCommand ||
		s.ScenarioPromptFile != want.ScenarioPromptFile {
		t.Errorf("settings = %+v, want %+v", s, want)
	}
	if s.Voices["de"] != "vde" || s.Voices["en"] != "ven" || len(s.Voices) != 2 {
		t.Errorf("voices = %v, want de and en", s.Voices)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %v, want none", warnings)
	}
}

// WHY: the pair is configuration (i18n): the app must be able to voice any language it knows, so
// every known code gets its TTS_VOICE_<CODE> variable — and only those. A variable for an unknown
// code is never even looked up: a typo cannot create a voice the app cannot use, and the set of
// voice variables is exactly the set of languages a pair may name.
func TestReadEnvVoicesForKnownCodes(t *testing.T) {
	env := map[string]string{
		"TTS_VOICE_ES": "es-voice", "TTS_VOICE_FR": "fr-voice",
		"TTS_VOICE_IT": "it-voice", "TTS_VOICE_TR": "tr-voice",
		"TTS_VOICE_FOO": "foo-voice",
	}
	lookedUp := map[string]bool{}
	lookup := func(k string) (string, bool) {
		lookedUp[k] = true
		return lookupFrom(env)(k)
	}
	s, _ := ReadEnv(lookup)
	want := map[string]string{"es": "es-voice", "fr": "fr-voice", "it": "it-voice", "tr": "tr-voice"}
	for code, voice := range want {
		if s.Voices[code] != voice {
			t.Errorf("voices[%q] = %q, want %q", code, s.Voices[code], voice)
		}
	}
	if len(s.Voices) != len(want) {
		t.Errorf("voices = %v, want exactly %v", s.Voices, want)
	}
	if lookedUp["TTS_VOICE_FOO"] {
		t.Error("ReadEnv looked up TTS_VOICE_FOO: an unknown code must not create a voice")
	}
}

// WHY: the pair is configuration (i18n): MOTHER_TONGUE and TARGET_LANGUAGE name the languages the
// prompts, the schema and the engines anchor on; empty keeps the MVP default the wiring applies.
func TestReadEnvPair(t *testing.T) {
	s, _ := ReadEnv(lookupFrom(map[string]string{
		"MOTHER_TONGUE": "German", "TARGET_LANGUAGE": "Spanish",
	}))
	if s.MotherTongue != "German" || s.TargetLanguage != "Spanish" {
		t.Errorf("settings = %+v, want the configured pair", s)
	}
	d, _ := ReadEnv(lookupFrom(nil))
	if d.MotherTongue != "" || d.TargetLanguage != "" {
		t.Errorf("settings = %+v, want an empty pair (the default)", d)
	}
}

func TestReadEnvDeprecatedAliases(t *testing.T) {
	s, warnings := ReadEnv(lookupFrom(map[string]string{
		"TALK_TO_LEARN_PIPER": "/old/piper", "TALK_TO_LEARN_MODELS": "/old/models", "TALK_TO_LEARN_MIC_COMMAND": "old-rec",
	}))
	if s.TTSCommand != "/old/piper" || s.ModelsDir != "/old/models" || s.MicCommand != "old-rec" {
		t.Errorf("settings = %+v, want the old values honoured", s)
	}
	want := []string{
		"talk-to-learn: TALK_TO_LEARN_PIPER is renamed to TTS_COMMAND",
		"talk-to-learn: TALK_TO_LEARN_MODELS is renamed to MODELS_DIR",
		"talk-to-learn: TALK_TO_LEARN_MIC_COMMAND is renamed to MIC_COMMAND",
	}
	if strings.Join(warnings, "\n") != strings.Join(want, "\n") {
		t.Errorf("warnings = %v, want %v", warnings, want)
	}
}

func TestReadEnvNewNameWinsOverOld(t *testing.T) {
	s, warnings := ReadEnv(lookupFrom(map[string]string{
		"TTS_COMMAND": "new-piper", "TALK_TO_LEARN_PIPER": "old-piper",
	}))
	if s.TTSCommand != "new-piper" {
		t.Errorf("TTSCommand = %q, want the new name to win", s.TTSCommand)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "TALK_TO_LEARN_PIPER is renamed to TTS_COMMAND") {
		t.Errorf("warnings = %v, want the rename warning because the old name is set", warnings)
	}
}

func TestReadEnvLegacyOMLXKey(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"default provider takes it", map[string]string{"OMLX_KEY": "legacy"}, "legacy"},
		{"openai-compatible remote takes it", map[string]string{"OMLX_KEY": "legacy", "LLM_PROVIDER": "openai"}, "legacy"},
		{"LLM_KEY wins", map[string]string{"OMLX_KEY": "legacy", "LLM_KEY": "new"}, "new"},
		{"anthropic ignores it", map[string]string{"OMLX_KEY": "legacy", "LLM_PROVIDER": "anthropic"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := ReadEnv(lookupFrom(tt.env))
			if s.LLMKey != tt.want {
				t.Errorf("LLMKey = %q, want %q", s.LLMKey, tt.want)
			}
		})
	}
}
