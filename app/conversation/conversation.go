package conversation

import (
	"strings"
	"unicode"

	"github.com/mrsimpson/talk-to-learn/app/learner"
)

type Mode string

const (
	ModeListening   Mode = "listening"
	ModeAwaitingLLM Mode = "awaiting-llm"
	ModeCorrecting  Mode = "correcting"
	ModeJudging     Mode = "judging"
)

type State struct {
	Mode     Mode   `json:"mode"`
	Expected string `json:"expected,omitempty"`
	// WHY: the practice sentence that was presented and not yet answered; what the learner says
	// next may be read from the screen.
	Sentence string `json:"sentence,omitempty"`
	// WHY: the open sentence is hidden and the learner says it from memory.
	Cued bool `json:"cued,omitempty"`
	// WHY: an interaction while the sentence was hidden may have given it away.
	Hinted bool `json:"hinted,omitempty"`
	// WHY: the turn in flight is no attempt — silence, or the exact repeat of a correction, whose
	// verdict judges the repeat.
	Unscorable bool `json:"unscorable,omitempty"`
}

func New() State {
	return State{Mode: ModeListening}
}

type Kind string

const (
	KindTranscript Kind = "transcript"
	KindLLMAnswer  Kind = "llm-answer"
	KindCommand    Kind = "command"
	KindTimer      Kind = "timer"
)

type Verdict string

const (
	VerdictWrong   Verdict = "wrong"
	VerdictCorrect Verdict = "correct"
)

type Command string

const (
	CommandRepeatTarget Command = "repeat-target"
	// WHY: the learner asks for the hidden sentence.
	CommandReveal Command = "reveal"
)

type Utterance string

const (
	UtteranceAttempt     Utterance = "attempt"
	UtteranceInteraction Utterance = "interaction"
)

// WHY: the conversation's own view of one LLM answer, flattened by the conductor from the
// wire's nested bilingual payload. The machine stays language-blind: it never sees a language
// code, a translation map, or the guidance's two layers beyond the flat strings it speaks.
// Target is the practice sentence — the wire's translation.full in the target language — and
// Feedback/Scenario are the mother-tongue guidance. An empty Target means "nothing to say
// next": the correct path simply has no practice sentence to present.
type Answer struct {
	Verdict  Verdict `json:"verdict"`
	Target   string  `json:"target"`
	Feedback string  `json:"feedback"`
	Scenario string  `json:"scenario"`
	// WHY: empty when the answer does not say; then nothing is scored.
	Utterance Utterance        `json:"utterance,omitempty"`
	Category  learner.Category `json:"category,omitempty"`
	// WHY: the mother-tongue side of the next sentence, and whether the learner knows enough of
	// its words to say it from memory — judged by the learner model, passed in as data.
	Cue    string `json:"cue,omitempty"`
	Recall bool   `json:"recall,omitempty"`
}

type Input struct {
	Kind Kind `json:"kind"`
	// WHY: the learner's words — of a transcript, and of the turn an LLM answer replies to.
	Text    string  `json:"text,omitempty"`
	Answer  Answer  `json:"answer"`
	Command Command `json:"command,omitempty"`
}

type EffectKind string

const (
	EffectRequestLLM EffectKind = "request-llm"
	EffectSpeak      EffectKind = "speak"
	EffectJudge      EffectKind = "judge"
	// WHY: the adaptation loop's evidence signal — the learner just demonstrated the target
	// sentence, so the conductor records its words as known vocabulary. The machine stays
	// language-blind and carries no capability types: the effect holds the demonstrated
	// sentence as plain text (Text), and the conductor turns it into evidence.
	EffectRecordEvidence EffectKind = "record-evidence"
	// WHY: a first try at a practice sentence was judged. The machine decides what counts as one
	// and whether the sentence was in view; the conductor adds the run and the difficulty.
	EffectRecordAttempt EffectKind = "record-attempt"
	// WHY: the hidden sentence comes into view — on screen after an attempt, and voiced as well
	// when the learner asked for it.
	EffectReveal EffectKind = "reveal"
)

// WHY: the layer of a spoken text — the machine's own vocabulary for what it speaks: the
// feedback (the reaction to the learner's last utterance), the scenario (the situation
// narration) or the practice (the sentence the learner must say). The conductor tags the
// voice command with it and the voice mode picks what to speak from it; the machine itself
// stays language-blind and never weighs the choice.
type SpeakContent string

const (
	SpeakFeedback SpeakContent = "feedback"
	SpeakScenario SpeakContent = "scenario"
	SpeakPractice SpeakContent = "practice"
	// WHY: the mother-tongue side of a sentence the learner has to say from memory.
	SpeakCue SpeakContent = "cue"
)

