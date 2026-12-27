package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"

	"github.com/mrsimpson/talk-to-learn/app/conversation"
	"github.com/mrsimpson/talk-to-learn/app/learner"
	"github.com/mrsimpson/talk-to-learn/app/session/events"
	"github.com/mrsimpson/talk-to-learn/app/session/input"
	"github.com/mrsimpson/talk-to-learn/app/session/llm"
	"github.com/mrsimpson/talk-to-learn/app/session/speech"
	"github.com/mrsimpson/talk-to-learn/app/session/store"
)

// WHY: transcripts and commands share one queue so a command wakes the conductor while the
// learner is silent — a conductor that only woke on voice events would not see the key press.
type InputSource interface {
	// WHY: io.EOF is the clean end of the stream (Run returns nil) and a done ctx returns the
	// ctx error; every input is delivered exactly once, in arrival order — an input that arrives
	// while the conductor is busy waits in the queue and comes back through the next Next, so
	// there is no second channel, nothing is lost and nothing is delivered twice.
	Next(ctx context.Context) (input.Input, error)
}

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
	Voice speech.Speaker
	// WHY: the voice the explicit "hear it" actions use — the on-demand speech of the last
	// practice sentence (the 's' command). In production this is the gated speaker; a nil Speaker
	// simply has nothing to voice on demand.
	Speaker  speech.Speaker
	LLM      llm.LLM
	Store    store.Store
	Clock    Clock
	Listener events.Listener
	// WHY: the language codes the conductor tags the spoken texts with — empty takes the
	// engine's default (the fakes and the zero-config runs).
	Languages Languages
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
	history                 []llm.Message
	// WHY: the last scenario answer's practice sentence and its mother-tongue gloss — the machine
	// flattens the answer and never sees the translation, so the conductor keeps it to attach to
	// the practice speak (matched by sentence) and to replay with listen-again. A judge answer
	// carries no target, so it never replaces them: the target re-spoken after a rejected repeat
	// still matches the scenario answer that set it.
	answerTarget      string
	answerTranslation string
	answerParts       []events.Part
	answerPartner     llm.BilingualText
	// WHY: the log of expressions, loaded with the first use and grown in the run, so the list is
	// never read from the store again.
	expressions       []learner.Expression
	expressionsLoaded bool
	// WHY: the capability model's state — the stored profile the evidence effect applies to, and
	// the constraints derived from it. Loaded on the first scenario request: the adaptation loop
	// checks every reply against the constraints, the LLM request carries their projection, and a
	// demonstrated repeat grows the profile in-session — so a session that never asks the LLM never
	// touches the store.
	profile       learner.Profile
	constraints   learner.Constraints
	profileLoaded bool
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
		case input.KindTurnEnd:
			s.publish(events.Event{Kind: events.KindTranscript, Text: in.Text})
			s.publishTiming(events.StageListen, start)
			err = s.step(ctx, conversation.Input{Kind: conversation.KindTranscript, Text: in.Text})
		case input.KindCommand:
			err = s.command(ctx, in.Command)
		}
		// WHY: an input outside the contract is ignored, not an error.
		if err != nil {
			return err
		}
	}
}

