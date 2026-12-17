package analysis

import (
	"path/filepath"
	"testing"
)

func corrected(s string) *string { return &s }

// WHY: the matching is the spike's logic, so it is pinned with synthetic transcriptions — no
// whisper, no audio, no cgo. These run in the kit's own `go test ./analysis/`.
func TestClassifyBaseline(t *testing.T) {
	a1 := Sentence{ID: "A1", Spoken: "Ich möchte ein Brot kaufen.", Category: "baseline"}
	if v := Classify(a1, Transcription{Text: "Ich möchte ein Brot kaufen."}); v != VerdictClean {
		t.Errorf("clean baseline = %q, want %q", v, VerdictClean)
	}
	if v := Classify(a1, Transcription{Text: "ich möchte ein brot kaufen"}); v != VerdictClean {
		t.Errorf("case/punctuation variant = %q, want %q", v, VerdictClean)
	}
	if v := Classify(a1, Transcription{Text: "Ich möchte ein Brot, danke."}); v != VerdictOther {
		t.Errorf("rephrased baseline = %q, want %q", v, VerdictOther)
	}
}

func TestClassifyErrorSentence(t *testing.T) {
	b1 := Sentence{ID: "B1", Spoken: "Ich möchte eine Brot kaufen.", Corrected: corrected("Ich möchte ein Brot kaufen."), Category: "article-gender"}
	cases := []struct {
		name string
		text string
		want Verdict
	}{
		{"error preserved", "Ich möchte eine Brot kaufen.", VerdictSurvived},
		{"autocorrected", "Ich möchte ein Brot kaufen.", VerdictMasked},
		{"autocorrected, no period", "Ich möchte ein Brot kaufen", VerdictMasked},
		{"error preserved, lowercase", "ich möchte eine brot kaufen", VerdictSurvived},
		{"neither", "Ich möchte ein Brot.", VerdictOther},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if v := Classify(b1, Transcription{Text: c.text}); v != c.want {
				t.Errorf("Classify(%q) = %q, want %q", c.text, v, c.want)
			}
		})
	}
}

func TestLoadCorpus(t *testing.T) {
	c, err := LoadCorpus(filepath.Join("..", "corpus.json"))
	if err != nil {
		t.Fatalf("LoadCorpus = %v", err)
	}
	if len(c.Sentences) != 13 {
		t.Errorf("sentences = %d, want 13", len(c.Sentences))
	}
	// WHY: the baseline carries no correction; every error sentence does — the shape the
	// classifier and the report both rely on.
	for _, s := range c.Sentences {
		switch s.Category {
		case "baseline":
			if s.Corrected != nil {
				t.Errorf("%s: baseline must have no correction, got %q", s.ID, *s.Corrected)
			}
		default:
			if s.Corrected == nil {
				t.Errorf("%s: error sentence must carry a correction", s.ID)
			}
		}
	}
}

func TestTallyAndShares(t *testing.T) {
	b1 := Sentence{ID: "B1", Spoken: "Ich möchte eine Brot kaufen.", Corrected: corrected("Ich möchte ein Brot kaufen."), Category: "article-gender"}
	a1 := Sentence{ID: "A1", Spoken: "Ich möchte ein Brot kaufen.", Category: "baseline"}
	results := []Result{
		{Sentence: b1, Take: 1, Verdict: VerdictMasked},
		{Sentence: b1, Take: 2, Verdict: VerdictSurvived},
		{Sentence: a1, Take: 1, Verdict: VerdictClean},
	}
	tallies := TallyByCategory(results)
	if len(tallies) != 2 {
		t.Fatalf("tallies = %+v, want two categories", tallies)
	}
	// WHY: corpus order is preserved, so the report is stable across runs.
	if tallies[0].Category != "article-gender" || tallies[1].Category != "baseline" {
		t.Errorf("tally order = %q, %q: want corpus order", tallies[0].Category, tallies[1].Category)
	}
	er := tallies[0]
	if er.Total() != 2 || er.Masked != 1 || er.Survived != 1 {
		t.Errorf("error tally = %+v, want 1 masked + 1 survived of 2", er)
	}
	if got := er.MaskedShare(); got != 0.5 {
		t.Errorf("MaskedShare = %v, want 0.5", got)
	}
	base := tallies[1]
	if got := base.CleanShare(); got != 1 {
		t.Errorf("CleanShare = %v, want 1", base.CleanShare())
	}
}
