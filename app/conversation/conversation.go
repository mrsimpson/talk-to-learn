package conversation

import (
	"strings"
	"unicode"
)

// Mode is the phase a conversation is in.
type Mode string

const (
	// ModeListening: the machine waits for the learner to speak. A fresh conversation starts here.
	ModeListening Mode = "listening"
	// ModeAwaitingLLM: the machine has requested an LLM answer and waits for it.
	ModeAwaitingLLM Mode = "awaiting-llm"
	// ModeCorrecting: the LLM judged the learner's sentence wrong; the learner has to repeat the
	// target sentence, which the state carries as Expected.
	ModeCorrecting Mode = "correcting"
)

// State is the state of a conversation. It is a plain value; Step never modifies it in place.
// Expected is the target sentence the learner has to repeat; it is set in ModeCorrecting.
type State struct {
	Mode     Mode   `json:"mode"`
	Expected string `json:"expected,omitempty"`
}

// New returns the state of a conversation that has just begun.
func New() State {
	return State{Mode: ModeListening}
}

// Kind names what an input is.
type Kind string

const (
	// KindTranscript: the learner said something; Text carries the transcribed sentence.
	KindTranscript Kind = "transcript"
	// KindLLMAnswer: the LLM answered a request.
	KindLLMAnswer Kind = "llm-answer"
	// KindCommand: the learner gave a command.
	KindCommand Kind = "command"
	// KindTimer: a timer the machine asked for has fired.
	KindTimer Kind = "timer"
)

// Verdict is the LLM's judgement of what the learner said.
type Verdict string

const (
	// VerdictWrong: the learner's sentence is wrong; the answer carries the corrected target.
	VerdictWrong Verdict = "wrong"
	// VerdictCorrect: the learner's sentence is right; the machine speaks the reply and returns to listening.
	VerdictCorrect Verdict = "correct"
)

// Command names which command the learner gave, for an input of KindCommand.
type Command string

const (
	// CommandRepeatTarget: the learner asks to hear the target sentence again. In the correcting
	// mode the machine speaks the expected sentence verbatim and changes nothing else. Any other
	// command, including the empty one, is unknown and a no-op.
	CommandRepeatTarget Command = "repeat-target"
)

// Answer is what the LLM answered. The LLM supplies the verdict and the target; the machine
// decides what happens next.
// Target is the corrected sentence the learner has to repeat; Reply is the text for the learner.
type Answer struct {
	Verdict Verdict `json:"verdict"`
	Target  string  `json:"target"`
	Reply   string  `json:"reply"`
}

// Input is something that happened and that the machine reacts to.
// Text is set for KindTranscript, Answer for KindLLMAnswer, Command for KindCommand.
type Input struct {
	Kind    Kind    `json:"kind"`
	Text    string  `json:"text,omitempty"`
	Answer  Answer  `json:"answer"`
	Command Command `json:"command,omitempty"`
}

// EffectKind names what the conductor is asked to do.
type EffectKind string

const (
	// EffectRequestLLM: ask the LLM for an answer to Transcript.
	EffectRequestLLM EffectKind = "request-llm"
	// EffectSpeak: say Text to the learner.
	EffectSpeak EffectKind = "speak"
)

// Effect is something the conductor has to do for the machine.
// Transcript is set for EffectRequestLLM, Text for EffectSpeak.
type Effect struct {
	Kind       EffectKind `json:"kind"`
	Transcript string     `json:"transcript,omitempty"`
	Text       string     `json:"text,omitempty"`
}

