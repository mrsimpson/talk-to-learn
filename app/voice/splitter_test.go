package voice_test

// WHY: the voice block owns the output-side sentence splitter (chapter 5): a tutor utterance is
// split into sentences so playback starts with the first synthesized sentence (ADR 0003) — the
// learner never waits for the whole reply to be synthesized. Pure logic over fixed strings.

import (
	"reflect"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/voice"
)

func TestSplitSentences(t *testing.T) {
	cases := []struct {
		name string
		text string
		want []string
	}{
		{"two sentences keep their punctuation", "Fast richtig. Ich gehe nach Hause.", []string{"Fast richtig.", "Ich gehe nach Hause."}},
		{"exclamation and question are terminators", "Sehr gut! Genau richtig?", []string{"Sehr gut!", "Genau richtig?"}},
		{"a decimal point is not a sentence end", "Das Brot kostet 3.5 Euro.", []string{"Das Brot kostet 3.5 Euro."}},
		{"a text without a terminator stays whole", "Kein Satzende hier", []string{"Kein Satzende hier"}},
		{"empty speaks nothing", "", nil},
		{"whitespace speaks nothing", "   \n ", nil},
		{"repeated terminators stay with the sentence", "Warte... OK?", []string{"Warte...", "OK?"}},
		{"surrounding whitespace is trimmed", "  Hallo.  ", []string{"Hallo."}},
		{"a closing quote keeps its sentence whole", "Er sagte: „Ich komme.\"", []string{"Er sagte: „Ich komme.\""}},
		{"a newline separates like whitespace", "Fast richtig.\nIch gehe nach Hause.", []string{"Fast richtig.", "Ich gehe nach Hause."}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := voice.SplitSentences(c.text)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("SplitSentences(%q) = %q, want %q", c.text, got, c.want)
			}
		})
	}
}
