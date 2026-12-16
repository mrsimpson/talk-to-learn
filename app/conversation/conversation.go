package conversation

// Mode is the phase a conversation is in.
type Mode string

const (
	// ModeListening: the machine waits for the learner to speak. A fresh conversation starts here.
	ModeListening Mode = "listening"
	// ModeAwaitingLLM: the machine has requested an LLM answer and waits for it.
	ModeAwaitingLLM Mode = "awaiting-llm"
)

// State is the state of a conversation. It is a plain value; Step never modifies it in place.
type State struct {
	Mode Mode `json:"mode"`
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

// Input is something that happened and that the machine reacts to.
// Text is set for KindTranscript.
type Input struct {
	Kind Kind   `json:"kind"`
	Text string `json:"text,omitempty"`
}

// EffectKind names what the conductor is asked to do.
type EffectKind string

const (
	// EffectRequestLLM: ask the LLM for an answer to Transcript.
	EffectRequestLLM EffectKind = "request-llm"
)

// Effect is something the conductor has to do for the machine.
// Transcript is set for EffectRequestLLM.
type Effect struct {
	Kind       EffectKind `json:"kind"`
	Transcript string     `json:"transcript,omitempty"`
}

// Step is the conversation machine: from a state and an input it returns the new state and the
// effects the conductor has to execute. It is pure: same state and input, same result; the input
// state is not modified.
//
// A transcript in the listening mode requests the LLM and waits for the answer.
// Every other combination of mode and input kind is not handled yet: the state stays as it is
// and there are no effects, so an input the machine does not know never corrupts the state.
// "No effects" is always the empty list, never nil, so that equal results compare equal.
func Step(s State, in Input) (State, []Effect) {
	if s.Mode == ModeListening && in.Kind == KindTranscript {
		return State{Mode: ModeAwaitingLLM}, []Effect{
			{Kind: EffectRequestLLM, Transcript: in.Text},
		}
	}
	return s, []Effect{}
}
