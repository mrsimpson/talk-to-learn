package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/conversation"
	"github.com/mrsimpson/talk-to-learn/app/learner"
	"github.com/mrsimpson/talk-to-learn/app/voice"
)

// WHY: injected — the session never reads the system clock itself, so every measured duration
// is deterministic in the tests.
type Clock interface {
	Now() time.Time
}

type Deps struct {
	User   string
	Inputs InputSource
	// WHY: the voice the conversation itself flows through — text-first by default (live run 10),
	// so in production this is silent and the tutor's words reach the screen, not the air.
	Voice voice.Voice
	// WHY: the voice the explicit "hear it" actions use — the on-demand speech of the last
	// practice sentence (the 's' command). In production this is the gated speaker; a nil Speaker
	// simply has nothing to voice on demand.
	Speaker  voice.Voice
	LLM      LLM
	Store    Store
	Clock    Clock
	Listener Listener
	// WHY: the language codes the conductor tags the spoken texts with — empty takes the
	// engine's default (the fakes and the zero-config runs).
	Languages Languages
	// WHY: the level and cap the configuration fixes; a zero field is not configured. Either one
	// pins the difficulty for the run.
	Configured learner.Rung
}

// WHY: the language pair the conductor speaks in — the practice sentence is the target language,
// the guidance the mother tongue. ISO 639-1 codes; the voice picks the speaker for them.
type Languages struct {
	MotherTongueCode   string
	TargetLanguageCode string
}

// WHY: conductor-local state beside the machine's state: the last spoken text is machine-
// produced text, kept verbatim and never edited, and listen-again is a session command that
// does not step the machine; the history is the log of what the conductor itself stepped and
// the tutor itself spoke, because the pure machine holds no conversation.
type Session struct {
	deps       Deps
	state      conversation.State
	lastSpoken string
	// WHY: the layer of the last spoken text and the gloss it carried, so listen-again replays
	// it with the same distinct rendering and the same layer it first had.
	lastSpokenContent     conversation.SpeakContent
	lastSpokenTranslation string
	// WHY: the last practice sentence — the target-language sentence to say — and its gloss. The
	// 's' command voices it on demand (live run 10: text-first by default, speech on request);
	// it is kept apart from lastSpoken because the last thing spoken may be guidance, while the
	// sentence to say is the last one marked practice.
	lastPractice            string
	lastPracticeTranslation string
	history                 []Message
	// WHY: the last scenario answer's practice sentence and its mother-tongue gloss — the machine
	// flattens the answer and never sees the translation, so the conductor keeps it to attach to
	// the practice speak (matched by sentence) and to replay with listen-again. A judge answer
	// carries no target, so it never replaces them: the target re-spoken after a rejected repeat
	// still matches the scenario answer that set it.
	answerTarget      string
	answerTranslation string
	// WHY: the mother-tongue side of the last sentence asked from memory, shown beside it once it
	// is revealed.
	cue string
	// WHY: the words of the open sentence the learner has not met, named with its cue.
	newWords []string
	// WHY: see loadConstraints: what the log said when the run started, and the counts since.
	focus    string
	progress learner.Progress
	// WHY: the capability model's state — the stored profile the evidence effect applies to, and
	// the constraints derived from it. Loaded on the first scenario request: the adaptation loop
	// checks every reply against the constraints, the LLM request carries their projection, and a
	// demonstrated repeat grows the profile in-session — so a session that never asks the LLM never
	// touches the store.
	profile       learner.Profile
	constraints   learner.Constraints
	profileLoaded bool
	// WHY: what every attempt of this run carries — chosen when the profile loads and never moved
	// within the run.
	run    string
	rung   learner.Rung
	pinned bool
}

func New(deps Deps) *Session {
	return &Session{deps: deps, state: conversation.New()}
}

func (s *Session) State() conversation.State {
	return s.state
}

func (s *Session) Run(ctx context.Context) error {
	for {
		start := s.deps.Clock.Now()
		in, err := s.deps.Inputs.Next(ctx)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			return fmt.Errorf("input: %w", err)
		}
		switch in.Kind {
		case InputTurnEnd:
			s.publish(Event{Kind: KindTranscript, Text: in.Text})
			s.publishTiming(StageListen, start)
			err = s.step(ctx, conversation.Input{Kind: conversation.KindTranscript, Text: in.Text})
		case InputCommand:
			err = s.command(ctx, in.Command)
		}
		// WHY: an input outside the contract is ignored, not an error.
		if err != nil {
			return err
		}
	}
}

