// The contract of if-llm is defined here: a streaming chat request with the capability
// constraints, and the structured answer: verdict, corrected target sentence, intent and reply.
package session

import "context"

// LLMRequest is what the session asks the LLM. Transcript is what the learner said. The
// capability constraints and the streaming options come with the LLM milestone.
type LLMRequest struct {
	Transcript string
}

// LLMAnswer is the structured answer of the LLM. The types are plain strings and owned by this
// module: an adapter maps its wire format into them, and the session maps them into the
// conversation machine's input. Verdict is "correct" or "wrong"; anything else is malformed and
// the machine falls back. Target is the corrected sentence, Reply the text for the learner.
type LLMAnswer struct {
	Verdict string
	Target  string
	Reply   string
}

// LLM is the port to the language model. Complete blocks until the answer is complete or ctx is
// done.
type LLM interface {
	Complete(ctx context.Context, req LLMRequest) (LLMAnswer, error)
}
