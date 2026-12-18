package conversation

import (
	"strings"
	"unicode"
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

// WHY: the machine's view of one LLM answer, flattened by the conductor from the wire's nested
// bilingual payload — the machine stays language-blind and never sees a language code or a
// translation map. Target is the practice sentence (the wire's translation.full in the target
// language); Feedback and Scenario are the mother-tongue guidance (the wire's guidance.feedback
// and guidance.scenario in the mother tongue). Empty means "nothing here": an empty Target keeps
// a wrong verdict out of the correction loop, and empty guidance parts are simply not spoken.
type Answer struct {
	Verdict  Verdict `json:"verdict"`
	Target   string  `json:"target"`
	Feedback string  `json:"feedback"`
	Scenario string  `json:"scenario"`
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
)

type Effect struct {
	Kind       EffectKind `json:"kind"`
	Transcript string     `json:"transcript,omitempty"`
	Text       string     `json:"text,omitempty"`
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
			return State{Mode: ModeAwaitingLLM}, []Effect{{Kind: EffectRequestLLM, Transcript: in.Text}}
		}
		// WHY: silence is not worth a judge call — an empty or whitespace-only transcript
		// re-speaks the target by rule, so the loop stays alive without spending the LLM.
		if normalize(in.Text) == "" {
			return s, []Effect{{Kind: EffectSpeak, Text: s.Expected}}
		}
		// WHY: a near miss goes to the LLM judge instead of a deterministic re-speaks — the
		// deliberate retirement of the "the LLM never judges the repetition" invariant. The machine
		// enters 'judging' carrying the target unchanged (a wrong verdict re-speaks the same target)
		// and asks the conductor to judge the repeat verbatim against it.
		return State{Mode: ModeJudging, Expected: s.Expected}, []Effect{{Kind: EffectJudge, Transcript: in.Text}}
	}
	if s.Mode == ModeCorrecting && in.Kind == KindCommand && in.Command == CommandRepeatTarget {
		return s, []Effect{{Kind: EffectSpeak, Text: s.Expected}}
	}
	if s.Mode == ModeJudging && in.Kind == KindLLMAnswer {
		switch in.Answer.Verdict {
		case VerdictCorrect:
			// WHY: the judge accepted the repeat — the reaction IS the continuation, so the
			// request cycle ends like any correct verdict; a near miss cost one call, not two.
			return endRequestCycle(in.Answer)
		case VerdictWrong:
			// WHY: the judge rejected the repeat — re-speak the SAME target (expected unchanged,
			// never the answer's target or guidance: the learner repeats the sentence they were
			// asked to repeat) and the loop continues in correcting.
			return State{Mode: ModeCorrecting, Expected: s.Expected}, []Effect{{Kind: EffectSpeak, Text: s.Expected}}
		default:
			// WHY: a malformed verdict falls back per ADR 0006 — the request cycle ends; the
			// machine never re-enters correcting on garbage.
			return fallback(in.Answer)
		}
	}
	if s.Mode == ModeListening && in.Kind == KindTranscript {
		return State{Mode: ModeAwaitingLLM}, []Effect{
			{Kind: EffectRequestLLM, Transcript: in.Text},
		}
	}
	if s.Mode == ModeAwaitingLLM && in.Kind == KindLLMAnswer {
		switch in.Answer.Verdict {
		case VerdictWrong:
			if hasContent(in.Answer.Target) {
				// WHY: never a speak effect with empty text — the learner hears the guidance
				// first, then the target, so they always hear what to repeat. Whitespace-only
				// text is not empty and is spoken verbatim; text cleanup belongs to the speech
				// adapter, not to the machine.
				effects := guidanceEffects(in.Answer)
				effects = append(effects, Effect{Kind: EffectSpeak, Text: in.Answer.Target})
				return State{Mode: ModeCorrecting, Expected: in.Answer.Target}, effects
			}
			// WHY: a wrong verdict without a usable target is malformed — unguarded, the
			// correction loop would end on silence or on "?!".
			return fallback(in.Answer)
		case VerdictCorrect:
			// WHY: the target is irrelevant for a correct verdict: never spoken, never kept.
			return endRequestCycle(in.Answer)
		default:
			return fallback(in.Answer)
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
func fallback(a Answer) (State, []Effect) {
	return endRequestCycle(a)
}

// WHY: there is no replying mode — speaking is an effect the session executes. The request cycle
// ends by speaking the mother-tongue guidance (feedback, then scenario), each only when
// non-empty; the practice target is never spoken here, because a correct verdict has nothing to
// repeat.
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
// it from the wire's bilingual payload, so the machine never sees a language code.
func guidanceEffects(a Answer) []Effect {
	effects := []Effect{}
	if a.Feedback != "" {
		effects = append(effects, Effect{Kind: EffectSpeak, Text: a.Feedback})
	}
	if a.Scenario != "" {
		effects = append(effects, Effect{Kind: EffectSpeak, Text: a.Scenario})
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