func (s *Session) command(ctx context.Context, c Command) error {
	switch c {
	case CommandRepeatTarget:
		return s.step(ctx, conversation.Input{Kind: conversation.KindCommand, Command: conversation.CommandRepeatTarget})
	case CommandListenAgain:
		if s.lastSpoken == "" {
			s.publish(Event{Kind: KindDropped, Text: string(c), Reason: ReasonNothingSpoken})
			return nil
		}
		return s.speak(ctx, s.lastSpoken, s.lastSpokenContent, s.lastSpokenTranslation)
	case CommandSpeakLast:
		// WHY: with a hidden sentence the key asks for it, which the machine must know — the
		// attempt that follows is no longer from memory.
		if s.state.Cued {
			return s.step(ctx, conversation.Input{Kind: conversation.KindCommand, Command: conversation.CommandReveal})
		}
		// WHY: the explicit "hear it" — voice the last practice sentence through the Speaker (the
		// gated, on-demand voice), not the conversation Voice. With no practice sentence yet, or
		// no on-demand voice wired, there is nothing to voice, and the drop says so visibly.
		if s.lastPractice == "" || s.deps.Speaker == nil {
			s.publish(Event{Kind: KindDropped, Text: string(c), Reason: ReasonNothingSpoken})
			return nil
		}
		return s.speakLastPractice(ctx)
	default:
		s.publish(Event{Kind: KindDropped, Text: string(c), Reason: ReasonUnknownCommand})
		return nil
	}
}

// WHY: the log records what the conductor stepped and what the tutor spoke, in order: a stepped
// transcript becomes ONE user message, the executed batch's speaks become ONE assistant message
// with the spoken texts joined by a space. The history snapshot for the request is cloned BEFORE
// the transcript is appended — requestLLM nests the answer step inside this one, so the current
// utterance travels in the transcript, never duplicated into the history, and the nested batch
// appends its assistant message after the outer user message.
func (s *Session) step(ctx context.Context, in conversation.Input) error {
	state, effects := conversation.Step(s.state, in)
	s.state = state
	s.publish(Event{Kind: KindState, Mode: string(state.Mode)})
	history := cloneMessages(s.history)
	if in.Kind == conversation.KindTranscript {
		s.history = append(s.history, Message{Role: RoleUser, Content: in.Text})
	}
	var spoken []string
	for _, e := range effects {
		var err error
		switch e.Kind {
		case conversation.EffectRequestLLM:
			// WHY: the scenario request carries the difficulty constraints — the judge request
			// below carries none, because a repeat is judged against its target.
			if err := s.loadConstraints(ctx); err != nil {
				return err
			}
			req := LLMRequest{History: history, Transcript: e.Transcript, Difficulty: toDifficulty(s.constraints)}
			req.Focus = s.focus
			if state.Cued {
				req.Recall = state.Sentence
			}
			err = s.requestLLM(ctx, req)
		case conversation.EffectJudge:
			// WHY: a near-miss repeat is judged against the target the machine carries in
			// 'judging' — one call, no history (the judge compares the repeat to the target, not to
			// the scenario). The verdict comes back through the same nested answer step as any LLM
			// answer: correct ends the cycle with the reaction as the continuation, wrong re-speaks
			// the target.
			err = s.requestLLM(ctx, LLMRequest{Transcript: e.Transcript, Target: s.state.Expected})
		case conversation.EffectSpeak:
			// WHY: the practice line carries its gloss when the spoken sentence is the last
			// answer's target — the machine flattens the answer and never sees the translation,
			// so the conductor matches the sentence against the target it holds.
			translation := ""
			if e.Content == conversation.SpeakPractice && e.Text == s.answerTarget {
				translation = s.answerTranslation
			}
			err = s.speak(ctx, e.Text, e.Content, translation)
			said := e.Text
			// WHY: the history keeps what the tutor asked for, not the cue the learner saw, so
			// the model knows the sentence it judges.
			if e.Content == conversation.SpeakCue {
				said = state.Sentence
			}
			spoken = append(spoken, said)
		case conversation.EffectReveal:
			err = s.reveal(ctx, e.Text, e.Voiced)
		case conversation.EffectRecordEvidence:
			// WHY: the learner demonstrated the target — the conductor records its words as known
			// vocabulary, in-session and through the store. The machine carried the sentence as
			// plain text; interpreting it is the conductor's job.
			err = s.recordEvidence(ctx, e.Text)
		case conversation.EffectRecordAttempt:
			err = s.recordAttempt(ctx, learner.Attempt{
				Run: s.run, Outcome: e.Outcome, Support: e.Support, Category: e.Category,
				Rung: s.rung, Pinned: s.pinned,
			}, records(effects, conversation.EffectRecordEvidence))
		}
		if err != nil {
			return err
		}
	}
	if len(spoken) > 0 {
		s.history = append(s.history, Message{Role: RoleAssistant, Content: strings.Join(spoken, " ")})
	}
	return nil
}

