package run

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"charm.land/bubbletea/v2"

	"github.com/mrsimpson/talk-to-learn/app/learner"
	"github.com/mrsimpson/talk-to-learn/app/llmtutor"
	"github.com/mrsimpson/talk-to-learn/app/models"
	"github.com/mrsimpson/talk-to-learn/app/models/catalog"
	"github.com/mrsimpson/talk-to-learn/app/session"
	"github.com/mrsimpson/talk-to-learn/app/session/events"
	"github.com/mrsimpson/talk-to-learn/app/sqlite"
	"github.com/mrsimpson/talk-to-learn/app/tui"
	"github.com/mrsimpson/talk-to-learn/app/vocabularyfile"
	"github.com/mrsimpson/talk-to-learn/app/voice"
)

type Config struct {
	User    string
	BaseURL string
	Model   string
	APIKey  string
	// WHY: the wire protocol of the resolved engine plan; empty takes the OpenAI-compatible one,
	// which the tests and the zero config use.
	LLMProtocol string
	// WHY: the provider the user named (omlx, anthropic, ...), for display only: several providers
	// share one protocol.
	LLMProviderName string
	Timeout         time.Duration
	InitialWidth    int

	// WHY: the SQLite file holding the learner's persistent capability model — the learned words and
	// the difficulty level, across runs. Empty takes the app's XDG data directory; the wiring creates
	// the directory and fails the run visibly on a bad path.
	DBPath string

	// WHY: the S2-lite probes measured the reasoning-effort knob as the latency lever that holds
	// the schema and the verdicts; empty leaves the server's own default in charge.
	ReasoningEffort string

	// WHY: the file the learner-tuned tutor prompt is read from (TUTOR_PROMPT_FILE); empty takes
	// the built-in prompt. The wiring expands ~, reads it, and validates its placeholders before a
	// program starts, so a missing file or a typo'd placeholder fails the run visibly.
	ScenarioPromptFile string

	// WHY: what the learner configured about the audio; the run adds the models, the language pair
	// and the clock. The zero config keeps the keyboard-only session the shutdown tests pin.
	Voice voice.Config
	// WHY: a directory of models already on disk (MODELS_DIR); empty takes the data directory.
	ModelDir string

	// WHY: the language pair, locked in as configuration (Key Decisions, 2026-12-18); empty
	// takes the MVP pair — M9's language pack will feed it from data.
	MotherTongue   string
	TargetLanguage string

	// WHY: the difficulty knob (live run 8, user), configuration like the pair (LEVEL, the
	// -level flag): the CEFR level the practice is fixed at and the sentence word cap the
	// capability model derives from — empty/zero takes the stored level (A1 on the first run).
	// They ride the profile the store seeds; M6's database will carry the assessed values.
	Level            string
	MaxSentenceWords int
}

