package session

import "context"

// WHY: the wire vocabulary OpenAI-compatible endpoints share — the conductor logs exchanges in
// these roles and the adapter maps them onto the wire unchanged.
const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
)

type Message struct {
	Role    string
	Content string
}

type LLMRequest struct {
	// WHY: unbounded — a deliberate debt: the log is bounded once S2 measures the token cost
	// of a growing history, not before.
	History    []Message
	Transcript string
	// WHY: set only when the conductor asks the LLM to judge a repetition — the correction loop's
	// near-miss path. Transcript is then the repeat and Target the sentence it must repeat, and the
	// adapter judges with the lenient repeat prompt instead of conducting the scenario. Empty for a
	// normal turn, where the adapter carries History and judges and conducts with the scenario
	// prompt. Reusing Complete (not a second port method) keeps the timeout wrapper and the single
	// scripted request queue working for both.
	Target string
}

// WHY: plain strings owned by this module — an adapter maps its wire format in, the session
// maps into the machine's input. Anything but "correct" or "wrong" is malformed and the machine
// falls back.
type LLMAnswer struct {
	Verdict string
	Target  string
	Reply   string
}

type LLM interface {
	Complete(ctx context.Context, req LLMRequest) (LLMAnswer, error)
}