// WHY: a revealed sentence becomes the one the speak key voices. Asked for, it is a sentence
// still to say and is voiced; after an attempt it is only shown.
func (s *Session) reveal(ctx context.Context, sentence string, voiced bool) error {
	s.lastPractice, s.lastPracticeTranslation = sentence, s.cue
	switch {
	case !voiced:
		s.publish(Event{Kind: KindTutorText, Text: sentence, Revealed: true})
	case s.deps.Speaker == nil:
		s.publish(Event{Kind: KindTutorText, Text: sentence, Practice: true, Translation: s.cue})
	default:
		return s.speakLastPractice(ctx)
	}
	return nil
}

// WHY: the snapshot goes out to the LLM port, which may keep the request alive past this step;
// a later append to the log must never rewrite what an already-sent request saw.
func cloneMessages(msgs []Message) []Message {
	clone := make([]Message, len(msgs))
	copy(clone, msgs)
	return clone
}

// WHY: the session owns the projection — the LLM adapter reads session.Difficulty, never
// learner.Constraints, so the learner package stays out of the adapter's imports. The learned
// vocabulary is not projected: it left the prompt for a file, so the adapter gets the two knobs
// the prompt still carries.
func toDifficulty(c learner.Constraints) Difficulty {
	return Difficulty{
		Level:            c.Level,
		MaxSentenceWords: c.MaxSentenceWords,
	}
}

// WHY: the profile loads once, on the first scenario request — not in Run, because a session
// that only ever sends commands never asks the LLM and must not touch the store (the
// commands-only vector pins store_calls 0 on purpose). A store failure ends the run visibly
// rather than tutoring with invented constraints.
func (s *Session) loadConstraints(ctx context.Context) error {
	if s.profileLoaded {
		return nil
	}
	profile, err := s.deps.Store.LoadProfile(ctx, s.deps.User)
	if err != nil {
		return fmt.Errorf("load profile: %w", err)
	}
	log, err := s.deps.Store.LoadAttempts(ctx, s.deps.User)
	if err != nil {
		return fmt.Errorf("load attempts: %w", err)
	}
	stored := learner.Rung{Level: profile.Level, MaxSentenceWords: profile.MaxSentenceWords}
	s.rung, s.pinned = learner.Practise(stored, s.deps.Configured, log)
	// WHY: both are taken from the log once, when the run starts, like the difficulty; only the
	// counts the learner is told follow the run's own attempts.
	s.focus = string(learner.Focus(log))
	moved := false
	if !s.pinned {
		s.progress = learner.Replay(stored, log)
		moved = learner.StepChanged(stored, log, s.rung)
	}
	s.run = s.deps.Clock.Now().UTC().Format(time.RFC3339Nano)
	// WHY: written although nothing was attempted yet — once the configuration is removed, the
	// log must show that it came after everything counted before.
	if s.pinned {
		if err := s.deps.Store.SaveAttempt(ctx, s.deps.User, learner.Attempt{Run: s.run, Rung: s.rung, Pinned: true}); err != nil {
			return fmt.Errorf("save the configured difficulty: %w", err)
		}
	}
	profile.Level, profile.MaxSentenceWords = s.rung.Level, s.rung.MaxSentenceWords
	s.profile = profile
	s.constraints = learner.Derive(profile)
	s.profileLoaded = true
	event := s.difficulty()
	event.Moved = moved
	s.publish(event)
	return nil
}

// WHY: the difficulty line is the capability model made visible — the interface shows the target
// the adaptation loop checks replies against, and shows it again when a demonstration grew the
// vocabulary, so the learner watches the adaptation happen. The fields are the derived constraints'
// own projection: the count for the status line, and the words themselves for the panel that lists
// what the learner has demonstrated. The slice is Derive's fresh copy, published as a read-only
// snapshot — the next demonstration derives a new one, so the event never sees a mutation.
func (s *Session) publishDifficulty() {
	s.publish(s.difficulty())
}