func Run(cfg Config, progOpts ...tea.ProgramOption) error {
	// WHY: a non-positive deadline wraps every request in an already-expired context, so every
	// LLM call fails with no way to succeed — the wiring rejects it before a program, a conductor
	// or a request starts.
	if cfg.Timeout <= 0 {
		return fmt.Errorf("the LLM timeout must be positive, got %s", cfg.Timeout)
	}

	// WHY: the language pair defaults to the MVP pair (Key Decisions, 2026-12-18): the prompts
	// anchor it and the STT gates on it, so an empty config must never produce holes.
	motherTongue, targetLanguage := cfg.MotherTongue, cfg.TargetLanguage
	if motherTongue == "" {
		motherTongue = "English"
	}
	if targetLanguage == "" {
		targetLanguage = "German"
	}
	// WHY: the composition root translates the display names into the ISO 639-1 codes the
	// engines take (whisper's language table knows "de", not "German"); M9's language pack will
	// carry both as data and retire this map. A name without a code fails the run visibly.
	motherName, motherCode, err := resolveLanguage(motherTongue)
	if err != nil {
		return fmt.Errorf("run: the mother tongue %q is not a known language: %w", motherTongue, err)
	}
	targetName, targetCode, err := resolveLanguage(targetLanguage)
	if err != nil {
		return fmt.Errorf("run: the target language %q is not a known language: %w", targetLanguage, err)
	}
	motherTongue, targetLanguage = motherName, targetName

	// WHY: the speaker voices both languages of the pair — the guidance in the mother tongue, the
	// practice sentence in the target — so a configured voice map missing one of the codes is a
	// run that would fail at its first spoken turn; it fails here instead, visibly, naming the
	// language and the variable that configures the voice. An empty map is the keyboard-only
	// session and skips the gate.
	if len(cfg.Voice.TTSVoices) > 0 {
		if err := voicesForPair(cfg.Voice.TTSVoices, motherTongue, motherCode, targetLanguage, targetCode); err != nil {
			return err
		}
	}

	// WHY: before the database, a program or a model: a run that would stay silent against the
	// configured expectation ends here, and the remedy names the variables.
	if err := cfg.Voice.Validate(); err != nil {
		if errors.Is(err, voice.ErrNoVoices) {
			return fmt.Errorf("run: %w: set TTS_VOICE_<CODE> for the pair, or VOICE_MODE=silent", err)
		}
		return fmt.Errorf("run: %w", err)
	}

	// WHY: the difficulty knob's level is a CEFR code (F6: A1–C2); an unknown one fails the run
	// visibly — before a program, a conductor or a request starts — rather than ride the seeded
	// profile into the prompt as garbage. Case-insensitive: -level b1 is b1. Empty takes the
	// A1 default (the capability model's).
	level := strings.ToUpper(strings.TrimSpace(cfg.Level))
	if level != "" && !cefrLevels[level] {
		return fmt.Errorf("run: %q is not a CEFR level (A1-C2)", cfg.Level)
	}

	// WHY: the learner-tuned prompt is read and validated before a program starts — a missing file
	// or an unknown placeholder must end the run here, visibly, not surface as a confused first
	// answer once the conversation is under way.
	scenarioPrompt, err := loadScenarioPrompt(cfg.ScenarioPromptFile)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())

	// WHY: the store opens before the engines — a bad DB path must fail the run before a program, a
	// conductor or an engine starts. The seed carries the configured difficulty knobs; the store
	// seeds a new profile with them and resumes a stored one. The defer closes the file when Run
	// returns: the shutdown choreography has by then waited for the conductor — the store's only
	// user — so no query is in flight, and the defer also covers the early-failure paths.
	dbPath, err := resolveDBPath(cfg.DBPath)
	if err != nil {
		cancel()
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		cancel()
		return fmt.Errorf("run: create the data directory: %w", err)
	}
	store, err := sqlite.New(dbPath, learner.Profile{Level: level, MaxSentenceWords: cfg.MaxSentenceWords}, targetCode)
	if err != nil {
		cancel()
		return err
	}
	defer func() { _ = store.Close() }()

	// WHY: beside the database and per target language, so switching pairs never overwrites the
	// other language's list. A file that cannot be created fails the run here, like a bad DB path.
	vocabulary, err := vocabularyfile.New(vocabFilePath(dbPath, targetCode))
	if err != nil {
		cancel()
		return fmt.Errorf("run: %w", err)
	}

	modelDir, err := resolveModelDir(cfg.ModelDir)
	if err != nil {
		cancel()
		return err
	}
	// WHY: a download is hundreds of megabytes, and a silent wait is indistinguishable from a hang
	// (live run 9), so the terminal names the file before the wait begins. From the first paint on
	// the terminal belongs to the user interface and the notice would tear the screen.
	var painted atomic.Bool
	modelCatalog := models.New(modelDir, func(m catalog.Model) {
		if !painted.Load() {
			fmt.Fprintf(os.Stderr, "talk-to-learn: downloading %s (%.1f MB) to %s — once, on first use\n",
				m.Name, float64(m.Size)/(1000*1000), modelDir)
		}
	})

	// WHY: the voice is built before the program starts: a missing recorder, binary or model must
	// fail the run visibly instead of flashing a UI that cannot listen.
	voiceCfg := cfg.Voice
	voiceCfg.PiperBinary = expandTilde(voiceCfg.PiperBinary)
	voiceCfg.PlayerBinary = expandTilde(voiceCfg.PlayerBinary)
	voiceCfg.Models = modelCatalog
	voiceCfg.MotherTongueCode, voiceCfg.TargetLanguageCode = motherCode, targetCode
	voiceCfg.Clock = realClock{}
	audio, err := voice.New(ctx, voiceCfg)
	if err != nil {
		cancel()
		return err
	}

	inputs := session.NewQueue()
	shell := tui.NewShell(ctx, cfg.InitialWidth, inputs, cancel)
	model := tui.NewModel(shell)
	// WHY: the engine config is composition-root state — the conductor never sees which LLM or
	// speech engines the run uses — so the wiring injects it into the view once, before the first
	// paint. The mic is not here: the shell owns that runtime state (the toggle installed below).
	model.SetConfig(tui.Config{
		LLMProvider:    cfg.LLMProviderName,
		TTSProvider:    cfg.Voice.TTSProvider,
		LLMBase:        cfg.BaseURL,
		LLMModel:       cfg.Model,
		LLMEffort:      cfg.ReasoningEffort,
		STTModel:       cfg.Voice.WhisperModel,
		VADModel:       cfg.Voice.SileroModel,
		TTSVoices:      cfg.Voice.TTSVoices,
		MotherTongue:   motherTongue,
		TargetLanguage: targetLanguage,
		PromptFile:     cfg.ScenarioPromptFile,
	})
	program := tea.NewProgram(model, progOpts...)
	screen := tui.NewProgramListener(program)

	// WHY: a key without a counterpart stays inert: the toggles are installed only for what the
	// voice can do, and the status bar shows the rest as missing.
	if audio.CanListen() {
		shell.SetMuteToggle(audio.ToggleMute)
	}
	if audio.CanSpeak() {
		shell.SetVoiceModeToggle(audio.CycleMode, audio.Mode())
	}
	painted.Store(true)
	// WHY: a failure of the microphone is published like any other event, so it is visible in the
	// UI instead of on the terminal behind it.
	listenDone := make(chan struct{})
	go func() {
		defer close(listenDone)
		audio.Listen(ctx, inputs, func(format string, args ...any) {
			screen.Publish(events.Event{
				Kind:  events.KindFailure,
				Stage: events.StageListen,
				Text:  fmt.Sprintf(format, args...),
			})
		})
	}()

	llmProtocol := cfg.LLMProtocol
	if llmProtocol == "" {
		llmProtocol = llmtutor.ProtocolOpenAICompatible
	}

	sess := session.New(session.Deps{
		User:   cfg.User,
		Inputs: inputs,
		LLM: llmtutor.New(llmtutor.Config{
			Protocol:        llmProtocol,
			Timeout:         cfg.Timeout,
			BaseURL:         cfg.BaseURL,
			Model:           cfg.Model,
			APIKey:          cfg.APIKey,
			ReasoningEffort: cfg.ReasoningEffort,
			MotherTongue:    motherTongue,
			TargetLanguage:  targetLanguage,
			// WHY: the wire's bilingual text fields are keyed by these ISO codes — the schema and
			// the decoder must agree on them, and the composition root owns the display-name→code
			// translation (languageCodes below).
			MotherTongueCode:   motherCode,
			TargetLanguageCode: targetCode,
			ScenarioPrompt:     scenarioPrompt,
		}),
		Voice:    audio,
		Speaker:  audio.OnDemand(),
		Store:    store,
		Clock:    realClock{},
		Listener: listeners{screen, vocabulary},
		// WHY: the conductor tags the spoken texts — the practice sentence the target language,
		// the guidance the mother tongue — and the voice picks the speaker for the tag.
		Languages: session.Languages{
			MotherTongueCode:   motherCode,
			TargetLanguageCode: targetCode,
		},
	})

	// WHY: the model never emits tea.Quit, so the conductor owns the program's termination: when
	// the run ends (quit key, ctrl+c or an input error) it asks the program to quit, then hands
	// its result to the ONE receiver below. Two receivers for one value is the C2 judge's P0 —
	// the loser blocked forever and the binary never exited. The channel is buffered so the send
	// can never block the conductor, whoever ends up receiving.
	runDone := make(chan error, 1)
	go func() {
		err := sess.Run(ctx)
		program.Quit()
		runDone <- err
	}()

	_, progErr := program.Run()

	// WHY: the shutdown choreography, the same order on every path: cancel frees a conductor
	// blocked on input or the LLM, the guard stops events crossing into the dead UI, the receive
	// proves the conductor is gone before the queue closes — closing earlier would drop the queue
	// of a still-running conductor. The listening ends before the engines close: the pipeline
	// has one caller, the listening goroutine, and closing an engine inside a
	// Transcribe is the use-after-Close the silero cycle pinned against. The recorder is already
	// dead — its context died with the run.
	cancel()
	screen.Close()
	runErr := <-runDone
	<-listenDone
	if err := audio.Close(); err != nil && runErr == nil && progErr == nil {
		progErr = fmt.Errorf("run: close the voice engines: %w", err)
	}
	inputs.Close()
	if progErr != nil {
		// WHY: defensive no-op — the program is already dead on this path, and the clean path
		// needs nothing here because the conductor quit it before program.Run returned.
		program.Quit()
	}

	switch {
	case progErr != nil:
		return progErr
	case runErr != nil && !errors.Is(runErr, context.Canceled):
		return runErr
	}
	return nil
}

