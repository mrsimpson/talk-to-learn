package session

import "context"

type LLMRequest struct {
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
