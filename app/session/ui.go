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
	// WHY: the mother-tongue gloss of the practice sentence — the live test asked for the full
	// translation beside it. Empty on every other event, and on a practice sentence whose answer
	// carried no translation.
	Translation string `json:"translation,omitempty"`
	// WHY: set on a tutor-text event whose text is the mother-tongue side of a sentence the
	// learner has to say from memory; the sentence itself is in no event until it is revealed,
	// apart from its new words.
	Cue bool `json:"cue,omitempty"`
	// WHY: set on the event that shows a hidden sentence after the learner tried it — it is not a
	// sentence to say.
	Revealed bool `json:"revealed,omitempty"`
	// WHY: set on a cue event: the words of the hidden sentence the learner has not met, the one
	// part of it that is shown. No voice says them.
	New []string `json:"new,omitempty"`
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
	// WHY: where the learner stands on the current step, as plain numbers the interface words:
	// the unaided answers counted there, how many were right, and how many are needed before the
	// step can be judged. A configured difficulty is not judged and only says so.
	AnswersRight   int  `json:"answers_right,omitempty"`
	AnswersCounted int  `json:"answers_counted,omitempty"`
	AnswersNeeded  int  `json:"answers_needed,omitempty"`
	Pinned         bool `json:"pinned,omitempty"`
	// WHY: set on the first difficulty event of a run that practises on another step than the
	// last one.
	Moved bool `json:"moved,omitempty"`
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
