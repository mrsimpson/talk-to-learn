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
	// WHY: a practice sentence was presented and not yet answered, so what the learner says next
	// may be read from the screen.
	Open bool `json:"open,omitempty"`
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
}

type Input struct {
	Kind    Kind    `json:"kind"`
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
				return State{Mode: ModeListening, Open: true}, effects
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
			return fallback(in.Answer, true)
		}
	}
	if s.Mode == ModeListening && in.Kind == KindTranscript {
		return State{Mode: ModeAwaitingLLM, Open: s.Open, Unscorable: normalize(in.Text) == ""}, []Effect{
			{Kind: EffectRequestLLM, Transcript: in.Text},
		}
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
				effects := guidanceEffects(in.Answer)
				effects = append(effects, Effect{Kind: EffectSpeak, Text: in.Answer.Target, Content: SpeakPractice})
				effects = append(effects, attemptEffects(s, in.Answer)...)
				return State{Mode: ModeCorrecting, Expected: in.Answer.Target}, effects
			}
			// WHY: a wrong verdict without a usable target is malformed — unguarded, the
			// correction loop would end on silence or on "?!".
			return fallback(in.Answer, s.Open)
		case VerdictCorrect:
			// WHY: on a correct verdict the target is the NEXT sentence to say — the scenario
			// continuation, not a correction — so it is spoken (marked practice) but the machine
			// stays in listening with no expected: the learner's attempt is a fresh turn, judged
			// on its own. An empty target (a pure interaction) simply leaves nothing to say.
			state, effects := endRequestCycleWithTarget(in.Answer)
			// WHY: only an attempt answers the open sentence; a question leaves it waiting.
			answered := in.Answer.Utterance == UtteranceAttempt && !s.Unscorable
			state.Open = in.Answer.Target != "" || (s.Open && !answered)
			return state, append(effects, attemptEffects(s, in.Answer)...)
		default:
			return fallback(in.Answer, s.Open)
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
func fallback(a Answer, open bool) (State, []Effect) {
	state, effects := endRequestCycle(a)
	state.Open = open
	return state, effects
}

// WHY: in doubt, do not count — an answer that does not call the utterance an attempt records
// none, and neither does a turn already marked as no attempt.
func attemptEffects(s State, a Answer) []Effect {
	if s.Unscorable || a.Utterance != UtteranceAttempt {
		return nil
	}
	e := Effect{Kind: EffectRecordAttempt, Outcome: learner.OutcomeCorrect, Support: learner.SupportCued}
	if s.Open {
		e.Support = learner.SupportShown
	}
	if a.Verdict == VerdictWrong {
		e.Outcome, e.Category = learner.OutcomeWrong, a.Category
	}
	return []Effect{e}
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

// WHY: a correct verdict ends the request cycle in listening, speaking the guidance and then the
// practice sentence — on a correct verdict the target is the NEXT sentence the learner should say
// (the scenario continuation), not a correction to repeat, so it is spoken but marked practice and
// no expected is set: the learner's attempt is a fresh turn, judged on its own. An empty target (a
// pure interaction) leaves nothing to say, so the cycle ends on the guidance alone.
func endRequestCycleWithTarget(a Answer) (State, []Effect) {
	effects := guidanceEffects(a)
	if a.Target != "" {
		effects = append(effects, Effect{Kind: EffectSpeak, Text: a.Target, Content: SpeakPractice})
	}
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