// WHY: the session publishes to one listener; that a screen and a file both follow the stream is
// wiring. In order and synchronous, like the stream itself.
type listeners []events.Listener

func (ls listeners) Publish(e events.Event) {
	for _, l := range ls {
		l.Publish(e)
	}
}

func vocabFilePath(dbPath, targetCode string) string {
	return filepath.Join(filepath.Dir(dbPath), "vocabulary-"+targetCode+".md")
}

// WHY: the CEFR level set (F6: A1-C2) — the knob's validation domain; the capability model's
// default (A1) and M9's packs stay inside it.
var cefrLevels = map[string]bool{
	"A1": true, "A2": true, "B1": true, "B2": true, "C1": true, "C2": true,
}

// WHY: the conductor must not read the system clock itself (design.md), so the real clock is
// injected at the composition root — and this package IS the composition root now.
type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

// WHY: the app's own XDG data directory — the same convention the ears use. The models and the
// database live beside each other under it; the override (a configured dir / path) always wins.
func dataDir() (string, error) {
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "talk-to-learn"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("run: find the data directory: %w", err)
	}
	return filepath.Join(home, ".local", "share", "talk-to-learn"), nil
}

func resolveModelDir(dir string) (string, error) {
	if dir != "" {
		return expandTilde(dir), nil
	}
	base, err := dataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "models"), nil
}

