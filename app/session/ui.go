package session

import "context"

type EventKind string

const (
	KindTranscript EventKind = "transcript"
	KindState      EventKind = "state"
	KindTiming     EventKind = "timing"
	KindTutorText  EventKind = "tutor-text"
	KindDropped    EventKind = "dropped"
	KindFailure    EventKind = "failure"
	// WHY: the capability model's current difficulty target — emitted when the profile loads and
	// again whenever demonstrated evidence grew it, so the interface can show the adaptation.
	KindDifficulty EventKind = "difficulty"
	// WHY: the whole list of expressions the learner has met, newest first — sent when the learner
	// asks for it and whenever it grew.
	KindExpressions EventKind = "expressions"
)

type Stage string

const (
	StageListen Stage = "listen"
	StageLLM    Stage = "llm"
	StageSpeak  Stage = "speak"
)

// WHY: the reasons are part of the wire vocabulary — a client may switch on them.
const (
	ReasonUnknownCommand = "unknown-command"
	ReasonNothingSpoken  = "nothing-spoken"
)

// WHY: the JSON encoding is the language-neutral contract. duration_ms is never omitted, so a
// client never has to read "missing" as "zero" — and it is meaningful only on timing events;
// on other kinds a reader must ignore it.
type Event struct {
	Kind       EventKind `json:"kind"`
	Text       string    `json:"text,omitempty"`
	Mode       string    `json:"mode,omitempty"`
	Stage      Stage     `json:"stage,omitempty"`
	DurationMS int64     `json:"duration_ms"`
	Reason     string    `json:"reason,omitempty"`
	// WHY: set on a tutor-text event whose text is the practice sentence — the one the learner
	// must say — so a client can surface it as the distinct "say this" line. Guidance text
	// leaves it false.
	Practice bool `json:"practice,omitempty"`
	// WHY: set on a tutor-text event that is the partner's line: target language like the practice
	// sentence, but said to the learner, not by them.
	Partner bool `json:"partner,omitempty"`
	// WHY: the mother-tongue meaning of the practice sentence or of the partner's line, empty when
	// the answer carried none. The partner's one is help: a client shows it on request.
	Translation string `json:"translation,omitempty"`
	// WHY: the building blocks of the practice sentence with their meaning, as the LLM cut them, so
	// a client can offer them one step before the full translation. Omitted when there are none.
	Parts []Part `json:"parts,omitempty"`
	// WHY: meaningful only on an expressions event, where a missing list is an empty one.
	Expressions []Part `json:"expressions,omitempty"`
	// WHY: the difficulty event's own fields — the current target the adaptation loop checks
	// replies against. Meaningful only on a difficulty event; a reader switches on the kind first.
	Level            string `json:"level,omitempty"`
	MaxSentenceWords int    `json:"max_sentence_words,omitempty"`
	KnownWords       int    `json:"known_words,omitempty"`
	// WHY: the learned vocabulary itself — the words the learner has demonstrated — so the
	// interface shows what the capability model holds, not merely its size (the nerd-level TUI's
	// panel renders it). Empty until a demonstration grows it, and an empty vocabulary omits the
	// key, so the status-only readers see no change.
	Words []string `json:"words,omitempty"`
}

type Part struct {
	Text    string `json:"text"`
	Meaning string `json:"meaning"`
	// WHY: how often the learner met it — only in the list, never on a sentence's own parts.
	Met int `json:"met,omitempty"`
}

// WHY: the session calls Publish synchronously — a listener that blocks for long stalls the
// conductor.
type Listener interface {
	Publish(Event)
}

// WHY: a plain interface — no channels and no func fields, so the transport stays out of the
// contract (ADR 0001 §6); the composition root wires the real sink.
type CommandSink interface {
	Send(ctx context.Context, c Command) error
}
