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
