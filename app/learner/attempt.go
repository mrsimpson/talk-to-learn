package learner

type Outcome string

const (
	OutcomeCorrect Outcome = "correct"
	OutcomeWrong   Outcome = "wrong"
)

type Support string

const (
	SupportShown Support = "shown"
	SupportCued  Support = "cued"
)

type Category string

const (
	CategoryWordChoice   Category = "word-choice"
	CategoryMissingWord  Category = "missing-word"
	CategoryExtraWord    Category = "extra-word"
	CategoryWordOrder    Category = "word-order"
	CategoryAgreement    Category = "agreement"
	CategoryVerbForm     Category = "verb-form"
	CategoryNounForm     Category = "noun-form"
	CategoryFunctionWord Category = "function-word"
	CategoryMeaning      Category = "meaning"
	// WHY: the judge's doubt that the error is the learner's at all — the speech recognizer may
	// have produced it, so such an attempt is evidence of nothing.
	CategoryLikelyTranscription Category = "likely-transcription"
	CategoryOther               Category = "other"
)

// WHY: one record per first attempt at a practice sentence, kept as the log the difficulty is
// replayed from. The rung is the one practised at that moment, so a replay follows what the
// learner was given even if the numbers of the model change later. A pinned record says the
// configuration fixed the difficulty; it needs no outcome to say so.
type Attempt struct {
	Run      string   `json:"run"`
	Outcome  Outcome  `json:"outcome,omitempty"`
	Support  Support  `json:"support,omitempty"`
	Category Category `json:"category,omitempty"`
	Rung     Rung     `json:"rung"`
	Pinned   bool     `json:"pinned,omitempty"`
}

// WHY: in doubt, do not count — anything missing or unknown in outcome or support is unscored.
// The category only chooses a focus, so a wrong attempt without one still counts: dropping it
// would raise the success rate on exactly the answers that were wrong.
func (a Attempt) scored() bool {
	if a.Outcome != OutcomeCorrect && a.Outcome != OutcomeWrong {
		return false
	}
	if a.Support != SupportShown && a.Support != SupportCued {
		return false
	}
	return a.Outcome != OutcomeWrong || a.Category != CategoryLikelyTranscription
}
