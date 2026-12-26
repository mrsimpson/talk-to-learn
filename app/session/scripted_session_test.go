package session_test

// WHY: an external test package on purpose — the tests use only the public API of the block,
// which is the discipline the contracts (if-ui, if-llm, if-store, if-voice) want. Events are
// asserted through their JSON encoding, not through Go field names: the encoding is the
// language-neutral contract of if-ui.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/conversation"
	"github.com/mrsimpson/talk-to-learn/app/learner"
	"github.com/mrsimpson/talk-to-learn/app/session"
	"github.com/mrsimpson/talk-to-learn/app/voice"
)

// WHY: decoding with unknown fields disallowed pins the wire vocabulary — an event or vector
// field outside kind, text, mode, stage, duration_ms, reason, practice, translation, level,
// max_sentence_words, known_words, words, cue, revealed, new, answers_right, answers_counted,
// answers_needed, pinned, moved fails the test.
type wireEvent struct {
	Kind             string   `json:"kind"`
	Text             string   `json:"text,omitempty"`
	Mode             string   `json:"mode,omitempty"`
	Stage            string   `json:"stage,omitempty"`
	DurationMS       int64    `json:"duration_ms,omitempty"`
	Reason           string   `json:"reason,omitempty"`
	Practice         bool     `json:"practice,omitempty"`
	Translation      string   `json:"translation,omitempty"`
	Level            string   `json:"level,omitempty"`
	MaxSentenceWords int      `json:"max_sentence_words,omitempty"`
	KnownWords       int      `json:"known_words,omitempty"`
	Words            []string `json:"words,omitempty"`
	Cue              bool     `json:"cue,omitempty"`
	Revealed         bool     `json:"revealed,omitempty"`
	New              []string `json:"new,omitempty"`
	AnswersRight     int      `json:"answers_right,omitempty"`
	AnswersCounted   int      `json:"answers_counted,omitempty"`
	AnswersNeeded    int      `json:"answers_needed,omitempty"`
	Pinned           bool     `json:"pinned,omitempty"`
	Moved            bool     `json:"moved,omitempty"`
}

type scriptedInput struct {
	Kind    string `json:"kind"`
	Text    string `json:"text"`
	Command string `json:"command"`
}

type scriptedVector struct {
	Description string `json:"description"`
	User        string `json:"user"`
	// WHY: what the store already holds and what the run configures; both empty is a new
	// learner with no configuration.
	Stored     learner.Rung      `json:"stored"`
	Configured learner.Rung      `json:"configured"`
	Log        []learner.Attempt `json:"log"`
	Known      []string          `json:"known"`
	Script     struct {
		Inputs []struct {
			AdvanceMS int64         `json:"advance_ms"`
			Input     scriptedInput `json:"input"`
		} `json:"inputs"`
		SpeakMS int64 `json:"speak_ms"`
		LLM     []struct {
			AdvanceMS         int64           `json:"advance_ms"`
			Error             string          `json:"error"`
			ArrivesDuringCall []scriptedInput `json:"arrives_during_call"`
			Answer            *struct {
				Verdict string `json:"verdict"`
				Target  string `json:"target"`
				// WHY: the mother-tongue side of the full translation — the gloss the interface
				// shows beside the practice sentence. A step without it pins the no-translation
				// path (the gloss travels with the practice line only when the answer carries it).
				TargetMT  string `json:"target_mt"`
				Feedback  string `json:"feedback"`
				Scenario  string `json:"scenario"`
				Utterance string `json:"utterance"`
				Category  string `json:"category"`
			} `json:"answer"`
		} `json:"llm"`
	} `json:"script"`
	Expected struct {
		Events        []wireEvent `json:"events"`
		PortCalls     []string    `json:"port_calls"`
		Spoken        []string    `json:"spoken"`
		LLMRequests   []string    `json:"llm_requests"`
		StoreCalls    int         `json:"store_calls"`
		FinalMode     string      `json:"final_mode"`
		FinalExpected string      `json:"final_expected"`
		// WHY: the records saved, without their run — one run shares one, checked apart.
		Attempts []learner.Attempt `json:"attempts"`
		// WHY: per request, the hidden sentence it named; only the vectors that cue pin it.
		Recalled []string `json:"recalled"`
		// WHY: per request, the focus it carried; only the vectors about the focus pin it.
		Focused []string `json:"focused"`
	} `json:"expected"`
}