// WHY: a leading ~ is the shell's shorthand for the home directory, but a .env value or a quoted
// flag never passes through a shell, so the app expands it where it consumes a path — MODELS_DIR
// and friends mean the home directory, not a folder literally named "~". Only a bare ~ or a ~/
// prefix is expanded; ~user and a mid-string tilde are left alone, and a home directory that
// cannot be found leaves the value untouched rather than guessing.
func expandTilde(path string) string {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	if path == "~" {
		return home
	}
	return filepath.Join(home, path[2:])
}

// WHY: the learner tunes the tutor prompt through a file (TUTOR_PROMPT_FILE), so it is read at
// startup — ~ expanded, the file read, the placeholders validated — and a missing file or a typo'd
// placeholder fails the run visibly before a program starts, not as a confusing first answer. An
// empty path is the built-in prompt, read nowhere and validated by no one.
func loadScenarioPrompt(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	raw, err := os.ReadFile(expandTilde(path))
	if err != nil {
		return "", fmt.Errorf("run: read the tutor prompt %s: %w", path, err)
	}
	if err := llmtutor.ValidateScenarioPrompt(string(raw)); err != nil {
		return "", fmt.Errorf("run: the tutor prompt %s: %w", path, err)
	}
	return string(raw), nil
}

// WHY: the database file of the config, or the app's own data directory — the store lives beside the
// models. The wiring creates the directory, so a first run needs no setup.
func resolveDBPath(dbPath string) (string, error) {
	if dbPath != "" {
		return expandTilde(dbPath), nil
	}
	base, err := dataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "talk-to-learn.db"), nil
}

// WHY: the composition root's translation of display names into the ISO 639-1 codes the engines
// take; M9's language pack will carry both as data and retire this map. A configured pair
// outside the map fails the run visibly rather than guessing.
var languageCodes = map[string]string{
	"English": "en",
	"German":  "de",
	"French":  "fr",
	"Spanish": "es",
	"Italian": "it",
	"Turkish": "tr",
}

// WHY: the languages a pair may name, sorted as "Name (code)" pairs — the resolver's error lists
// them so a typo in MOTHER_TONGUE or TARGET_LANGUAGE teaches both spellings instead of just
// failing.
func knownLanguages() string {
	names := make([]string, 0, len(languageCodes))
	for name := range languageCodes {
		names = append(names, name)
	}
	sort.Strings(names)
	pairs := make([]string, 0, len(names))
	for _, name := range names {
		pairs = append(pairs, name+" ("+languageCodes[name]+")")
	}
	return strings.Join(pairs, ", ")
}

// WHY: the pair is configuration and both spellings are welcome: a display name ("German") or an
// ISO code ("de", case-insensitive — the engines' own language the learner prefers). Either way
// the run speaks in display names (the prompts anchor them, the panel renders them) and the
// engines take codes; a value that is neither fails with the known pairs listed.
func resolveLanguage(value string) (name, code string, err error) {
	if code, ok := languageCodes[value]; ok {
		return value, code, nil
	}
	code = strings.ToLower(value)
	if name, ok := languageNameFor(code); ok {
		return name, code, nil
	}
	return "", "", fmt.Errorf("known languages: %s", knownLanguages())
}

// WHY: the display name for an ISO code — the reverse of languageCodes, which is one-to-one
// today (one name per code), so the lookup is deterministic.
func languageNameFor(code string) (string, bool) {
	for name, c := range languageCodes {
		if c == code {
			return name, true
		}
	}
	return "", false
}

// WHY: the speaker voices both languages of the pair — the guidance in the mother tongue, the
// practice sentence in the target — so each code needs a voice; the error names the language, its
// code and the variable that configures the voice, because the pair is configuration and the
// voices follow it.
func voicesForPair(voices map[string]string, motherTongue, motherCode, targetLanguage, targetCode string) error {
	for _, lang := range []struct{ name, code string }{
		{motherTongue, motherCode},
		{targetLanguage, targetCode},
	} {
		if _, ok := voices[lang.code]; !ok {
			return fmt.Errorf("run: the speaker has no voice for %s (%s): set TTS_VOICE_%s", lang.name, lang.code, strings.ToUpper(lang.code))
		}
	}
	return nil
}