type Effect struct {
	Kind       EffectKind `json:"kind"`
	Transcript string     `json:"transcript,omitempty"`
	Text       string     `json:"text,omitempty"`
	// WHY: the layer of the spoken text (SpeakFeedback, SpeakScenario, SpeakPractice) — the
	// guide is the machine's own Answer layers; a speak effect always carries exactly one.
	Content  SpeakContent     `json:"content,omitempty"`
	Outcome  learner.Outcome  `json:"outcome,omitempty"`
	Support  learner.Support  `json:"support,omitempty"`
	Category learner.Category `json:"category,omitempty"`
	Voiced   bool             `json:"voiced,omitempty"`
}

// WHY: Step is pure — same state and input, same result, the input state is never modified —
// and "no effects" is always the empty list, never nil, so results DeepEqual against the
// vectors. An input the machine does not know never corrupts the state: it changes nothing.
func Step(s State, in Input) (State, []Effect) {
	if s.Mode == ModeCorrecting && in.Kind == KindTranscript {
		// WHY: the repeat check has two paths. An exact normalized match is the deterministic
		// fast path — it leaves the loop by rule and flows back as a fresh turn (the tutor reacts
		// and continues the scenario), with no judge call.
		if normalize(in.Text) == normalize(s.Expected) {
			// WHY: the exact repeat demonstrates the target, so the adaptation loop records it as
			// evidence. The repeat still flows back as a fresh turn (request-llm); the evidence
			// effect is additive, and the conductor turns the demonstrated sentence into words.
			return State{Mode: ModeAwaitingLLM, Unscorable: true}, []Effect{
				{Kind: EffectRequestLLM, Transcript: in.Text},
				{Kind: EffectRecordEvidence, Text: s.Expected},
			}
		}
		// WHY: silence is not worth a judge call — an empty or whitespace-only transcript
		// re-speaks the target by rule, so the loop stays alive without spending the LLM.
		if normalize(in.Text) == "" {
			return s, []Effect{{Kind: EffectSpeak, Text: s.Expected, Content: SpeakPractice}}
		}
		// WHY: a near miss goes to the LLM judge instead of a deterministic re-speaks — the
		// deliberate retirement of the "the LLM never judges the repetition" invariant. The machine
		// enters 'judging' carrying the target unchanged (a wrong verdict re-speaks the same target)
		// and asks the conductor to judge the repeat verbatim against it.
		return State{Mode: ModeJudging, Expected: s.Expected}, []Effect{{Kind: EffectJudge, Transcript: in.Text}}
	}
	if s.Mode == ModeCorrecting && in.Kind == KindCommand && in.Command == CommandRepeatTarget {
		return s, []Effect{{Kind: EffectSpeak, Text: s.Expected, Content: SpeakPractice}}
	}
	if s.Mode == ModeJudging && in.Kind == KindLLMAnswer {
		switch in.Answer.Verdict {
		case VerdictCorrect:
			// WHY: the judge accepted the repeat — the reaction IS the continuation, so the
			// request cycle ends like any correct verdict; a near miss cost one call, not two.
			// The accepted repeat demonstrates the target, so the evidence effect carries it; the
			// shared endRequestCycle stays malformed-only, because a fallback never records evidence.
			effects := guidanceEffects(in.Answer)
			// WHY: a question in the mother tongue is accepted so the learner is not trapped, but
			// the sentence was not said: it records no words and stays open.
			if in.Answer.Utterance == UtteranceInteraction {
				return State{Mode: ModeListening, Sentence: s.Expected}, effects
			}
			effects = append(effects, Effect{Kind: EffectRecordEvidence, Text: s.Expected})
			return New(), effects
		case VerdictWrong:
			// WHY: the judge rejected the repeat — re-speak the SAME target (expected unchanged,
			// never the answer's target or guidance: the learner repeats the sentence they were
			// asked to repeat) and the loop continues in correcting.
			return State{Mode: ModeCorrecting, Expected: s.Expected}, []Effect{{Kind: EffectSpeak, Text: s.Expected, Content: SpeakPractice}}
		default:
			// WHY: a malformed verdict falls back per ADR 0006 — the request cycle ends; the
			// machine never re-enters correcting on garbage.
			// WHY: the learner never got the sentence accepted, so it stays open.
			return fallback(State{Sentence: s.Expected}, in.Answer)
		}
	}
	if s.Mode == ModeListening && in.Kind == KindTranscript {
		next := State{Mode: ModeAwaitingLLM, Sentence: s.Sentence, Cued: s.Cued, Hinted: s.Hinted, Unscorable: normalize(in.Text) == ""}
		return next, []Effect{
			{Kind: EffectRequestLLM, Transcript: in.Text},
		}
	}
	if s.Mode == ModeListening && in.Kind == KindCommand && in.Command == CommandReveal && s.Cued {
		return State{Mode: ModeListening, Sentence: s.Sentence}, []Effect{{Kind: EffectReveal, Text: s.Sentence, Voiced: true}}
	}
	if s.Mode == ModeAwaitingLLM && in.Kind == KindLLMAnswer {
		switch in.Answer.Verdict {
		case VerdictWrong:
			if hasContent(in.Answer.Target) {
				// WHY: never a speak effect with empty text — the learner hears the guidance
				// first, then the target, so they always hear what to repeat. The target is
				// marked practice: it is the sentence to repeat, rendered as the distinct line.
				// Whitespace-only text is not empty and is spoken verbatim; text cleanup belongs
				// to the speech adapter, not to the machine.
				effects := append(revealEffects(s, in.Answer), guidanceEffects(in.Answer)...)
				effects = append(effects, Effect{Kind: EffectSpeak, Text: in.Answer.Target, Content: SpeakPractice})
				effects = append(effects, attemptEffects(s, in)...)
				return State{Mode: ModeCorrecting, Expected: in.Answer.Target}, effects
			}
			// WHY: a wrong verdict without a usable target is malformed — unguarded, the
			// correction loop would end on silence or on "?!".
			return fallback(s, in.Answer)
		case VerdictCorrect:
			// WHY: on a correct verdict the target is the NEXT sentence to say — the scenario
			// continuation, not a correction — so it is spoken (marked practice) but the machine
			// stays in listening with no expected: the learner's attempt is a fresh turn, judged
			// on its own. An empty target (a pure interaction) simply leaves nothing to say.
			return continueScenario(s, in)
		default:
			return fallback(s, in.Answer)
		}
	}
	// WHY: the catch-all never corrupts the state: an LLM answer arriving in correcting changes
	// nothing (the machine expects a repeat there — a judged repeat comes through 'judging'), and
	// any other unhandled input likewise leaves the state untouched.
	return s, []Effect{}
}