// Step is the conversation machine: from a state and an input it returns the new state and the
// effects the conductor has to execute. It is pure: same state and input, same result; the input
// state is not modified.
//
// A transcript in the listening mode requests the LLM and waits for the answer.
// An LLM answer with the verdict wrong and a usable target, while the machine awaits the LLM,
// enters the correcting mode with the answer's target as the expected sentence. A target is usable
// if it is not empty after normalization. The learner hears the reply first, then the target
// sentence, so that they always hear what to repeat; the reply is not kept in the state. An empty
// reply is not spoken: the effects are then the target sentence only.
// A malformed LLM answer in the awaiting mode is an empty or unknown verdict, or the verdict wrong
// with an unusable target. It falls back (ADR 0006): the machine returns to the listening mode
// with no expected sentence and speaks the reply only, or does nothing if the reply is empty. The
// target is ignored, there is no verdict and no capability update, and the correcting mode is not
// entered; so the correcting mode can assume that the expected sentence is not empty after
// normalization.
// An LLM answer with the verdict correct, while the machine awaits the LLM, ends the request
// cycle: the machine returns to the listening mode with no expected sentence and speaks the reply
// only, or does nothing if the reply is empty. The target is ignored, whether it is empty or not.
// So every verdict shape is handled (wrong: correcting or fallback; correct: reply or nothing;
// unknown or empty: fallback), and the machine is never stuck in the awaiting mode after an LLM
// answer. In the correcting mode an LLM answer, whatever its verdict, changes nothing: the LLM can
// never end or change the loop.
// A transcript in the correcting mode is the repeat check, decided by rules inside the machine:
// the LLM is not asked and can never end the loop. If the transcript matches the expected sentence
// after normalization, the machine returns to the listening mode with the expected sentence
// cleared and no effects. Otherwise the state stays as it is, including the expected sentence, and
// the machine asks to speak the expected sentence again, never the learner's transcript.
// The normalization is language-neutral and applies to both sides: case folding, dropping
// punctuation and symbols, collapsing whitespace. Language-specific rules (umlaut transliteration,
// Unicode normalization forms) are deferred to language packs.
// The command repeat-target in the correcting mode re-speaks the expected sentence verbatim, with
// no normalization, and the state stays as it is, including the expected sentence. An unknown or
// empty command, and repeat-target in any other mode, is a no-op.
// Every other combination of mode and input kind is not handled yet: the state stays as it is
// and there are no effects, so an input the machine does not know never corrupts the state.
// "No effects" is always the empty list, never nil, so that equal results compare equal.
// The machine never emits a speak effect with empty text, on any path: an empty reply ("") is
// dropped. A whitespace-only reply is not empty and is spoken verbatim; text cleanup belongs to
// the speech adapter, not to the machine.
func Step(s State, in Input) (State, []Effect) {
	if s.Mode == ModeCorrecting && in.Kind == KindTranscript {
		if normalize(in.Text) == normalize(s.Expected) {
			return New(), []Effect{}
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
			if normalize(in.Answer.Target) != "" {
				// The reply is spoken first, unless it is empty: no speak effect with empty text.
				effects := []Effect{}
				if in.Answer.Reply != "" {
					effects = append(effects, Effect{Kind: EffectSpeak, Text: in.Answer.Reply})
				}
				effects = append(effects, Effect{Kind: EffectSpeak, Text: in.Answer.Target})
				return State{Mode: ModeCorrecting, Expected: in.Answer.Target}, effects
			}
			// A wrong verdict without a usable target is malformed.
			return fallback(in.Answer)
		case VerdictCorrect:
			// The target is irrelevant for this verdict: never spoken, never kept.
			return endRequestCycle(in.Answer.Reply)
		default:
			return fallback(in.Answer)
		}
	}
	return s, []Effect{}
}

// fallback is the defined reaction to a malformed LLM answer (ADR 0006): the request cycle ends,
// the machine returns to listening, and only the reply is spoken. The target is ignored; there is
// no verdict, no capability update, and the correcting mode is not entered. An empty reply leaves
// nothing to speak, so the effects are the empty list.
func fallback(a Answer) (State, []Effect) {
	return endRequestCycle(a.Reply)
}

// endRequestCycle returns the machine to listening with no expected sentence and speaks only the
// reply. There is no replying mode: speaking is an effect the session executes. An empty reply
// leaves nothing to speak, so the effects are the empty list, never nil.
func endRequestCycle(reply string) (State, []Effect) {
	if reply == "" {
		return New(), []Effect{}
	}
	return New(), []Effect{{Kind: EffectSpeak, Text: reply}}
}

// normalize reduces a sentence to what the repeat check compares: lower case, without punctuation
// and symbols, with single spaces and no leading or trailing whitespace. It is language-neutral
// on purpose; it neither transliterates nor changes Unicode normalization forms.
func normalize(text string) string {
	kept := strings.Map(func(r rune) rune {
		if unicode.IsPunct(r) || unicode.IsSymbol(r) {
			return -1
		}
		return r
	}, strings.ToLower(text))
	return strings.Join(strings.Fields(kept), " ")
}
