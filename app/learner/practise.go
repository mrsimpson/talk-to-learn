package learner

// WHY: the configuration wins, and it pins the difficulty: a configured level or cap is practised
// as written, on the ladder or not, and the value not configured stays what the learner had — the
// stored one on an empty log, the pair of the last configured run, or else the replayed step.
// Without any configuration the pair is a step of the ladder.
func Practise(stored, configured Rung, log []Attempt) (Rung, bool) {
	if configured.Level == "" && configured.MaxSentenceWords <= 0 {
		return Replay(stored, log).Rung, false
	}
	practised := stored
	if n := len(log); n > 0 {
		practised = log[n-1].Rung
		if !log[n-1].Pinned {
			practised = Replay(stored, log).Rung
		}
	}
	if configured.Level != "" {
		practised.Level = configured.Level
	}
	if configured.MaxSentenceWords > 0 {
		practised.MaxSentenceWords = configured.MaxSentenceWords
	}
	if practised.Level == "" {
		practised.Level = defaultLevel
	}
	if practised.MaxSentenceWords <= 0 {
		practised.MaxSentenceWords = defaultMaxSentenceWords
	}
	return practised, true
}