// WHY: the malformed fallback (ADR 0006) — the request cycle ends, the target is ignored, there
// is no verdict and no capability update — so the correcting mode can assume the expected
// sentence has repeatable words.
func fallback(s State, a Answer) (State, []Effect) {
	state, effects := endRequestCycle(a)
	// WHY: a failed answer changes nothing about the open sentence: a hidden one stays hidden.
	state.Sentence, state.Cued, state.Hinted = s.Sentence, s.Cued, s.Hinted
	return state, effects
}

// WHY: the learner's words when the answer shows they said something correct of their own — the
// only words that become known besides an accepted repeat. Exported so the conductor can judge
// the next sentence's recall with these words already counted.
func Demonstrated(s State, in Input) string {
	if s.Mode != ModeAwaitingLLM || in.Kind != KindLLMAnswer || s.Unscorable ||
		in.Answer.Verdict != VerdictCorrect || in.Answer.Utterance != UtteranceAttempt {
		return ""
	}
	return in.Text
}

// WHY: in doubt, do not count — an answer that does not call the utterance an attempt records
// none, and neither does a turn already marked as no attempt. It counts as cued unless the open
// sentence could be read or had been given away.
func attemptEffects(s State, in Input) []Effect {
	if s.Unscorable || in.Answer.Utterance != UtteranceAttempt {
		return nil
	}
	e := Effect{Kind: EffectRecordAttempt, Outcome: learner.OutcomeCorrect, Support: learner.SupportCued}
	if s.Sentence != "" && (!s.Cued || s.Hinted) {
		e.Support = learner.SupportShown
	}
	if in.Answer.Verdict == VerdictWrong {
		e.Outcome, e.Category = learner.OutcomeWrong, in.Answer.Category
	}
	effects := []Effect{e}
	if said := Demonstrated(s, in); said != "" {
		effects = append(effects, Effect{Kind: EffectRecordEvidence, Text: said})
	}
	return effects
}

// WHY: once the learner has tried, the hidden sentence is shown before the tutor reacts. A
// question or silence is no try. An answer that does not say which it was counts as one here, so
// a server without that field cannot keep a sentence hidden for good.
func revealEffects(s State, a Answer) []Effect {
	if !s.Cued || s.Unscorable || a.Utterance == UtteranceInteraction {
		return []Effect{}
	}
	return []Effect{{Kind: EffectReveal, Text: s.Sentence}}
}

