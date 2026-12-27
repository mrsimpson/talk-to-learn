package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/run"
	"github.com/mrsimpson/talk-to-learn/app/voice"
)

// WHY: the real version is injected at build time; "dev" is only the fallback.
var version = "dev"

// WHY: the first frames render before the terminal reports its size; WindowSizeMsg resizes the
// shell from then on, so the initial value only shapes the very first paint.
const initialWidth = 80

// WHY: a stalled LLM server would otherwise hang the turn with no end; the deadline is a first
// guess sized for a reasonable model and gets revisited with the S2 latency measurements.
const defaultLLMTimeout = 60 * time.Second

// WHY: the model the app has always defaulted to; LLM_MODEL and -llm-model override it.
const defaultLLMModel = "Qwen4-35B-A3B-oQ6e-mtp"

func main() {
	if err := start(); err != nil {
		fmt.Fprintln(os.Stderr, "talk-to-learn:", err)
		os.Exit(1)
	}
}

func start() error {
	showVersion := flag.Bool("version", false, "print the version and exit")
	llmBase := flag.String("llm-base", "", "base URL of the LLM server (overrides LLM_ENDPOINT; empty takes the provider's default)")
	llmModel := flag.String("llm-model", "", "model name the LLM server serves (overrides LLM_MODEL)")
	llmTimeout := flag.Duration("llm-timeout", defaultLLMTimeout, "deadline for a single LLM request")
	llmEffort := flag.String("llm-reasoning-effort", "low", `reasoning effort for the LLM server (low, medium, high; the S2-lite probes measured "low" under the 3 s target with the schema and verdicts intact; an empty value sends nothing and defers to the server default — the escape for servers that reject the field)`)
	levelFlag := flag.String("level", "", "starting CEFR level for the practice (A1-C2; overrides LEVEL; empty takes the stored level, A1 on the first run)")
	maxWordsFlag := flag.Int("max-words", 0, "maximum words per practice sentence the tutor gives (overrides MAX_WORDS; 0 takes the six-word default)")
	voiceMode := flag.String("voice-mode", "", "how much of the conversation the tutor speaks aloud: silent (text-first), conversation (its role only) or hands-off (everything; overrides VOICE_MODE)")
	dbPath := flag.String("db", "", "SQLite file holding the learned words and difficulty across runs (empty takes the app's data directory)")
	flag.Parse()

	if *showVersion {
		fmt.Println("talk-to-learn", version)
		return nil
	}

	// WHY: the files fill the environment before anything reads it — real environment >
	// .env.local > .env > defaults. Warnings go to stderr; the loader never prints a value.
	fileWarnings, err := run.LoadDotEnv(".")
	if err != nil {
		return err
	}
	printAll(fileWarnings)

	settings, renameWarnings := run.ReadEnv(os.LookupEnv)
	printAll(renameWarnings)

	// WHY: a flag that is explicitly set beats the environment (flags > real environment > files
	// > defaults); flag.Visit sees only the flags the user passed, so a default never masks a
	// configured value. The provider and the keys have no flag: a secret never goes in a flag.
	explicit := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { explicit[f.Name] = true })
	endpoint, model := settings.LLMEndpoint, settings.LLMModel
	if explicit["llm-base"] {
		endpoint = *llmBase
	}
	if explicit["llm-model"] {
		model = *llmModel
	}
	if model == "" {
		model = defaultLLMModel
	}
	mode := settings.VoiceMode
	if explicit["voice-mode"] {
		mode = *voiceMode
	}
	// WHY: the level is configuration like the mode — the flag beats the environment, and an
	// empty value takes the stored level (A1 on the first run); the run's CEFR gate validates
	// whatever the merge produces, so a typo in .env fails the run visibly.
	level := settings.Level
	if explicit["level"] {
		level = *levelFlag
	}
	// WHY: the sentence cap follows the same precedence — the flag beats the environment, and an
	// empty value takes the flag's default and the stored cap. The environment value is parsed
	// here (the flag is parsed by flag.Parse itself); a non-numeric one ends the run visibly.
	maxWords := *maxWordsFlag
	if !explicit["max-words"] && settings.MaxWords != "" {
		n, err := strconv.Atoi(settings.MaxWords)
		if err != nil {
			return fmt.Errorf("MAX_WORDS %q is not a number", settings.MaxWords)
		}
		maxWords = n
	}

	// WHY: the opt-in gate — a remote provider without a key stops the run here, visibly; the
	// notices name what leaves the machine (endpoint and engine type, never a key). OMLX_KEY is
	// still read as the LLM key of the OpenAI-compatible providers (ReadEnv), so existing
	// setups keep working.
	llm, tts, notices, err := run.ResolveEngines(
		settings.LLMProvider, endpoint, model, settings.LLMKey,
		settings.TTSProvider, settings.TTSCommand, settings.TTSKey, settings.Voices,
	)
	if err != nil {
		return err
	}
	printAll(notices)

	// WHY: main does not validate the timeout — run.Run owns that check, so the binary and the
	// tests cannot diverge on it.
	return run.Run(run.Config{
		User:             "learner-1",
		LLMProtocol:      llm.Protocol,
		LLMProviderName:  llm.Provider,
		BaseURL:          llm.Endpoint,
		Model:            llm.Model,
		APIKey:           llm.Key,
		Timeout:          *llmTimeout,
		InitialWidth:     initialWidth,
		ReasoningEffort:  *llmEffort,
		Level:            level,
		MaxSentenceWords: maxWords,
		DBPath:           *dbPath,
		// WHY: the learner-tuned tutor prompt (TUTOR_PROMPT_FILE) — a file, not a flag, because it
		// is a persistent tuning artefact the learner edits and keeps; empty takes the built-in
		// prompt. The wiring reads, ~-expands and validates it before the program starts.
		ScenarioPromptFile: settings.ScenarioPromptFile,
		// WHY: the language pair (i18n): MOTHER_TONGUE and TARGET_LANGUAGE name the languages the
		// prompts, the schema and the engines anchor on; empty takes the MVP default the wiring
		// applies. The voices follow the pair — TTS_VOICE_<CODE> per language — and a pair the
		// engines do not know fails the run visibly at startup.
		MotherTongue:   settings.MotherTongue,
		TargetLanguage: settings.TargetLanguage,
		// WHY: voice input is on — the binary names the catalogue models; MODELS_DIR points the
		// model manager at a directory of models, so models already on disk are reused instead
		// of downloaded again. The tutor speaks the voices of the TTS plan (per language, the
		// guidance in the mother tongue and the practice sentence in the target); M9's language
		// pack will feed the pair from data. MIC_COMMAND reaches the recorder through its own
		// environment read.
		ModelDir: settings.ModelsDir,
		Voice: voice.Config{
			WhisperModel: "whisper-small",
			SileroModel:  "silero-v6.2.0",
			TTSVoices:    tts.Voices,
			PiperBinary:  tts.Command,
			TTSProvider:  tts.Provider,
			TTSKey:       tts.Key,
			// WHY: the voice mode — how much of the conversation the tutor speaks aloud; the
			// flag beats the environment, empty takes silent and the wiring validates the rest.
			Mode: mode,
		},
	})
}

func printAll(lines []string) {
	for _, l := range lines {
		fmt.Fprintln(os.Stderr, l)
	}
}
