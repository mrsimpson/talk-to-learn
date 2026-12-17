package analysis

import "testing"

// WHY: the first S1 run misfiled benign surface differences as "other" — "gerne" for "gern",
// "21" for "einundzwanzig" — and even hid B2's real correction behind "gerne". These pin the
// canonicalization that fixes it, against the exact cases the run produced.
func TestNumberWordValue(t *testing.T) {
	cases := []struct {
		tok  string
		want int
		ok   bool
	}{
		{"einundzwanzig", 21, true},
		{"zwanzig", 20, true},
		{"dreißig", 30, true},
		{"zwölf", 12, true},
		{"hundert", 100, true},
		{"eins", 1, true},
		{"drei", 3, true},
		{"neunundneunzig", 99, true},
		// The article "ein"/"eine" must NOT become a number — every "ein Brot" depends on it.
		{"ein", 0, false},
		{"eine", 0, false},
		{"einen", 0, false},
		// Words that merely contain "und" stay words.
		{"undeutlich", 0, false},
		{"bund", 0, false},
	}
	for _, c := range cases {
		if v, ok := numberWordValue(c.tok); v != c.want || ok != c.ok {
			t.Errorf("numberWordValue(%q) = (%d, %v), want (%d, %v)", c.tok, v, ok, c.want, c.ok)
		}
	}
}

func TestNormalizeNumbersLeavesArticlesAlone(t *testing.T) {
	// WHY: the conversion must reach the number and nothing else — "einundzwanzig" becomes 21,
	// while the articles in "ein Brot" and the digit "21" pass through untouched.
	if got := normalizeNumbers("ich habe einundzwanzig jahre"); got != "ich habe 21 jahre" {
		t.Errorf("normalizeNumbers = %q, want %q", got, "ich habe 21 jahre")
	}
	if got := normalizeNumbers("ich möchte ein brot kaufen"); got != "ich möchte ein brot kaufen" {
		t.Errorf("normalizeNumbers corrupts the article: %q", got)
	}
	if got := normalizeNumbers("ich habe 21 jahre"); got != "ich habe 21 jahre" {
		t.Errorf("normalizeNumbers changes a digit: %q", got)
	}
}

func TestApplyVariants(t *testing.T) {
	if got := applyVariants("ich hätte gerne einen kaffee"); got != "ich hätte gern einen kaffee" {
		t.Errorf("applyVariants = %q, want gerne→gern", got)
	}
}

// WHY: the verdicts the first run got wrong, now right — each is a real take from the S1 run
// with its real transcription, checked against the corpus ground truth.
func TestClassifyOnTheFirstRunsRealCases(t *testing.T) {
	corpus := map[string]Sentence{
		"A3": {ID: "A3", Spoken: "Ich hätte gern einen Kaffee, bitte.", Category: "baseline"},
		"B2": {ID: "B2", Spoken: "Ich hätte gern ein Kaffee, bitte.", Corrected: corrected("Ich hätte gern einen Kaffee, bitte."), Category: "article-case"},
		"B5": {ID: "B5", Spoken: "Ich habe einundzwanzig Jahre.", Corrected: corrected("Ich bin einundzwanzig Jahre alt."), Category: "construction"},
		"B6": {ID: "B6", Spoken: "Er haben einen Bruder.", Corrected: corrected("Er hat einen Bruder."), Category: "conjugation"},
	}
	cases := []struct {
		name string
		id   string
		text string
		want Verdict
	}{
		{"A3 gerne is a benign variant, not an error", "A3", "Ich hätte gerne einen Kaffee, bitte.", VerdictClean},
		{"B2 whisper fixed ein→einen: masked, despite gerne", "B2", "Ich hätte gerne einen Kaffee, bitte.", VerdictMasked},
		{"B5 the habe error survived; 21 is a benign number form", "B5", "Ich habe 21 Jahre.", VerdictSurvived},
		{"B6 take1 genuinely mis-said the sentence", "B6", "Ihr habt einen Bruder.", VerdictOther},
		{"B6 take2 preserved the error", "B6", "Er haben einen Bruder.", VerdictSurvived},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := corpus[c.id]
			if v := Classify(s, Transcription{Text: c.text}); v != c.want {
				t.Errorf("Classify(%q) = %q, want %q", c.text, v, c.want)
			}
		})
	}
}