func (s *Session) command(ctx context.Context, c input.Command) error {
	switch c {
	case input.CommandRepeatTarget:
		return s.step(ctx, conversation.Input{Kind: conversation.KindCommand, Command: conversation.CommandRepeatTarget})
	case input.CommandListenAgain:
		if s.lastSpoken == "" {
			s.publish(events.Event{Kind: events.KindDropped, Text: string(c), Reason: events.ReasonNothingSpoken})
			return nil
		}
		return s.listenAgain(ctx)
	case input.CommandSpeakLast:
		// WHY: the explicit "hear it" — voice the last practice sentence through the Speaker (the
		// gated, on-demand voice), not the conversation Voice. With no practice sentence yet, or
		// no on-demand voice wired, there is nothing to voice, and the drop says so visibly.
		if s.lastPractice == "" || s.deps.Speaker == nil {
			s.publish(events.Event{Kind: events.KindDropped, Text: string(c), Reason: events.ReasonNothingSpoken})
			return nil
		}
		return s.speakLastPractice(ctx)
	case input.CommandListExpressions:
		if err := s.loadExpressions(ctx); err != nil {
			return err
		}
		s.publishExpressions()
		return nil
	default:
		s.publish(events.Event{Kind: events.KindDropped, Text: string(c), Reason: events.ReasonUnknownCommand})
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
	s.publish(events.Event{Kind: events.KindState, Mode: string(state.Mode)})
	history := cloneMessages(s.history)
	if in.Kind == conversation.KindTranscript {
		s.history = append(s.history, llm.Message{Role: llm.RoleUser, Content: in.Text})
	}
	var spoken []string
	partnerSpoke := false
	for _, e := range effects {
		var err error
		switch e.Kind {
		case conversation.EffectRequestLLM:
			// WHY: the scenario request carries the difficulty constraints — the judge request
			// below carries none, because a repeat is judged against its target.
			if err := s.loadConstraints(ctx); err != nil {
				return err
			}
			err = s.requestLLM(ctx, llm.Request{History: history, Transcript: e.Transcript, Difficulty: toDifficulty(s.constraints)})
		case conversation.EffectJudge:
			// WHY: a near-miss repeat is judged against the target the machine carries in
			// 'judging' — one call, no history (the judge compares the repeat to the target, not to
			// the scenario). The verdict comes back through the same nested answer step as any LLM
			// answer: correct ends the cycle with the reaction as the continuation, wrong re-speaks
			// the target.
			err = s.requestLLM(ctx, llm.Request{Transcript: e.Transcript, Target: s.state.Expected})
		case conversation.EffectSpeak:
			// WHY: the practice line carries its gloss when the spoken sentence is the last
			// answer's target — the machine flattens the answer and never sees the translation,
			// so the conductor matches the sentence against the target it holds.
			translation := ""
			if e.Content == conversation.SpeakPractice && e.Text == s.answerTarget {
				translation = s.answerTranslation
			}
			if e.Content == conversation.SpeakPartner && e.Text == s.answerPartner.Target {
				translation = s.answerPartner.MotherTongue
			}
			err = s.speak(ctx, e.Text, e.Content, translation)
			// WHY: the log goes back to the LLM as its own words. Unmarked, the learner's sentence
			// would read as if the partner had said it, and the roles would blur.
			if partnerSpoke && e.Content == conversation.SpeakPractice {
				spoken = append(spoken, "[suggested to the learner: "+e.Text+"]")
			} else {
				spoken = append(spoken, e.Text)
			}
			partnerSpoke = partnerSpoke || e.Content == conversation.SpeakPartner
		case conversation.EffectRecordEvidence:
			// WHY: the learner demonstrated the target — the conductor records its words as known
			// vocabulary, in-session and through the store. The machine carried the sentence as
			// plain text; interpreting it is the conductor's job.
			err = s.recordEvidence(ctx, e.Text)
		}
		if err != nil {
			return err
		}
	}
	if len(spoken) > 0 {
		s.history = append(s.history, llm.Message{Role: llm.RoleAssistant, Content: strings.Join(spoken, " ")})
	}
	return nil
}

// WHY: the snapshot goes out to the LLM port, which may keep the request alive past this step;
// a later append to the log must never rewrite what an already-sent request saw.
func cloneMessages(msgs []llm.Message) []llm.Message {
	clone := make([]llm.Message, len(msgs))
	copy(clone, msgs)
	return clone
}

// WHY: the session owns the projection — the LLM adapter reads llm.Difficulty, never
// learner.Constraints, so the learner package stays out of the adapter's imports. The learned
// vocabulary is not projected: it left the prompt for a file, so the adapter gets the two knobs
// the prompt still carries.
func toDifficulty(c learner.Constraints) llm.Difficulty {
	return llm.Difficulty{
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
	evidence, err := s.deps.Store.LoadEvidence(ctx, s.deps.User)
	if err != nil {
		return fmt.Errorf("load evidence: %w", err)
	}
	s.profile = learner.Apply(profile, evidence)
	s.constraints = learner.Derive(s.profile)
	s.profileLoaded = true
	s.publishDifficulty()
	return nil
}

// WHY: the difficulty line is the capability model made visible — the interface shows the target
// the adaptation loop checks replies against, and shows it again when a demonstration grew the
// vocabulary, so the learner watches the adaptation happen. The fields are the derived constraints'
// own projection: the count for the status line, and the words themselves for the panel that lists
// what the learner has demonstrated. The slice is Derive's fresh copy, published as a read-only
// snapshot — the next demonstration derives a new one, so the event never sees a mutation.
func (s *Session) publishDifficulty() {
	s.publish(events.Event{
		Kind:             events.KindDifficulty,
		Level:            s.constraints.Level,
		MaxSentenceWords: s.constraints.MaxSentenceWords,
		KnownWords:       len(s.constraints.KnownVocabulary),
		Words:            s.constraints.KnownVocabulary,
	})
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

// WHY: the demonstrated sentence becomes one Evidence per word, each marked correct — the learner
// just produced them. Surrounding punctuation is trimmed (a sentence-final period is the model's
// and whisper's convention, never part of the word), and a punctuation-only token yields nothing.
// Language-neutral for now; M9's packs carry the full per-language rule set.
func evidenceFromSentence(sentence string) []learner.Evidence {
	var evidence []learner.Evidence
	for _, token := range strings.Fields(sentence) {
		word := strings.TrimFunc(token, func(r rune) bool {
			return unicode.IsPunct(r) || unicode.IsSymbol(r)
		})
		if word != "" {
			evidence = append(evidence, learner.Evidence{Word: word, Correct: true})
		}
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
func (s *Session) requestLLM(ctx context.Context, req llm.Request) error {
	start := s.deps.Clock.Now()
	answer, err := s.deps.LLM.Complete(ctx, req)
	s.publishTiming(events.StageLLM, start)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		s.publish(events.Event{Kind: events.KindFailure, Stage: events.StageLLM, Text: err.Error()})
		answer = llm.Answer{}
	} else {
		answer = s.regenerateIfOverlong(ctx, req, answer)
		s.answerPartner = answer.Partner
		// WHY: the gloss the interface shows beside the practice sentence — kept for the speaks
		// this answer's batch produces. A judge answer carries no target and never replaces the
		// scenario pair: the target re-spoken after a rejected repeat is the scenario's sentence.
		if answer.Translation.Full.Target != "" {
			repeated := answer.Translation.Full.Target == s.answerTarget
			s.answerTarget = answer.Translation.Full.Target
			s.answerTranslation = answer.Translation.Full.MotherTongue
			s.answerParts = partsOf(answer.Translation.Parts)
			// WHY: a partner who says the same line again, on request, is not a new meeting.
			if !repeated {
				if err := s.keepExpressions(ctx, s.answerParts); err != nil {
					return err
				}
			}
		}
	}
	return s.step(ctx, conversation.Input{
		Kind: conversation.KindLLMAnswer,
		// WHY: the conductor projects the structured answer onto the machine's flat,
		// language-blind input: the practice sentence is the target side of the full
		// translation, and the guidance the machine speaks is the mother-tongue side of
		// feedback and scenario. The machine never sees a language code or a translation map.
		Answer: conversation.Answer{
			Verdict:  conversation.Verdict(answer.Verdict),
			Target:   answer.Translation.Full.Target,
			Feedback: answer.Guidance.Feedback.MotherTongue,
			Scenario: answer.Guidance.Scenario.MotherTongue,
			Partner:  answer.Partner.Target,
		},
	})
}

// WHY: the adaptation loop's bounded regeneration — a scenario reply whose practice sentence
// or partner line exceeds the difficulty target is asked for once more, carrying the rejected sentence so the
// model can replace it. The second answer is used whatever its length, so a reply can never loop
// the LLM; the judge path is left alone, because a repeat is judged against its target and its
// reply carries no practice sentence. A failed regeneration keeps the first answer: the
// conversation continues with what the LLM already gave rather than stalling on a best-effort
// retry. Each attempt measures its own stage, so a regenerated turn's latency cost is visible in
// the event stream as a second llm timing.
func (s *Session) regenerateIfOverlong(ctx context.Context, req llm.Request, answer llm.Answer) llm.Answer {
	if req.Target != "" {
		return answer
	}
	rejected := answer.Translation.Full.Target
	if learner.ExceedsDifficultyTarget(answer.Partner.Target, s.constraints) {
		rejected = answer.Partner.Target
	}
	if !learner.ExceedsDifficultyTarget(rejected, s.constraints) {
		return answer
	}
	regen := req
	regen.RejectedTarget = rejected
	start := s.deps.Clock.Now()
	regenAnswer, err := s.deps.LLM.Complete(ctx, regen)
	s.publishTiming(events.StageLLM, start)
	if err != nil {
		return answer
	}
	return regenAnswer
}

func (s *Session) speak(ctx context.Context, text string, content conversation.SpeakContent, translation string) error {
	practice := content == conversation.SpeakPractice
	s.publish(events.Event{Kind: events.KindTutorText, Text: text, Practice: practice, Partner: content == conversation.SpeakPartner, Translation: translation, Parts: s.partsFor(text, practice)})
	start := s.deps.Clock.Now()
	// WHY: the layer is the language signal — the practice sentence and the partner's line are
	// the target language, everything the tutor says around it is the mother tongue.
	language := s.deps.Languages.MotherTongueCode
	if practice || content == conversation.SpeakPartner {
		language = s.deps.Languages.TargetLanguageCode
	}
	// WHY: the layer rides the command beside the language — the voice modes decide from it
	// what reaches the air, and the conductor is the one that knows what kind of text it is.
	if err := s.deps.Voice.Speak(ctx, speech.SpeakCommand{Text: text, Language: language, Content: speech.Content(content)}); err != nil {
		return fmt.Errorf("speak: %w", err)
	}
	s.publishTiming(events.StageSpeak, start)
	// WHY: the suggestion that follows the partner's line does not replace it: listen-again brings
	// back what the learner has to understand, and 's' voices the suggestion.
	suggestion := practice && s.state.Mode == conversation.ModeListening && s.lastSpokenContent == conversation.SpeakPartner
	if !suggestion {
		s.lastSpoken = text
		s.lastSpokenContent = content
		s.lastSpokenTranslation = translation
	}
	// WHY: the practice sentence is the target-language sentence to say — kept for the 's'
	// command, which voices it on demand even though the conversation itself stays text-first.
	if practice {
		s.lastPractice = text
		s.lastPracticeTranslation = translation
	}
	return nil
}

// WHY: asked for by key, so the partner's line is heard in the silent mode too — through the
// Speaker, like 's'. Everything else keeps to the voice mode.
func (s *Session) listenAgain(ctx context.Context) error {
	if s.lastSpokenContent != conversation.SpeakPartner || s.deps.Speaker == nil {
		return s.speak(ctx, s.lastSpoken, s.lastSpokenContent, s.lastSpokenTranslation)
	}
	s.publish(events.Event{Kind: events.KindTutorText, Text: s.lastSpoken, Partner: true, Translation: s.lastSpokenTranslation})
	start := s.deps.Clock.Now()
	if err := s.deps.Speaker.Speak(ctx, speech.SpeakCommand{Text: s.lastSpoken, Language: s.deps.Languages.TargetLanguageCode, Content: speech.Content(conversation.SpeakPartner)}); err != nil {
		return fmt.Errorf("speak: %w", err)
	}
	s.publishTiming(events.StageSpeak, start)
	return nil
}

// WHY: the 's' one-shot — voice the last practice sentence through the Speaker (the gated,
// on-demand voice), in the target language, with its gloss on screen. It does not touch the
// conversation state (lastSpoken and the history stay as they are): hearing the sentence is not
// saying it, and the conductor must not mistake the two.
func (s *Session) speakLastPractice(ctx context.Context) error {
	s.publish(events.Event{Kind: events.KindTutorText, Text: s.lastPractice, Practice: true, Translation: s.lastPracticeTranslation, Parts: s.partsFor(s.lastPractice, true)})
	start := s.deps.Clock.Now()
	if err := s.deps.Speaker.Speak(ctx, speech.SpeakCommand{Text: s.lastPractice, Language: s.deps.Languages.TargetLanguageCode, Content: speech.Content(conversation.SpeakPractice)}); err != nil {
		return fmt.Errorf("speak: %w", err)
	}
	s.publishTiming(events.StageSpeak, start)
	return nil
}

func (s *Session) loadExpressions(ctx context.Context) error {
	if s.expressionsLoaded {
		return nil
	}
	log, err := s.deps.Store.LoadExpressions(ctx, s.deps.User)
	if err != nil {
		return fmt.Errorf("load expressions: %w", err)
	}
	s.expressions, s.expressionsLoaded = log, true
	return nil
}

func (s *Session) keepExpressions(ctx context.Context, parts []events.Part) error {
	if len(parts) == 0 {
		return nil
	}
	if err := s.loadExpressions(ctx); err != nil {
		return err
	}
	met := make([]learner.Expression, 0, len(parts))
	for _, p := range parts {
		met = append(met, learner.Expression{Text: p.Text, Meaning: p.Meaning})
	}
	if err := s.deps.Store.SaveExpressions(ctx, s.deps.User, met); err != nil {
		return err
	}
	s.expressions = append(s.expressions, met...)
	s.publishExpressions()
	return nil
}

func (s *Session) publishExpressions() {
	var list []events.Part
	for _, e := range learner.Collect(s.expressions) {
		list = append(list, events.Part{Text: e.Text, Meaning: e.Meaning, Met: e.Met})
	}
	s.publish(events.Event{Kind: events.KindExpressions, Expressions: list})
}

// WHY: matched by sentence like the translation — the parts belong to the last answer's sentence
// and to no other.
func (s *Session) partsFor(text string, practice bool) []events.Part {
	if !practice || text != s.answerTarget {
		return nil
	}
	return s.answerParts
}

// WHY: a part without both sides explains nothing.
func partsOf(texts []llm.BilingualText) []events.Part {
	var parts []events.Part
	for _, t := range texts {
		if t.Target != "" && t.MotherTongue != "" {
			parts = append(parts, events.Part{Text: t.Target, Meaning: t.MotherTongue})
		}
	}
	return parts
}

func (s *Session) publish(e events.Event) {
	s.deps.Listener.Publish(e)
}

func (s *Session) publishTiming(stage events.Stage, start time.Time) {
	d := s.deps.Clock.Now().Sub(start)
	s.publish(events.Event{Kind: events.KindTiming, Stage: stage, DurationMS: d.Milliseconds()})
}