func loadVector(t *testing.T, name string) scriptedVector {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("read test vector: %v", err)
	}
	var v scriptedVector
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("decode test vector %s: %v", name, err)
	}
	if len(v.Expected.Events) == 0 {
		t.Fatal("test vector expects no events")
	}
	if v.Expected.FinalMode == "" {
		t.Fatal("test vector pins no final_mode: every scenario states where the machine ends")
	}
	return v
}

func toInput(t *testing.T, e scriptedInput) session.Input {
	t.Helper()
	switch e.Kind {
	case "turn-end":
		return session.Input{Kind: session.InputTurnEnd, Text: e.Text}
	case "command":
		// WHY: converted as is — vectors also send names the session does not know, and the
		// session must reject them visibly.
		return session.Input{Kind: session.InputCommand, Command: session.Command(e.Command)}
	}
	t.Fatalf("test vector: unknown input kind %q", e.Kind)
	return session.Input{}
}

type callLog struct{ calls []string }

func (l *callLog) add(call string) { l.calls = append(l.calls, call) }

// WHY: only the fakes advance the clock, so every measured duration is deterministic.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time   { return c.now }
func (c *fakeClock) advance(ms int64) { c.now = c.now.Add(time.Duration(ms) * time.Millisecond) }
func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)}
}

// WHY: queued inputs go first because they arrived while the conductor was busy — earlier; the
// fake reproduces arrival order deterministically, and an exhausted script is io.EOF.
type fakeSource struct {
	log    *callLog
	clock  *fakeClock
	script []inputStep
	queue  []session.Input
}

type inputStep struct {
	advanceMS int64
	input     session.Input
}

func (s *fakeSource) Next(ctx context.Context) (session.Input, error) {
	s.log.add("input.next")
	if err := ctx.Err(); err != nil {
		return session.Input{}, err
	}
	if len(s.queue) > 0 {
		in := s.queue[0]
		s.queue = s.queue[1:]
		return in, nil
	}
	if len(s.script) == 0 {
		return session.Input{}, io.EOF
	}
	step := s.script[0]
	s.script = s.script[1:]
	s.clock.advance(step.advanceMS)
	return step.input, nil
}

type fakeVoice struct {
	t       *testing.T
	log     *callLog
	clock   *fakeClock
	speakMS int64
	spoken  []string
	// WHY: the language every Speak carried — the conductor's tag (practice → target language,
	// guidance → mother tongue), recorded beside the text.
	languages []string
	// WHY: the layer every Speak carried (feedback, scenario, practice) — the conductor's tag
	// from the machine's effect, which the voice modes act on to decide what reaches the air.
	contents []string
}