func (s *Session) difficulty() Event {
	e := Event{
		Kind:             KindDifficulty,
		Level:            s.constraints.Level,
		MaxSentenceWords: s.constraints.MaxSentenceWords,
		KnownWords:       len(s.constraints.KnownVocabulary),
		Words:            s.constraints.KnownVocabulary,
		Pinned:           s.pinned,
	}
	if !s.pinned {
		e.AnswersRight, e.AnswersCounted, e.AnswersNeeded = s.progress.Correct, s.progress.Cued, learner.EvaluationSize
	}
	return e
}

// WHY: the counts the learner is told follow every attempt. Where evidence is recorded next, its
// difficulty event carries them.
func (s *Session) recordAttempt(ctx context.Context, a learner.Attempt, evidenceFollows bool) error {
	if err := s.deps.Store.SaveAttempt(ctx, s.deps.User, a); err != nil {
		return err
	}
	before := s.progress
	s.progress = s.progress.Count(a)
	if s.progress != before && !evidenceFollows {
		s.publishDifficulty()
	}
	return nil
}

func records(effects []conversation.Effect, kind conversation.EffectKind) bool {
	for _, e := range effects {
		if e.Kind == kind {
			return true
		}
	}
	return false
}

// WHY: the adaptation loop's evidence effect — the learner demonstrated the sentence, so its
// words become known vocabulary. They are applied in-session (later requests in this run prefer
// them) and saved through the store (persisted for future runs once M6's adapter lands; the
// no-op store keeps it per-run for now). A sentence with no word content records nothing.
func (s *Session) recordEvidence(ctx context.Context, sentence string) error {
	evidence := evidenceFromSentence(sentence)
	if len(evidence) == 0 {
		return nil
	}
	s.profile = learner.Apply(s.profile, evidence)
	s.constraints = learner.Derive(s.profile)
	if err := s.deps.Store.SaveEvidence(ctx, s.deps.User, evidence); err != nil {
		return err
	}
	s.publishDifficulty()
	return nil
}

// WHY: what the learner demonstrated becomes one Evidence per word, each marked correct.
// Language-neutral for now; M9's packs carry the full per-language rule set.
func evidenceFromSentence(sentence string) []learner.Evidence {
	var evidence []learner.Evidence
	for _, word := range learner.Words(sentence) {
		evidence = append(evidence, learner.Evidence{Word: word, Correct: true})
	}
	return evidence
}

// WHY: an LLM error is answered with a malformed (empty) answer so the machine's fallback ends
// the request cycle instead of stalling it.
//
// WHY: an input that arrives while Complete or Speak runs is neither lost nor special-cased: it
// waits in the queue and the Run loop pulls it after the current answer's step — the machine owns
// what a late transcript means (a new turn in listening, the repeat check in correcting). Nothing
// can cancel Complete or Speak mid-call; true cancellation of the in-flight call is ADR 0003,
// scoped to M5.
func (s *Session) requestLLM(ctx context.Context, req LLMRequest) error {
	start := s.deps.Clock.Now()
	answer, err := s.deps.LLM.Complete(ctx, req)
	s.publishTiming(StageLLM, start)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		s.publish(Event{Kind: KindFailure, Stage: StageLLM, Text: err.Error()})
		answer = LLMAnswer{}
	} else {
		answer = s.regenerateIfOverlong(ctx, req, answer)
		// WHY: the gloss the interface shows beside the practice sentence — kept for the speaks
		// this answer's batch produces. A judge answer carries no target and never replaces the
		// scenario pair: the target re-spoken after a rejected repeat is the scenario's sentence.
		if answer.Translation.Full.Target != "" {
			s.answerTarget = answer.Translation.Full.Target
			s.answerTranslation = answer.Translation.Full.MotherTongue
		}
	}
	in := conversation.Input{
		Kind: conversation.KindLLMAnswer,
		Text: req.Transcript,
		// WHY: the conductor projects the structured answer onto the machine's flat,
		// language-blind input: the practice sentence is the target side of the full
		// translation, and the guidance the machine speaks is the mother-tongue side of
		// feedback and scenario. The machine never sees a language code or a translation map.
		Answer: conversation.Answer{
			Verdict:   conversation.Verdict(answer.Verdict),
			Utterance: conversation.Utterance(answer.Utterance),
			Category:  learner.Category(answer.ErrorCategory),
			Target:    answer.Translation.Full.Target,
			Feedback:  answer.Guidance.Feedback.MotherTongue,
			Scenario:  answer.Guidance.Scenario.MotherTongue,
			Cue:       answer.Translation.Full.MotherTongue,
		},
	}
	s.judgeRecall(&in)
	return s.step(ctx, in)
}

