package voice

// WHY: the output-side sentence splitter (chapter 5, ADR 0003) — a tutor utterance becomes its
// sentences so playback can start with the first one. A terminator is . ! ? followed by whitespace
// or the end: consecutive terminators ("...") and closing quotes stay with the sentence, and a
// decimal point between digits ("3.5") is not a terminator. Abbreviations ("z. B.") are not
// guarded — a split there only costs a breath, and the full rule set is M9's language pack.
func SplitSentences(text string) []string {
	// WHY: red phase — the contract is pinned; the implementation lands in the green phase.
	return nil
}
