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
	// WHY: the difficulty constraints stamped by the conductor on every scenario request — the
	// session-owned representation of the learner's capability model, so the adapter can constrain
	// the reply without importing the learner package. Zero on the judge request: a repeat is
	// judged against the target it was given, never against the learner's difficulty.
	Difficulty Difficulty
	// WHY: the adaptation loop's bounded regeneration — the practice sentence the previous attempt
	// produced and the difficulty check rejected. Non-empty turns this scenario request into a
	// regeneration: the adapter tells the model to replace that sentence with one within the
	// difficulty target. Empty on every first attempt and on the judge request.
	RejectedTarget string
	// WHY: the sentence the learner was asked to say from memory, when the current transcript
	// answers it: they saw only its mother-tongue side, so the model must accept any correct
	// wording of the same meaning. Empty otherwise.
	Recall string
	// WHY: the kind of form the learner should get a reason to use, as the learner model names
	// it. Empty is none; a judge request has none.
	Focus string
}

// WHY: the learner's difficulty constraints in the form the LLM adapter reads — derived from the
// stored profile by the session, which owns the conversion because the adapter may not import the
// learner package (the LLM adapters require if-llm only). The learned vocabulary is deliberately
// not here: it left the prompt for a file beside the database, so the adapter needs the two
// stable knobs only.
type Difficulty struct {
	Level            string
	MaxSentenceWords int
}

// WHY: one text field in both languages of the locked pair, resolved by the adapter from the
// wire's language-keyed map — the conductor and the machine never see a language code, only the
// two roles. MotherTongue is the instruction language (the tutor speaks it); Target is the
// language being learned (the practice sentence). Either side is empty when the answer has
// nothing to say in that language.
type BilingualText struct {
	MotherTongue string
	Target       string
}

// WHY: the instruction layer, in the mother tongue. Feedback is the reaction to the learner's
// last utterance; Scenario is the situation narration. Both are carried bilingually so a client
// may visualize both, but the conductor speaks the mother-tongue side.
type Guidance struct {
	Feedback BilingualText
	Scenario BilingualText
}

// WHY: the practice layer. Full is the practice sentence in both languages — its Target side is
// the sentence the learner must repeat, which the conductor projects into the machine's expected
// sentence. Parts are word-or-phrase glosses of that sentence, the evidence the capability model
// will read; the machine never sees them.
type Translation struct {
	Full  BilingualText
	Parts []BilingualText
}

// WHY: the structured answer the LLM port returns — the wire's nested payload with the language
// keys already resolved into roles. Anything but "correct" or "wrong" as the verdict is malformed
// and the machine falls back; the adapter never judges it.
type LLMAnswer struct {
	Verdict     string
	Guidance    Guidance
	Translation Translation
	// WHY: whether the learner tried a practice sentence or asked something, and the kind of the
	// main error. Both empty when the answer does not say, which means "not scored".
	Utterance     string
	ErrorCategory string
}

type LLM interface {
	Complete(ctx context.Context, req LLMRequest) (LLMAnswer, error)
}