func (v *fakeVoice) Speak(ctx context.Context, cmd voice.SpeakCommand) error {
	v.log.add("voice.speak")
	// WHY: the conductor has no filter on empty text — a filter would hide a machine
	// regression, this fake reports it.
	if cmd.Text == "" {
		v.t.Errorf("the voice was told to speak empty text")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	v.spoken = append(v.spoken, cmd.Text)
	v.languages = append(v.languages, cmd.Language)
	v.contents = append(v.contents, cmd.Content)
	v.clock.advance(v.speakMS)
	return nil
}

type fakeLLMStep struct {
	advanceMS int64
	err       error
	arrivals  []session.Input
	answer    session.LLMAnswer
}

type fakeLLM struct {
	t        *testing.T
	log      *callLog
	clock    *fakeClock
	source   *fakeSource
	script   []fakeLLMStep
	requests []string
	// WHY: the difficulty each request carried, recorded for the conductor-wiring tests — the
	// vectors pin the request transcripts, not the difficulty.
	difficulties []session.Difficulty
	// WHY: the rejected target each request carried — the adaptation loop's regeneration hint.
	// Recorded so the regeneration tests can pin that the second attempt carries the sentence the
	// difficulty check rejected.
	rejected []string
	// WHY: the hidden sentence each request said the learner was asked from memory.
	recalled []string
	focused  []string
}

func (l *fakeLLM) Complete(ctx context.Context, req session.LLMRequest) (session.LLMAnswer, error) {
	l.log.add("llm.complete")
	// WHY: a judge request is recorded distinctly so a vector pins that the conductor judged the
	// repeat against the right target; a normal turn stays the bare transcript, so existing vectors
	// are untouched.
	if req.Target != "" {
		l.requests = append(l.requests, req.Transcript+" (judge of "+req.Target+")")
	} else {
		l.requests = append(l.requests, req.Transcript)
	}
	l.difficulties = append(l.difficulties, req.Difficulty)
	l.rejected = append(l.rejected, req.RejectedTarget)
	l.recalled = append(l.recalled, req.Recall)
	l.focused = append(l.focused, req.Focus)
	if len(l.script) == 0 {
		l.t.Errorf("unscripted LLM request for %q", req.Transcript)
		return session.LLMAnswer{}, errors.New("unscripted request")
	}
	step := l.script[0]
	l.script = l.script[1:]
	l.clock.advance(step.advanceMS)
	l.source.queue = append(l.source.queue, step.arrivals...)
	if step.err != nil {
		return session.LLMAnswer{}, step.err
	}
	return step.answer, nil
}

// WHY: the conductor loads the profile once per Run (M4 conductor wiring); saving evidence stays
// deferred debt until the adaptation loop's evidence effect lands.
type fakeStore struct {
	log     *callLog
	stored  learner.Rung
	history []learner.Attempt
	known   []string
	saved   []learner.Attempt
}

func (s *fakeStore) LoadProfile(ctx context.Context, user string) (learner.Profile, error) {
	s.log.add("store.load-profile")
	p := learner.NewProfile()
	p.KnownVocabulary = append(p.KnownVocabulary, s.known...)
	p.Level, p.MaxSentenceWords = s.stored.Level, s.stored.MaxSentenceWords
	return p, nil
}

func (s *fakeStore) LoadAttempts(ctx context.Context, user string) ([]learner.Attempt, error) {
	s.log.add("store.load-attempts")
	return s.history, nil
}

func (s *fakeStore) SaveAttempt(ctx context.Context, user string, a learner.Attempt) error {
	s.log.add("store.save-attempt")
	s.saved = append(s.saved, a)
	return nil
}

func (s *fakeStore) SaveEvidence(ctx context.Context, user string, evidence []learner.Evidence) error {
	s.log.add("store.save-evidence")
	return nil
}

type recordingListener struct{ events []session.Event }

func (r *recordingListener) Publish(e session.Event) { r.events = append(r.events, e) }

type outcome struct {
	events []wireEvent
	log    *callLog
	voice  *fakeVoice
	llm    *fakeLLM
	state  conversation.State
	runErr error
	saved  []learner.Attempt
}

// WHY: the watchdog only turns a hang into a test failure — Run itself is synchronous and
// deterministic.
func runScripted(t *testing.T, v scriptedVector) outcome {
	t.Helper()
	log := &callLog{}
	clock := newFakeClock()

	src := &fakeSource{log: log, clock: clock}
	for _, s := range v.Script.Inputs {
		src.script = append(src.script, inputStep{advanceMS: s.AdvanceMS, input: toInput(t, s.Input)})
	}
	fv := &fakeVoice{t: t, log: log, clock: clock, speakMS: v.Script.SpeakMS}
	fl := &fakeLLM{t: t, log: log, clock: clock, source: src}
	for _, s := range v.Script.LLM {
		step := fakeLLMStep{advanceMS: s.AdvanceMS}
		for _, a := range s.ArrivesDuringCall {
			step.arrivals = append(step.arrivals, toInput(t, a))
		}
		switch {
		case s.Error != "":
			step.err = errors.New(s.Error)
		case s.Answer != nil:
			// WHY: the vector carries the flat content the machine consumes — the practice
			// sentence and the mother-tongue guidance — and the harness places it where the
			// conductor's projection reads it back: the target side of the full translation and
			// the mother-tongue side of feedback and scenario. The bilingual target side is the
			// adapter's concern, pinned in the openai package, not here.
			step.answer = session.LLMAnswer{
				Verdict:       s.Answer.Verdict,
				Utterance:     s.Answer.Utterance,
				ErrorCategory: s.Answer.Category,
				Guidance: session.Guidance{
					Feedback: session.BilingualText{MotherTongue: s.Answer.Feedback},
					Scenario: session.BilingualText{MotherTongue: s.Answer.Scenario},
				},
				Translation: session.Translation{
					Full: session.BilingualText{Target: s.Answer.Target, MotherTongue: s.Answer.TargetMT},
				},
			}
		default:
			t.Fatal("test vector: an LLM step needs an error or an answer")
		}
		fl.script = append(fl.script, step)
	}
	listener := &recordingListener{}

	store := &fakeStore{log: log, stored: v.Stored, history: v.Log, known: v.Known}

	s := session.New(session.Deps{
		Configured: v.Configured,
		User:       v.User,
		Inputs:     src,
		Voice:      fv,
		LLM:        fl,
		Store:      store,
		Clock:      clock,
		Listener:   listener,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	runErr := awaitRun(t, startRun(s, ctx))

	return outcome{
		events: encodeEvents(t, listener.events),
		log:    log,
		voice:  fv,
		llm:    fl,
		state:  s.State(),
		runErr: runErr,
		saved:  store.saved,
	}
}

// WHY: on its own goroutine, so a test can watch the session hang instead of hanging with it.
func startRun(s *session.Session, ctx context.Context) <-chan error {
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	return done
}

func awaitRun(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not terminate: the session hangs")
		return nil
	}
}

func encodeEvents(t *testing.T, events []session.Event) []wireEvent {
	t.Helper()
	wire := make([]wireEvent, 0, len(events))
	for _, e := range events {
		raw, err := json.Marshal(e)
		if err != nil {
			t.Fatalf("event %+v is not JSON-encodable: %v", e, err)
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		var w wireEvent
		if err := dec.Decode(&w); err != nil {
			t.Fatalf("event %s is outside the if-ui vocabulary: %v", raw, err)
		}
		wire = append(wire, w)
	}
	return wire
}

// WHY: an absent list equals an empty one — "nothing was spoken" is the same fact whether the
// fake kept nil or the vector wrote [].
func sameStrings(got, want []string) bool {
	if len(got) == 0 && len(want) == 0 {
		return true
	}
	return reflect.DeepEqual(got, want)
}

func assertOutcome(t *testing.T, v scriptedVector, got outcome) {
	t.Helper()
	if got.runErr != nil {
		t.Errorf("Run = %v, want nil: the script ends cleanly", got.runErr)
	}
	if string(got.state.Mode) != v.Expected.FinalMode || got.state.Expected != v.Expected.FinalExpected {
		t.Errorf("final state = %+v, want mode %q with expected %q", got.state, v.Expected.FinalMode, v.Expected.FinalExpected)
	}
	if !reflect.DeepEqual(got.events, v.Expected.Events) {
		t.Errorf("events:\n got  %+v\n want %+v", got.events, v.Expected.Events)
	}
	if !reflect.DeepEqual(got.log.calls, v.Expected.PortCalls) {
		t.Errorf("port calls:\n got  %v\n want %v", got.log.calls, v.Expected.PortCalls)
	}
	if !sameStrings(got.voice.spoken, v.Expected.Spoken) {
		t.Errorf("spoken (verbatim, in order):\n got  %q\n want %q", got.voice.spoken, v.Expected.Spoken)
	}
	if !sameStrings(got.llm.requests, v.Expected.LLMRequests) {
		t.Errorf("LLM requests:\n got  %q\n want %q", got.llm.requests, v.Expected.LLMRequests)
	}
	storeCalls := 0
	for _, c := range got.log.calls {
		if len(c) > 6 && c[:6] == "store." {
			storeCalls++
		}
	}
	if storeCalls != v.Expected.StoreCalls {
		t.Errorf("store calls = %d, want %d: the conductor loads the profile once per Run", storeCalls, v.Expected.StoreCalls)
	}
	if v.Expected.Recalled != nil && !sameStrings(got.llm.recalled, v.Expected.Recalled) {
		t.Errorf("recalled sentences:\n got  %q\n want %q", got.llm.recalled, v.Expected.Recalled)
	}
	if v.Expected.Focused != nil && !sameStrings(got.llm.focused, v.Expected.Focused) {
		t.Errorf("focus per request:\n got  %q\n want %q", got.llm.focused, v.Expected.Focused)
	}
	var saved []learner.Attempt
	for _, a := range got.saved {
		if a.Run == "" || a.Run != got.saved[0].Run {
			t.Errorf("attempt run = %q, want one non-empty run for the whole session", a.Run)
		}
		a.Run = ""
		saved = append(saved, a)
	}
	if !reflect.DeepEqual(saved, v.Expected.Attempts) {
		t.Errorf("saved attempts:\n got  %+v\n want %+v", saved, v.Expected.Attempts)
	}
	for _, e := range got.events {
		if e.Kind == "timing" && (e.Stage == "" || e.DurationMS < 0) {
			t.Errorf("malformed timing event %+v", e)
		}
	}
}

func countKind(events []wireEvent, kind string) int {
	n := 0
	for _, e := range events {
		if e.Kind == kind {
			n++
		}
	}
	return n
}

// WHY: the judging node end to end — a near-miss repeat reaches the LLM judge (one call, against
// the target, pinned by the distinct llm_requests entry) and a correct verdict continues the
// scenario in that same call: the machine ends in listening, not stuck in judging.
func TestScriptedSessionJudgeNearMiss(t *testing.T) {
	v := loadVector(t, "scripted_judge_nearmiss.json")
	got := runScripted(t, v)
	assertOutcome(t, v, got)
}

func TestScriptedSessionRecordsAttempts(t *testing.T) {
	for _, name := range []string{
		"scripted_attempt_exact_repeat.json",
		"scripted_attempt_accepted_near_miss.json",
		"scripted_attempt_rejected_near_miss.json",
		"scripted_attempt_pinned_run.json",
		"scripted_attempt_difficulty_from_log.json",
		"scripted_cue_attempt.json",
		"scripted_cue_wrong_attempt.json",
		"scripted_cue_hint_and_reveal.json",
		"scripted_cue_new_word.json",
		"scripted_focus.json",
		"scripted_focus_pinned.json",
	} {
		t.Run(name, func(t *testing.T) {
			v := loadVector(t, name)
			assertOutcome(t, v, runScripted(t, v))
		})
	}
}

func TestScriptedSessionRunsOneTurnEndToEnd(t *testing.T) {
	v := loadVector(t, "scripted_turn_end_to_end.json")
	got := runScripted(t, v)
	assertOutcome(t, v, got)

	if len(got.llm.requests) != 1 || got.llm.requests[0] != "Ich möchte ein Brot kaufen" {
		t.Errorf("the LLM received %q, want the transcript", got.llm.requests)
	}
	stages := map[string]bool{}
	for _, e := range got.events {
		if e.Kind == "timing" {
			stages[e.Stage] = true
		}
	}
	for _, stage := range []string{"listen", "llm", "speak"} {
		if !stages[stage] {
			t.Errorf("no timing event for stage %q: no stage without measurement", stage)
		}
	}
}

// WHY: the barge-in is queued and processed after the answer — the machine owns what it means.
// The learner barges in with the self-correction; the queued transcript is pulled as the next
// input (arrival order), runs the repeat check in correcting, matches, and ends the loop by the
// fast path. Nothing is dropped: the live run's "the tutor moved on as if nothing happened"
// cannot recur when the barge-in WAS the correction.
func TestScriptedSessionProcessesTheBargeInAfterTheAnswer(t *testing.T) {
	v := loadVector(t, "scripted_barge_in_during_llm_request.json")
	got := runScripted(t, v)
	assertOutcome(t, v, got)

	if n := countKind(got.events, "dropped"); n != 0 {
		t.Errorf("dropped events = %d, want 0: a barge-in is queued and processed, never dropped", n)
	}
	if len(got.llm.requests) != 2 || got.llm.requests[1] != "Ich möchte ein Brot kaufen" {
		t.Errorf("LLM requests = %q: the barge-in must be processed as the repeat that continues the loop", got.llm.requests)
	}
}

// WHY: a command that arrives mid-request waits in the queue like any input and reaches the
// machine after the answer — the conductor special-cases nothing that arrives while it is busy.
func TestScriptedSessionKeepsACommandThatArrivedDuringTheRequest(t *testing.T) {
	v := loadVector(t, "scripted_command_during_llm_request.json")
	got := runScripted(t, v)
	assertOutcome(t, v, got)

	if n := countKind(got.events, "dropped"); n != 0 {
		t.Errorf("dropped events = %d, want 0: a command is not a barge-in", n)
	}
}

func TestScriptedSessionSurvivesLLMFailure(t *testing.T) {
	v := loadVector(t, "scripted_llm_failure.json")
	got := runScripted(t, v)
	assertOutcome(t, v, got)

	failures := 0
	for _, e := range got.events {
		if e.Kind == "failure" {
			failures++
			if e.Stage != "llm" || e.Text != "llm unavailable" {
				t.Errorf("failure event = %+v, want stage llm and the error text", e)
			}
		}
	}
	if failures != 1 {
		t.Errorf("failure events = %d, want 1", failures)
	}
	if len(got.voice.spoken) != 1 {
		t.Errorf("spoken = %q: the failed turn must not be spoken", got.voice.spoken)
	}
}

func TestScriptedSessionRepeatTargetStepsTheMachineAndSpeaksTheTarget(t *testing.T) {
	v := loadVector(t, "scripted_command_repeat_target.json")
	got := runScripted(t, v)
	assertOutcome(t, v, got)

	// WHY: the command is neither a transcript nor a request — the two transcripts are the wrong
	// sentence and the matching repeat, the two requests are the wrong verdict and the repeat's
	// reaction: the repeat check itself stays a machine decision, its effect only continues the
	// conversation.
	if n := countKind(got.events, "transcript"); n != 2 {
		t.Errorf("transcript events = %d, want 2: the wrong sentence and the matching repeat, none for the command", n)
	}
	if want := []string{"Ich bin gehen nach Hause", "Ich gehe nach Hause."}; !reflect.DeepEqual(got.llm.requests, want) {
		t.Errorf("LLM requests = %q, want %q: a command must not start a request, the matching repeat does", got.llm.requests, want)
	}
}

// WHY: a no-op is still a machine step — the conductor never diffs states, so every step
// publishes one, no-ops included.
func TestScriptedSessionRepeatTargetOutsideCorrectingPublishesStateAndSpeaksNothing(t *testing.T) {
	v := loadVector(t, "scripted_command_repeat_target_noop.json")
	got := runScripted(t, v)
	assertOutcome(t, v, got)

	if len(got.voice.spoken) != 0 {
		t.Errorf("spoken = %q, want nothing: repeat-target has no target to repeat", got.voice.spoken)
	}
}

// WHY: the replay does not step the machine — listen-again is session-level — and it replays the
// text verbatim, whitespace included.
func TestScriptedSessionListenAgainReplaysTheLastTextWithoutStepping(t *testing.T) {
	v := loadVector(t, "scripted_command_listen_again.json")
	got := runScripted(t, v)
	assertOutcome(t, v, got)

	if n := countKind(got.events, "state"); n != 2 {
		t.Errorf("state events = %d, want 2: listen-again is a session-level command, it does not step the machine", n)
	}
	lastState := -1
	replay := -1
	for i, e := range got.events {
		switch e.Kind {
		case "state":
			lastState = i
		case "tutor-text":
			replay = i
		}
	}
	if replay < lastState {
		t.Errorf("the replay's tutor-text (event %d) precedes the last state event (%d)", replay, lastState)
	}
	if len(got.voice.spoken) != 2 || got.voice.spoken[0] != got.voice.spoken[1] {
		t.Errorf("spoken = %q, want the same text twice, verbatim", got.voice.spoken)
	}
}

// WHY: "the last spoken text" is the last text that was SPOKEN, not the last reply — after a
// wrong verdict the machine speaks the reply and then the target, so listen-again replays the
// target.
func TestScriptedSessionListenAgainReplaysTheTargetAfterACorrection(t *testing.T) {
	v := loadVector(t, "scripted_command_listen_again_after_correction.json")
	got := runScripted(t, v)
	assertOutcome(t, v, got)

	if n := countKind(got.events, "state"); n != 2 {
		t.Errorf("state events = %d, want 2 (awaiting-llm, correcting): the replay must not step", n)
	}
}

// WHY: nothing was spoken, so there is nothing to replay — the learner's silence before the
// command makes a command reach the conductor without any transcript before it; the drop must be
// visible, never silent.
func TestScriptedSessionListenAgainBeforeAnythingSpokenIsDroppedVisibly(t *testing.T) {
	v := loadVector(t, "scripted_command_listen_again_nothing_spoken.json")
	got := runScripted(t, v)
	assertOutcome(t, v, got)

	if got.events[0].Kind != "dropped" {
		t.Errorf("first event = %+v, want the dropped event: the command is visible, never silent", got.events[0])
	}
	if n := countKind(got.events, "dropped"); n != 1 {
		t.Errorf("dropped events = %d, want 1", n)
	}
}

// WHY: the session rejects unknown commands itself, visibly — it never relies on the machine's
// silent no-op, so no state event is published for them.
func TestScriptedSessionRejectsAnUnknownCommandVisibly(t *testing.T) {
	v := loadVector(t, "scripted_command_unknown.json")
	got := runScripted(t, v)
	assertOutcome(t, v, got)

	dropped := 0
	for _, e := range got.events {
		if e.Kind == "dropped" {
			dropped++
			if e.Reason != "unknown-command" {
				t.Errorf("dropped event = %+v, want reason unknown-command", e)
			}
		}
	}
	if dropped != 2 {
		t.Errorf("dropped events = %d, want 2 (\"rewind\" and the empty command)", dropped)
	}
}

// WHY: the channels are test machinery that lets a test observe Run really blocking — they never
// appear in a contract.
type chanSource struct {
	feed    chan session.Input
	waiting chan struct{}
}

func newChanSource() *chanSource {
	return &chanSource{feed: make(chan session.Input), waiting: make(chan struct{}, 8)}
}

func (c *chanSource) Next(ctx context.Context) (session.Input, error) {
	select {
	case c.waiting <- struct{}{}:
	default:
	}
	select {
	case in, ok := <-c.feed:
		if !ok {
			return session.Input{}, io.EOF
		}
		return in, nil
	case <-ctx.Done():
		return session.Input{}, ctx.Err()
	}
}

func (c *chanSource) awaitWaiting(t *testing.T) {
	t.Helper()
	select {
	case <-c.waiting:
	case <-time.After(5 * time.Second):
		t.Fatal("Run never asked the source for the next input")
	}
}

func newBlockedSession(t *testing.T, src *chanSource) (*session.Session, *recordingListener) {
	t.Helper()
	log := &callLog{}
	clock := newFakeClock()
	listener := &recordingListener{}
	s := session.New(session.Deps{
		User:     "learner-1",
		Inputs:   src,
		Voice:    &fakeVoice{t: t, log: log, clock: clock},
		LLM:      &fakeLLM{t: t, log: log, clock: clock, source: &fakeSource{log: log, clock: clock}},
		Store:    &fakeStore{log: log},
		Clock:    clock,
		Listener: listener,
	})
	return s, listener
}

// WHY: the ctx error comes back as itself — errors.Is works, no wrapped surprise — and nothing
// is published and the machine is left alone.
func TestRunReturnsTheContextErrorWhenCancelledWhileWaitingForInput(t *testing.T) {
	src := newChanSource()
	s, listener := newBlockedSession(t, src)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startRun(s, ctx)

	src.awaitWaiting(t)
	cancel()
	err := awaitRun(t, done)

	if !errors.Is(err, context.Canceled) {
		t.Errorf("Run = %v, want the context error (context.Canceled)", err)
	}
	if len(listener.events) != 0 {
		t.Errorf("events = %+v, want none: nothing happened", listener.events)
	}
	if !reflect.DeepEqual(s.State(), conversation.New()) {
		t.Errorf("state = %+v, want the fresh state", s.State())
	}
}

// WHY: this is why commands and transcripts share one source — a conductor that only woke on a
// voice event would not see the key press until the learner speaks. No transcript ever arrives.
func TestRunWakesOnACommandWhileTheLearnerIsSilent(t *testing.T) {
	src := newChanSource()
	s, listener := newBlockedSession(t, src)

	done := startRun(s, context.Background())

	src.awaitWaiting(t)
	select {
	case src.feed <- session.Input{Kind: session.InputCommand, Command: session.CommandRepeatTarget}:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not take the command: a blocked conductor must wake on a command")
	}
	src.awaitWaiting(t)
	close(src.feed)
	if err := awaitRun(t, done); err != nil {
		t.Errorf("Run = %v, want nil", err)
	}

	got := encodeEvents(t, listener.events)
	want := []wireEvent{{Kind: "state", Mode: "listening"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("events:\n got  %+v\n want %+v: the command was a machine step", got, want)
	}
}
