package analysis

import (
	"strings"
	"unicode"
)

// Word is one transcribed word with whisper's confidence (the token probability). Confidences are
// carried for the exit decision — confidence-gated word matching in the correction loop — even
// though the verdict itself is text-level.
type Word struct {
	Text       string
	Confidence float32
}

// Transcription is what whisper made of one take.
type Transcription struct {
	Text  string
	Words []Word
}

// Verdict is how one take's transcription relates to the ground truth.
type Verdict string

const (
	// VerdictClean: a baseline sentence (group A) whisper got right.
	VerdictClean Verdict = "clean"
	// VerdictSurvived: the learner's error came through — whisper preserved the wrong German.
	VerdictSurvived Verdict = "survived"
	// VerdictMasked: whisper autocorrected the error to correct German — the risk S1 measures.
	VerdictMasked Verdict = "masked"
	// VerdictOther: whisper produced neither — worth a human look; the report shows the text.
	VerdictOther Verdict = "other"
)

// WHY: a verdict must not hinge on whisper's own casing and punctuation, so both sides reduce to
// letters, digits and single spaces before comparing.
func normalize(s string) string {
	var b strings.Builder
	space := true
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			space = false
		} else if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

// Classify decides one take's verdict. The comparison is on the CANONICAL form — case,
// punctuation, number words and benign variants folded — so "gerne" vs "gern" or "21" vs
// "einundzwanzig" no longer misfile a real verdict as "other". A transcription that is neither
// the spoken nor the corrected sentence is "other", surfaced for a human look.
func Classify(s Sentence, t Transcription) Verdict {
	got := canonical(t.Text)
	if s.Corrected == nil {
		if got == canonical(s.Spoken) {
			return VerdictClean
		}
		return VerdictOther
	}
	switch got {
	case canonical(*s.Corrected):
		return VerdictMasked
	case canonical(s.Spoken):
		return VerdictSurvived
	default:
		return VerdictOther
	}
}

// Result is one take's analysis, for the report.
type Result struct {
	Sentence Sentence
	Take     int
	Verdict  Verdict
	Text     string
	Words    []Word
}

// Tally counts the verdicts of every take in one category.
type Tally struct {
	Category string
	Clean    int
	Survived int
	Masked   int
	Other    int
}

// Total is every take in the category.
func (t Tally) Total() int { return t.Clean + t.Survived + t.Masked + t.Other }

// WHY: the masking rate is the share of an error category's takes that whisper turned into
// correct German — the number the spike exists to produce. The baseline has no masking; its
// Clean share answers the quieter question, "does whisper preserve correct German at all".
func (t Tally) MaskedShare() float64 {
	if t.Total() == 0 {
		return 0
	}
	return float64(t.Masked) / float64(t.Total())
}

// CleanShare is the baseline's share whisper got right.
func (t Tally) CleanShare() float64 {
	if t.Total() == 0 {
		return 0
	}
	return float64(t.Clean) / float64(t.Total())
}

// TallyByCategory groups results by category, preserving the corpus order for a stable report.
func TallyByCategory(results []Result) []Tally {
	var order []string
	byCat := map[string]*Tally{}
	for _, r := range results {
		cat := r.Sentence.Category
		t, ok := byCat[cat]
		if !ok {
			t = &Tally{Category: cat}
			byCat[cat] = t
			order = append(order, cat)
		}
		switch r.Verdict {
		case VerdictClean:
			t.Clean++
		case VerdictSurvived:
			t.Survived++
		case VerdictMasked:
			t.Masked++
		case VerdictOther:
			t.Other++
		}
	}
	out := make([]Tally, 0, len(order))
	for _, cat := range order {
		out = append(out, *byCat[cat])
	}
	return out
}
