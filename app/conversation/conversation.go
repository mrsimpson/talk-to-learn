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

type Answer struct {
	Verdict Verdict `json:"verdict"`
	Target  string  `json:"target"`
	Reply   string  `json:"reply"`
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
		// WHY: the repeat check is decided by rules inside the machine; the LLM is never
		// asked, so it can never end or change the loop. Only a normalized match leaves the
		// loop; a mismatch re-speaks the target, never the learner's transcript.
		if normalize(in.Text) == normalize(s.Expected) {
			// WHY: a correct repetition still ends the correcting loop here, by rule — the
			// exit is never an LLM decision — but it must not end the conversation in
			// silence either: the request is a fresh turn carrying the verified repetition
			// verbatim, so the tutor can react and continue the scenario.
			return State{Mode: ModeAwaitingLLM}, []Effect{{Kind: EffectRequestLLM, Transcript: in.Text}}
		}
		return s, []Effect{{Kind: EffectSpeak, Text: s.Expected}}
	}
	if s.Mode == ModeCorrecting && in.Kind == KindCommand && in.Command == CommandRepeatTarget {
		return s, []Effect{{Kind: EffectSpeak, Text: s.Expected}}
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
				// WHY: never a speak effect with empty text — the learner hears the reply
				// first, then the target, so they always hear what to repeat. A
				// whitespace-only reply is not empty and is spoken verbatim; text cleanup
				// belongs to the speech adapter, not to the machine.
				effects := []Effect{}
				if in.Answer.Reply != "" {
					effects = append(effects, Effect{Kind: EffectSpeak, Text: in.Answer.Reply})
				}
				effects = append(effects, Effect{Kind: EffectSpeak, Text: in.Answer.Target})
				return State{Mode: ModeCorrecting, Expected: in.Answer.Target}, effects
			}
			// WHY: a wrong verdict without a usable target is malformed — unguarded, the
			// correction loop would end on silence or on "?!".
			return fallback(in.Answer)
		case VerdictCorrect:
			// WHY: the target is irrelevant for a correct verdict: never spoken, never kept.
			return endRequestCycle(in.Answer.Reply)
		default:
			return fallback(in.Answer)
		}
	}
	// WHY: the catch-all holds the invariant: an LLM answer of any verdict arriving in
	// correcting changes nothing, so the loop's exit is decided only by the deterministic
	// repeat check above; any other unhandled input likewise never corrupts the state.
	return s, []Effect{}
}

// WHY: the malformed fallback (ADR 0006) — the request cycle ends, the target is ignored, there
// is no verdict and no capability update — so the correcting mode can assume the expected
// sentence has repeatable words.
func fallback(a Answer) (State, []Effect) {
	return endRequestCycle(a.Reply)
}

// WHY: there is no replying mode — speaking is an effect the session executes.
func endRequestCycle(reply string) (State, []Effect) {
	if reply == "" {
		return New(), []Effect{}
	}
	return New(), []Effect{{Kind: EffectSpeak, Text: reply}}
}

// WHY: language-neutral on purpose — case folding, whitespace collapsed, applied to both sides
// of the repeat check. Punctuation and symbols are dropped EXCEPT the question mark: the question
// mark is audible (interrogative intonation), so a question and the same words as a statement are
// different repetitions and must not auto-match. Commas, periods, exclamation marks and the rest
// are the transcript's punctuation convention — never a sound the learner produced — so they are
// dropped. Language-specific rules (umlaut transliteration, Unicode normalization forms) come from
// language packs as data, never from the machine.
func normalize(text string) string {
	kept := strings.Map(func(r rune) rune {
		if r == '?' {
			return r
		}
		if unicode.IsPunct(r) || unicode.IsSymbol(r) {
			return -1
		}
		return r
	}, strings.ToLower(text))
	return strings.Join(strings.Fields(kept), " ")
}

// WHY: a wrong verdict is only usable when the target gives the learner a sentence to repeat — at
// least one letter or digit. This is deliberately NOT "normalize != empty": normalize keeps the
// question mark, so a punctuation-only target like "?!" would normalize to "?" and slip through,
// while a lone "?" is still nothing to repeat. Checking for words is robust to whatever
// normalization the repeat check uses.
func hasContent(text string) bool {
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}