// WHY: on a correct verdict the target is the NEXT sentence the learner should say, not one to
// repeat: no expected result is set and the learner's next words are a fresh attempt.
func continueScenario(s State, in Input) (State, []Effect) {
	a := in.Answer
	revealed := revealEffects(s, a)
	effects := append(revealed, guidanceEffects(a)...)
	notAnswered := a.Utterance == UtteranceInteraction || s.Unscorable
	same := a.Target != "" && normalize(a.Target) == normalize(s.Sentence)
	next := New()
	switch {
	case same && notAnswered:
		// WHY: the tutor only repeated the open sentence — it is not a new one, so a hidden one
		// stays hidden but may have been given away, and a shown one has been seen.
		next.Sentence = s.Sentence
		next.Cued = s.Cued && !saysSentence(a, s.Sentence)
		next.Hinted = next.Cued && (s.Hinted || a.Utterance == UtteranceInteraction)
	case a.Target != "":
		next.Sentence = a.Target
		next.Cued = a.Recall && hasContent(a.Cue) && !saysSentence(a, a.Target) && (!same || len(revealed) == 0)
	case notAnswered:
		next.Sentence, next.Cued = s.Sentence, s.Cued
		next.Hinted = s.Cued && (s.Hinted || a.Utterance == UtteranceInteraction)
	case a.Utterance == "":
		next.Sentence = s.Sentence
	}
	switch {
	case a.Target == "":
	case !next.Cued:
		effects = append(effects, Effect{Kind: EffectSpeak, Text: a.Target, Content: SpeakPractice})
	case a.Cue != "":
		effects = append(effects, Effect{Kind: EffectSpeak, Text: a.Cue, Content: SpeakCue})
	}
	return next, append(effects, attemptEffects(s, in)...)
}

// WHY: a sentence the guidance or the cue already contains is not hidden by leaving out the
// practice line, so it is shown.
func saysSentence(a Answer, sentence string) bool {
	want := " " + normalize(sentence) + " "
	for _, text := range []string{a.Feedback, a.Scenario, a.Cue} {
		if strings.Contains(" "+normalize(text)+" ", want) {
			return true
		}
	}
	return false
}

// WHY: there is no replying mode — speaking is an effect the session executes. The request cycle
// ends by speaking the mother-tongue guidance (feedback, then scenario), each only when
// non-empty. Used where no practice sentence follows: the judge's accepted repeat (the reaction
// IS the continuation) and the malformed fallback (the target is ignored, never spoken).
func endRequestCycle(a Answer) (State, []Effect) {
	effects := guidanceEffects(a)
	if len(effects) == 0 {
		return New(), []Effect{}
	}
	return New(), effects
}

// WHY: the guidance is spoken as at most two utterances — feedback, then scenario — each only
// when non-empty, so the learner never hears silence and the split stays visible to the
// conductor. The machine speaks the mother-tongue guidance; the conductor has already projected
// it from the wire's bilingual payload, so the machine never sees a language code. Each utterance
// carries its layer, so the voice modes can tell the reaction from the role.
func guidanceEffects(a Answer) []Effect {
	effects := []Effect{}
	if a.Feedback != "" {
		effects = append(effects, Effect{Kind: EffectSpeak, Text: a.Feedback, Content: SpeakFeedback})
	}
	if a.Scenario != "" {
		effects = append(effects, Effect{Kind: EffectSpeak, Text: a.Scenario, Content: SpeakScenario})
	}
	return effects
}

// WHY: case folding, whitespace collapsed, applied to both sides of the repeat check. Punctuation and
// symbols are dropped — the question mark included: like commas and periods it is the transcript's
// convention, never a sound the learner produced, and a text-based check cannot hear intonation, so
// keeping it would only manufacture false near-misses on question targets (user decision, live run 5,
// reversing the earlier keep-the-question-mark rule). A question and the same words as a statement match.
// One language-specific tolerance lives here by user decision (live run 4, 2026-12-18): ä and e are
// equivalent — whisper confuses the two, and the fold is the smallest tolerance that rescues a clean
// umlaut swap (Kärnten/Kernten) without matching a degraded repeat. The full per-language rule set
// (other umlaut pairs, NFC/NFD) still comes from M9's language packs as data, not from here.
func normalize(text string) string {
	kept := strings.Map(func(r rune) rune {
		if r == 'ä' {
			return 'e'
		}
		if unicode.IsPunct(r) || unicode.IsSymbol(r) {
			return -1
		}
		return r
	}, strings.ToLower(text))
	return strings.Join(strings.Fields(kept), " ")
}

// WHY: a wrong verdict is only usable when the target gives the learner a sentence to repeat — at
// least one letter or digit. This is deliberately NOT "normalize != empty": normalize's strip rules
// evolve (the question mark was kept once, now dropped — user decision, live run 5) and it strips only
// punctuation and symbols, so checking for words directly is robust to whatever normalization the
// repeat check uses — a target with no letter or digit has nothing to repeat.
func hasContent(text string) bool {
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}
