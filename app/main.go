package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/run"
)

// WHY: the real version is injected at build time; "dev" is only the fallback.
var version = "dev"

// WHY: the first frames render before the terminal reports its size; WindowSizeMsg resizes the
// shell from then on, so the initial value only shapes the very first paint.
const initialWidth = 80

// WHY: a stalled LLM server would otherwise hang the turn with no end; the deadline is a first
// guess sized for a reasoning model and gets revisited with the S2 latency measurements.
const defaultLLMTimeout = 60 * time.Second

func main() {
	if err := start(); err != nil {
		fmt.Fprintln(os.Stderr, "talk-to-learn:", err)
		os.Exit(1)
	}
}

func start() error {
	showVersion := flag.Bool("version", false, "print the version and exit")
	llmBase := flag.String("llm-base", "http://127.0.0.1:8000/v1", "base URL of the OpenAI-compatible LLM server")
	llmModel := flag.String("llm-model", "Qwen4-35B-A3B-oQ6e-mtp", "model name the LLM server serves")
	llmTimeout := flag.Duration("llm-timeout", defaultLLMTimeout, "deadline for a single LLM request")
	llmEffort := flag.String("llm-reasoning-effort", "low", `reasoning effort for the LLM server (low, medium, high; the S2-lite probes measured "low" under the 3 s target with the schema and verdicts intact; an empty value sends nothing and defers to the server default — the escape for servers that reject the field)`)
	level := flag.String("level", "", "starting CEFR level for the practice (A1-C2; empty takes the A1 default)")
	maxWords := flag.Int("max-words", 0, "maximum words per practice sentence the tutor gives (0 takes the six-word default)")
	dbPath := flag.String("db", "", "SQLite file holding the learned words and difficulty across runs (empty takes the app's data directory)")
	flag.Parse()

	if *showVersion {
		fmt.Println("talk-to-learn", version)
		return nil
	}

	// WHY: the key comes from the environment only — a flag would leak it into shell history and
	// the process listing, and nothing logs the environment; without it no session can run.
	apiKey := os.Getenv("OMLX_KEY")
	if apiKey == "" {
		return errors.New("no LLM API key: set the OMLX_KEY environment variable")
	}

	// WHY: main does not validate the timeout — run.Run owns that check, so the binary and the
	// tests cannot diverge on it.
	return run.Run(run.Config{
		User:             "learner-1",
		BaseURL:          *llmBase,
		Model:            *llmModel,
		APIKey:           apiKey,
		Timeout:          *llmTimeout,
		InitialWidth:     initialWidth,
		ReasoningEffort:  *llmEffort,
		Level:            *level,
		MaxSentenceWords: *maxWords,
		DBPath:           *dbPath,
		// WHY: voice input is on — the binary names the catalogue models; TALK_TO_LEARN_MODELS
		// points the model manager at a directory of models (the variable the real-model tests
		// use), so models already on disk are reused instead of downloaded again.
		Voice: run.VoiceConfig{
			WhisperModel: "whisper-small",
			SileroModel:  "silero-v6.2.0",
			ModelDir:     os.Getenv("TALK_TO_LEARN_MODELS"),
			// WHY: the tutor speaks — the guidance in the mother tongue (English), the practice
			// sentence in the target (German); the pair is locked (Key Decisions, 2026-12-18),
			// and M9's language pack will feed these from data. TALK_TO_LEARN_PIPER overrides
			// the piper binary, like TALK_TO_LEARN_MIC_COMMAND does for the recorder.
			TTSVoices:   map[string]string{"en": "en_US-lessac-medium", "de": "de_DE-thorsten-medium"},
			PiperBinary: os.Getenv("TALK_TO_LEARN_PIPER"),
		},
	})
}