// WHY: judged with the words this very answer demonstrates already counted, so what the learner
// just said correctly is known for the next sentence. The words still unknown are kept for the cue.
func (s *Session) judgeRecall(in *conversation.Input) {
	if in.Answer.Target == "" {
		return
	}
	profile := s.profile
	if said := conversation.Demonstrated(s.state, *in); said != "" {
		profile = learner.Apply(profile, evidenceFromSentence(said))
	}
	in.Answer.Recall = learner.Recallable(in.Answer.Target, profile.KnownVocabulary)
	s.newWords = learner.Unknown(in.Answer.Target, profile.KnownVocabulary)
}

// WHY: the adaptation loop's bounded regeneration — a scenario reply whose practice sentence
// exceeds the difficulty target is asked for once more, carrying the rejected sentence so the
// model can replace it. The second answer is used whatever its length, so a reply can never loop
// the LLM; the judge path is left alone, because a repeat is judged against its target and its
// reply carries no practice sentence. A failed regeneration keeps the first answer: the
// conversation continues with what the LLM already gave rather than stalling on a best-effort
// retry. Each attempt measures its own stage, so a regenerated turn's latency cost is visible in
// the event stream as a second llm timing.
func (s *Session) regenerateIfOverlong(ctx context.Context, req LLMRequest, answer LLMAnswer) LLMAnswer {
	if req.Target != "" {
		return answer
	}
	rejected := answer.Translation.Full.Target
	if !learner.ExceedsDifficultyTarget(rejected, s.constraints) {
		return answer
	}
	regen := req
	regen.RejectedTarget = rejected
	start := s.deps.Clock.Now()
	regenAnswer, err := s.deps.LLM.Complete(ctx, regen)
	s.publishTiming(StageLLM, start)
	if err != nil {
		return answer
	}
	return regenAnswer
}

func (s *Session) speak(ctx context.Context, text string, content conversation.SpeakContent, translation string) error {
	practice := content == conversation.SpeakPractice
	cue := content == conversation.SpeakCue
	event := Event{Kind: KindTutorText, Text: text, Practice: practice, Translation: translation, Cue: cue}
	if cue {
		event.New = s.newWords
	}
	s.publish(event)
	start := s.deps.Clock.Now()
	// WHY: the practice layer is the language signal — the practice sentence is the target
	// language, everything the tutor says around it is the mother tongue.
	language := s.deps.Languages.MotherTongueCode
	if practice {
		language = s.deps.Languages.TargetLanguageCode
	}
	// WHY: the layer rides the command beside the language — the voice modes decide from it
	// what reaches the air, and the conductor is the one that knows what kind of text it is.
	if err := s.deps.Voice.Speak(ctx, voice.SpeakCommand{Text: text, Language: language, Content: string(content)}); err != nil {
		return fmt.Errorf("speak: %w", err)
	}
	s.publishTiming(StageSpeak, start)
	s.lastSpoken = text
	s.lastSpokenContent = content
	s.lastSpokenTranslation = translation
	if cue {
		s.cue = text
	}
	// WHY: the practice sentence is the target-language sentence to say — kept for the 's'
	// command, which voices it on demand even though the conversation itself stays text-first.
	if practice {
		s.lastPractice = text
		s.lastPracticeTranslation = translation
	}
	return nil
}

// WHY: the 's' one-shot — voice the last practice sentence through the Speaker (the gated,
// on-demand voice), in the target language, with its gloss on screen. It does not touch the
// conversation state (lastSpoken and the history stay as they are): hearing the sentence is not
// saying it, and the conductor must not mistake the two.
func (s *Session) speakLastPractice(ctx context.Context) error {
	s.publish(Event{Kind: KindTutorText, Text: s.lastPractice, Practice: true, Translation: s.lastPracticeTranslation})
	start := s.deps.Clock.Now()
	if err := s.deps.Speaker.Speak(ctx, voice.SpeakCommand{Text: s.lastPractice, Language: s.deps.Languages.TargetLanguageCode, Content: string(conversation.SpeakPractice)}); err != nil {
		return fmt.Errorf("speak: %w", err)
	}
	s.publishTiming(StageSpeak, start)
	return nil
}

func (s *Session) publish(e Event) {
	s.deps.Listener.Publish(e)
}

func (s *Session) publishTiming(stage Stage, start time.Time) {
	d := s.deps.Clock.Now().Sub(start)
	s.publish(Event{Kind: KindTiming, Stage: stage, DurationMS: d.Milliseconds()})
}
