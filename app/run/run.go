package run

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"charm.land/bubbletea/v2"
	"github.com/mrsimpson/talk-to-learn/app/coreaudio"
	"github.com/mrsimpson/talk-to-learn/app/learner"
	"github.com/mrsimpson/talk-to-learn/app/llmtutor"
	"github.com/mrsimpson/talk-to-learn/app/mic"
	"github.com/mrsimpson/talk-to-learn/app/models"
	"github.com/mrsimpson/talk-to-learn/app/session"
	"github.com/mrsimpson/talk-to-learn/app/silero"
	"github.com/mrsimpson/talk-to-learn/app/sqlite"
	"github.com/mrsimpson/talk-to-learn/app/tts"
	"github.com/mrsimpson/talk-to-learn/app/tui"
	"github.com/mrsimpson/talk-to-learn/app/voice"
	"github.com/mrsimpson/talk-to-learn/app/whisper"
)

type Config struct {
	User    string
	BaseURL string
	Model   string
	APIKey  string
	// WHY: the factory's provider name for the LLM (the resolved engine plan's adapter); empty
	// takes "openai", the OpenAI-compatible client the tests and the zero config have always used.
	LLMProvider string
	// WHY: the provider the user named (omlx, anthropic, ...), for display only; LLMProvider
	// carries the normalized adapter, which several user-facing names share (openai-compatible).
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

	// WHY: the voice input chain (microphone → pipeline → bridge → pump); the zero config
	// keeps the keyboard-only session the shutdown tests pin.
	Voice VoiceConfig

	// WHY: the language pair, locked in as configuration (Key Decisions, 2026-12-18); empty
	// takes the MVP pair — M9's language pack will feed it from data.
	MotherTongue   string
	TargetLanguage string

	// WHY: the difficulty knob (live run 8, user), configuration like the pair (LEVEL, the
	// -level flag): the CEFR level the practice is fixed at and the sentence word cap — either
	// one pins the difficulty; empty/zero lets the learner model move it (A1 on the first run).
	Level            string
	MaxSentenceWords int
}

// WHY: the voice chain is wired when the config says so — the input side names the catalogue
// models and the microphone does the rest, the output side names the TTS voices and piper + the
// player speak them; a test injects scripted engines and a scripted source; the zero config
// wires nothing.
type VoiceConfig struct {
	// WHY: the audio source and the engines are overridable so the composition can be driven
	// headlessly; nil means "build the real one" — the microphone for the source, whisper.cpp
	// and Silero for the engines.
	AudioIn voice.AudioIn
	VAD     voice.VAD
	STT     voice.STT

	// WHY: the catalogue names of the engines to build and the directory they live in; a name
	// missing from the catalogue, or a download that fails, ends the run visibly.
	WhisperModel string
	SileroModel  string
	ModelDir     string

	// WHY: the voice output chain — the tutor speaks the guidance in the mother tongue and the
	// practice sentence in the target. The map is language code → catalogue voice name (the
	// config travels with it: name + ".json"); empty keeps the silent voice — the keyboard-only
	// session and the tests. PiperBinary is the local engine's command (TTS_COMMAND; the escape
	// for a piper not on PATH, like MIC_COMMAND does for the recorder).
	TTSVoices   map[string]string
	PiperBinary string

	// WHY: the playback command; empty takes afplay, which exists on macOS only, so a headless run
	// on another platform needs the override.
	PlayerBinary string

	// WHY: the TTS engine the learner chose (TTS_PROVIDER) and its key (TTS_KEY, remote only);
	// empty takes "local", the piper engine.
	TTSProvider string
	TTSKey      string

	// WHY: how much of the conversation the tutor speaks aloud (VOICE_MODE: silent,
	// conversation, hands-off); empty takes silent — the text-first conversation the 's' key
	// voices on request. The modes speak through the configured voices, so a speaking mode
	// without them fails the run at startup.
	VoiceMode string
}

// WHY: any field set wires its side of the chain; the zero config is the keyboard-only session.
func (v VoiceConfig) enabled() bool {
	return v.AudioIn != nil || v.VAD != nil || v.STT != nil ||
		v.WhisperModel != "" || v.SileroModel != "" || len(v.TTSVoices) > 0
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

	// WHY: the voice mode is configuration like the pair — resolved and gated before a program
	// starts: an unknown mode fails visibly naming the known ones, and a speaking mode without
	// voices fails too, because the modes speak and a run with nothing to voice them with would
	// stay silent against the configured expectation.
	var voiceMode VoiceMode
	voiceMode, err = resolveVoiceMode(cfg.Voice.VoiceMode)
	if err != nil {
		return fmt.Errorf("run: %w", err)
	}
	if voiceMode != VoiceModeSilent && len(cfg.Voice.TTSVoices) == 0 {
		return fmt.Errorf("run: the voice mode %q speaks, but no TTS voices are configured: set TTS_VOICE_<CODE> for the pair, or VOICE_MODE=silent", voiceMode)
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

	// WHY: the learned vocabulary is written beside the database as a readable file — it left the
	// prompt (Key Decisions, 2026-12-22) — and it is scoped to the target language, so the file is
	// per language (vocabulary-de.md, vocabulary-es.md): switching pairs never overwrites the other
	// language's list. The startup write is strict: a file that cannot be created fails the run
	// here, like a bad DB path. The session's store is then wrapped so every demonstrated repeat
	// refreshes the file mid-run; the file is a derived view of the evidence log, never the other
	// way round.
	vocabPath := vocabFilePath(dbPath, targetCode)
	if err := writeVocabulary(ctx, store, vocabPath, cfg.User); err != nil {
		cancel()
		return err
	}

	// WHY: the voice chain is wired before the program starts — a missing recorder or an
	// unresolvable model must fail the run visibly instead of flashing a UI that cannot listen.
	// The engines the wiring builds are the wiring's to close; injected engines belong to the
	// caller.
	var pipeline *voice.Pipeline
	var closers []func() error
	if cfg.Voice.enabled() {
		pipeline, closers, err = buildVoicePipeline(ctx, cfg.Voice, motherCode, targetCode)
		if err != nil {
			cancel()
			return err
		}
	}

	// WHY: the voice output — the tutor's words reach the screen, not the air, by default (live
	// run 10: the conversation is text-first). The speaker (piper + player) is built only when
	// voices are configured, and it serves the explicit 's' command — the on-demand speech of the
	// last practice sentence — through the half-duplex gate. A binary that is not there fails the
	// run visibly instead of silence at the first turn.
	var speaker voice.Voice
	if len(cfg.Voice.TTSVoices) > 0 {
		// WHY: an unset provider is the local engine — the zero config and the tests.
		ttsProvider := cfg.Voice.TTSProvider
		if ttsProvider == "" {
			ttsProvider = "local"
		}
		modelDir, err := resolveModelDir(cfg.Voice.ModelDir)
		if err != nil {
			cancel()
			return err
		}
		// WHY: only the local engine is a process on this machine; a remote provider needs no
		// binary, so a missing piper must not fail a run that speaks through the network.
		var piperBin string
		if ttsProvider == "local" {
			piperBin, err = resolveBinary(cfg.Voice.PiperBinary, "piper")
			if err != nil {
				cancel()
				return err
			}
		}
		playerBin, err := resolveBinary(cfg.Voice.PlayerBinary, "afplay")
		if err != nil {
			cancel()
			return err
		}
		speaker = voice.NewSpeaker(
			tts.New(tts.Config{Provider: ttsProvider, PiperBinary: piperBin, Models: models.New(modelDir), Voices: cfg.Voice.TTSVoices, APIKey: cfg.Voice.TTSKey}),
			coreaudio.New(coreaudio.Config{Player: playerBin}),
		)
	}

	pump := tui.NewPump()
	shell := tui.NewShell(ctx, cfg.InitialWidth, pump, pumpSink{pump: pump}, cancel)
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
	})
	program := tea.NewProgram(model, progOpts...)
	listener := &programListener{program: program, done: make(chan struct{})}

	// WHY: the bridge runs on its own goroutine — the pipeline is pulled, never pushed — and
	// logs through the listener, so a dying microphone is visible in the UI instead of on the
	// terminal behind it.
	// WHY: the gate is created once per run and shared: the bridge consults it before buffering,
	// and the gated voice (the 's' on-demand speech) opens and closes it around each utterance. It
	// is created before the bridge goroutine so both see the same one.
	gate := newSpeechGate(realClock{})
	// WHY: the mic mute — shared by the bridge (drops transcripts while muted) and the 'm' key
	// (the toggle the shell flips). It is wired only when there is a microphone to mute: the
	// keyboard-only runs install no toggle, so 'm' is inert and the status bar shows no mute.
	mute := &micMute{}
	if pipeline != nil {
		shell.SetMuteToggle(mute.Toggle)
	}
	// WHY: the on-demand voice behind the 's' command — the gated speaker, wired only when voices
	// are configured; with no voices there is nothing to voice and the command drops visibly.
	// The conversation's voice is the mode voice above the same gated speaker: it applies the
	// voice mode's filter — silent drops everything, conversation drops the feedback, hands-off
	// speaks everything — and a dropped text never opens the half-duplex gate, so the microphone
	// is never locked for a word nobody hears. With no voices the silent voice stands in.
	modeState := newVoiceModeState(voiceMode)
	var voiceOut voice.Voice = silentVoice{}
	var onDemandVoice voice.Voice
	if speaker != nil {
		gated := newGatedVoice(speaker, gate)
		voiceOut = newModeVoice(gated, modeState)
		onDemandVoice = gated
		// WHY: the runtime toggle — 'v' cycles the mode through the same state the filter reads,
		// so the key and the speaker agree on what is spoken; the shell shows what the key just
		// set. It is installed only when there are voices to mode with.
		shell.SetVoiceModeToggle(func() string { return string(modeState.Cycle()) }, string(voiceMode))
	}
	var bridgeDone chan struct{}
	if pipeline != nil {
		bridgeDone = make(chan struct{})
		go func() {
			defer close(bridgeDone)
			bridge := &voiceBridge{
				pump:   pump,
				events: pipeline,
				gate:   gate,
				mute:   mute,
				logf: func(format string, args ...any) {
					listener.Publish(session.Event{
						Kind:  session.KindFailure,
						Stage: session.StageListen,
						Text:  fmt.Sprintf(format, args...),
					})
				},
			}
			bridge.run(ctx)
		}()
	}

	// WHY: an unset LLM provider is the OpenAI-compatible client — the zero config and the tests.
	llmProvider := cfg.LLMProvider
	if llmProvider == "" {
		llmProvider = "openai"
	}

	sess := session.New(session.Deps{
		User:   cfg.User,
		Inputs: pump,
		LLM: timeoutLLM{
			inner: llmtutor.New(llmtutor.Config{
				Provider:        llmProvider,
				BaseURL:         cfg.BaseURL,
				Model:           cfg.Model,
				APIKey:          cfg.APIKey,
				ReasoningEffort: cfg.ReasoningEffort,
				MotherTongue:    motherTongue,
				TargetLanguage:  targetLanguage,
				// WHY: the wire's bilingual text fields are keyed by these ISO codes — the
				// schema and the decoder must agree on them, and the composition root owns
				// the display-name→code translation (languageCodes above).
				MotherTongueCode:   motherCode,
				TargetLanguageCode: targetCode,
				ScenarioPrompt:     scenarioPrompt,
			}),
			timeout: cfg.Timeout,
		},
		// WHY: the conversation's voice carries the voice mode — what reaches the air is the
		// mode's decision, made per spoken text; the screen shows every text in every mode. The
		// on-demand voice (the gated speaker) serves the 's' command in every mode.
		Voice:   voiceOut,
		Speaker: onDemandVoice,
		// WHY: the decorated store refreshes the vocabulary file after every demonstrated repeat,
		// so the file the learner reads is current; the session still sees only the store port.
		Store:    vocabStore{Store: store, path: vocabPath, user: cfg.User},
		Clock:    realClock{},
		Listener: listener,
		// WHY: the conductor tags the spoken texts — the practice sentence the target language,
		// the guidance the mother tongue — and the voice picks the speaker for the tag.
		Languages: session.Languages{
			MotherTongueCode:   motherCode,
			TargetLanguageCode: targetCode,
		},
		// WHY: the same values that seed the store; here they pin the difficulty.
		Configured: learner.Rung{Level: level, MaxSentenceWords: cfg.MaxSentenceWords},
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
	// proves the conductor is gone before the pump closes — closing earlier would drop the queue
	// of a still-running conductor. The bridge stops before the engines close: the pipeline is
	// single-caller and its caller is the bridge's goroutine, and closing an engine inside a
	// Transcribe is the use-after-Close the silero cycle pinned against. The recorder is already
	// dead — its context died with the run.
	cancel()
	listener.close()
	runErr := <-runDone
	if bridgeDone != nil {
		<-bridgeDone
	}
	for _, fn := range closers {
		if err := fn(); err != nil && runErr == nil && progErr == nil {
			progErr = fmt.Errorf("run: close the voice engines: %w", err)
		}
	}
	pump.Close()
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

// WHY: Config is plain data, so the deadline wraps the request context instead of the config —
// the adapter stays transport-only.
type timeoutLLM struct {
	inner   session.LLM
	timeout time.Duration
}

func (t timeoutLLM) Complete(ctx context.Context, req session.LLMRequest) (session.LLMAnswer, error) {
	ctx, cancel := context.WithTimeout(ctx, t.timeout)
	defer cancel()
	return t.inner.Complete(ctx, req)
}

// WHY: commands reach the conductor through the SAME pump as typed lines — one queue, one
// puller — so the sink is a thin adapter onto the pump's Push, never a second channel.
type pumpSink struct{ pump *tui.Pump }

func (s pumpSink) Send(ctx context.Context, c session.Command) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.pump.Push(session.Input{Kind: session.InputCommand, Command: c})
	return nil
}

// WHY: Shell.Publish is an unlocked append on the UI goroutine, so the conductor's events cross
// into it through program.Send, never as direct Publish calls. The done guard drops events once
// the program is finished; bubbletea's Send is itself non-blocking after termination, but the
// guard keeps the drop explicit instead of relying on library behaviour.
type programListener struct {
	program *tea.Program
	done    chan struct{}
	once    sync.Once
}

func (l *programListener) Publish(e session.Event) {
	select {
	case <-l.done:
		return
	default:
	}
	l.program.Send(tui.EventMsg{Event: e})
}

func (l *programListener) close() {
	l.once.Do(func() { close(l.done) })
}

// WHY: the zero-config voice — no TTS voices configured (the keyboard-only session, the tests),
// Speak accepts and discards so the conductor's event flow is never blocked by playback. With
// voices configured the speaker (piper + player) takes this place.
type silentVoice struct{}

func (silentVoice) Speak(ctx context.Context, cmd voice.SpeakCommand) error { return nil }

// WHY: the CEFR level set (F6: A1-C2) — the knob's validation domain; the capability model's
// default (A1) and M9's packs stay inside it.
var cefrLevels = map[string]bool{
	"A1": true, "A2": true, "B1": true, "B2": true, "C1": true, "C2": true,
}

// WHY: the conductor must not read the system clock itself (design.md), so the real clock is
// injected at the composition root — and this package IS the composition root now.
type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

// WHY: the engines and the audio source — the composition root picks them (chapter 5: the root
// "picks the engines per engine type"): injected ones are used as they are, missing ones are
// built. The microphone comes from FindRecorder; the engine models go through the model
// manager, so an engine never loads a file nobody verified. The STT engine gets the language
// pair as ISO codes — the gate that keeps the system in the two languages it operates in.
func buildVoicePipeline(ctx context.Context, cfg VoiceConfig, motherTongueCode, targetLanguageCode string) (*voice.Pipeline, []func() error, error) {
	in := cfg.AudioIn
	if in == nil {
		rec, err := mic.FindRecorder("")
		if err != nil {
			return nil, nil, err
		}
		in = mic.New(rec)
	}
	var closers []func() error
	if cfg.STT == nil {
		if cfg.WhisperModel == "" {
			return nil, nil, errors.New("run: voice input is on but no speech-to-text model is named")
		}
		path, err := ensureModel(ctx, cfg.ModelDir, cfg.WhisperModel)
		if err != nil {
			return nil, nil, err
		}
		client, err := whisper.New(path, whisper.Config{MotherTongue: motherTongueCode, TargetLanguage: targetLanguageCode})
		if err != nil {
			return nil, nil, err
		}
		cfg.STT = client
		closers = append(closers, func() error { return client.Close() })
	}
	if cfg.VAD == nil {
		if cfg.SileroModel == "" {
			return nil, nil, errors.New("run: voice input is on but no voice-activity model is named")
		}
		path, err := ensureModel(ctx, cfg.ModelDir, cfg.SileroModel)
		if err != nil {
			return nil, nil, err
		}
		client, err := silero.New(path)
		if err != nil {
			return nil, nil, err
		}
		cfg.VAD = client
		closers = append(closers, func() error { return client.Close() })
	}
	return voice.NewPipeline(in, cfg.VAD, cfg.STT, segmenterConfig(), realClock{}), closers, nil
}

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

// WHY: the engine binaries — the override wins (the escape for a binary not on PATH), else PATH;
// a missing binary fails the run visibly instead of silence at the first turn. An override with
// a path separator is taken as the path; a bare name (the default TTS_COMMAND "piper") is looked
// up on PATH like the default, so the factory always receives a resolved binary.
func resolveBinary(override, name string) (string, error) {
	if strings.ContainsRune(override, filepath.Separator) {
		return expandTilde(override), nil
	}
	if override != "" {
		name = override
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("run: the %s binary is not on PATH: %w", name, err)
	}
	return path, nil
}

// WHY: the manager downloads on first use and verifies the pin. The download is announced because
// it is hundreds of megabytes and runs before the UI exists: a silent wait is indistinguishable
// from a hang (live run 9 — the first run without MODELS_DIR sat "unresponsive" while
// whisper-small downloaded invisibly), so the terminal names the file, its size and the directory
// before the wait begins.
func ensureModel(ctx context.Context, dir, name string) (string, error) {
	dir, err := resolveModelDir(dir)
	if err != nil {
		return "", err
	}
	m := models.New(dir)
	// WHY: presence is announced exactly when the manager will download — the same check, so the
	// notice never lies about what is about to happen.
	if model, ok := m.Get(name); ok {
		if _, err := os.Stat(filepath.Join(dir, model.File)); err != nil {
			fmt.Fprintf(os.Stderr, "talk-to-learn: downloading %s (%.1f MB) to %s — once, on first use\n",
				model.Name, float64(model.Size)/(1000*1000), dir)
		}
	}
	return m.Ensure(ctx, name)
}

// WHY: the endpointing geometry the voice block's tests pin — the thresholds and the silence
// rules the segmenter runs on; F3 varies the silence durations per level, and this is the
// canonical set until then.
func segmenterConfig() voice.SegmenterConfig {
	return voice.SegmenterConfig{
		Threshold:    0.5,
		NegThreshold: 0.35,
		EndSilence:   500 * time.Millisecond,
		TurnSilence:  1200 * time.Millisecond,
		MinSpeech:    250 * time.Millisecond,
		MaxSpeech:    25 * time.Second,
		PreRoll:      300 * time.Millisecond,
	}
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
