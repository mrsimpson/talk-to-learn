package learner

import (
	"encoding/json"
	"math"
	"os"
	"reflect"
	"slices"
	"strconv"
	"testing"
)

type attemptBatch struct {
	Count    int      `json:"count"`
	Outcome  Outcome  `json:"outcome"`
	Support  Support  `json:"support"`
	Category Category `json:"category"`
	Pinned   bool     `json:"pinned"`
}

func expand(run string, rung Rung, repeat int, batches []attemptBatch) []Attempt {
	var attempts []Attempt
	for range max(repeat, 1) {
		for _, b := range batches {
			for range b.Count {
				attempts = append(attempts, Attempt{Run: run, Outcome: b.Outcome, Support: b.Support, Category: b.Category, Rung: rung, Pinned: b.Pinned})
			}
		}
	}
	return attempts
}

func readVector(t *testing.T, path string, into any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read test vector: %v", err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatalf("decode test vector: %v", err)
	}
}

func TestLadderAndNearestRung(t *testing.T) {
	var v struct {
		Ladder  []Rung `json:"ladder"`
		Nearest []struct {
			Name   string `json:"name"`
			Stored Rung   `json:"stored"`
			Rung   Rung   `json:"rung"`
		} `json:"nearest"`
	}
	readVector(t, "testdata/ladder.json", &v)

	if got := Ladder(); !reflect.DeepEqual(got, v.Ladder) {
		t.Errorf("ladder = %+v, want %+v", got, v.Ladder)
	}
	if len(v.Nearest) == 0 {
		t.Fatal("test vector has no cases")
	}
	for _, c := range v.Nearest {
		t.Run(c.Name, func(t *testing.T) {
			if got := NearestRung(c.Stored); got != c.Rung {
				t.Errorf("NearestRung(%+v) = %+v, want %+v", c.Stored, got, c.Rung)
			}
		})
	}
}

// WHY: a caller that changes the returned slice must not move every later learner.
func TestLadderIsACopy(t *testing.T) {
	Ladder()[0].MaxSentenceWords = 99
	if got := Ladder()[0].MaxSentenceWords; got != 4 {
		t.Errorf("first rung cap = %d after a caller wrote to the ladder, want 4", got)
	}
}

func TestReplayTheAttemptLog(t *testing.T) {
	var v struct {
		Cases []struct {
			Name  string `json:"name"`
			Start Rung   `json:"start"`
			Runs  []struct {
				Rung    Rung           `json:"rung"`
				Repeat  int            `json:"repeat"`
				Batches []attemptBatch `json:"batches"`
			} `json:"runs"`
			Expected Progress `json:"expected"`
		} `json:"cases"`
	}
	readVector(t, "testdata/progress_replay.json", &v)
	if len(v.Cases) == 0 {
		t.Fatal("test vector has no cases")
	}

	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			var log []Attempt
			for i, r := range c.Runs {
				log = append(log, expand(strconv.Itoa(i), r.Rung, r.Repeat, r.Batches)...)
			}
			before := append([]Attempt(nil), log...)

			got := Replay(c.Start, log)

			if math.Abs(got.Rate-c.Expected.Rate) > 1e-4 {
				t.Errorf("rate = %.4f, want %.4f", got.Rate, c.Expected.Rate)
			}
			counted := got
			counted.Rate = c.Expected.Rate
			if counted != c.Expected {
				t.Errorf("progress = %+v, want %+v", got, c.Expected)
			}
			if again := Replay(c.Start, log); again != got {
				t.Errorf("replay is not reproducible: %+v vs %+v", got, again)
			}
			if !reflect.DeepEqual(log, before) {
				t.Error("replay modified the log")
			}
		})
	}
}

func TestFocusCategory(t *testing.T) {
	var v struct {
		Cases []struct {
			Name     string         `json:"name"`
			Batches  []attemptBatch `json:"batches"`
			Expected Category       `json:"expected"`
		} `json:"cases"`
	}
	readVector(t, "testdata/progress_focus.json", &v)
	if len(v.Cases) == 0 {
		t.Fatal("test vector has no cases")
	}

	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			log := expand("run", Rung{Level: "A1", MaxSentenceWords: 6}, 1, c.Batches)
			if got := Focus(log); got != c.Expected {
				t.Errorf("Focus = %q, want %q", got, c.Expected)
			}
		})
	}
}

func TestPractisedRung(t *testing.T) {
	var v struct {
		Cases []struct {
			Name       string    `json:"name"`
			Stored     Rung      `json:"stored"`
			Configured Rung      `json:"configured"`
			Log        []Attempt `json:"log"`
			Rung       Rung      `json:"rung"`
			Pinned     bool      `json:"pinned"`
		} `json:"cases"`
	}
	readVector(t, "testdata/practised_rung.json", &v)
	if len(v.Cases) == 0 {
		t.Fatal("test vector has no cases")
	}

	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			rung, pinned := Practise(c.Stored, c.Configured, c.Log)
			if rung != c.Rung || pinned != c.Pinned {
				t.Errorf("Practise = %+v pinned %v, want %+v pinned %v", rung, pinned, c.Rung, c.Pinned)
			}
		})
	}
}

func TestRecallable(t *testing.T) {
	var v struct {
		Cases []struct {
			Name       string   `json:"name"`
			Sentence   string   `json:"sentence"`
			Known      []string `json:"known"`
			New        []string `json:"new"`
			Recallable bool     `json:"recallable"`
		} `json:"cases"`
	}
	readVector(t, "testdata/recall.json", &v)
	if len(v.Cases) == 0 {
		t.Fatal("test vector has no cases")
	}

	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			if got := Recallable(c.Sentence, c.Known); got != c.Recallable {
				t.Errorf("Recallable(%q, %v) = %v, want %v", c.Sentence, c.Known, got, c.Recallable)
			}
			if got := Unknown(c.Sentence, c.Known); !slices.Equal(got, c.New) {
				t.Errorf("Unknown(%q, %v) = %q, want %q", c.Sentence, c.Known, got, c.New)
			}
		})
	}
}

// WHY: the recognizer sets case artificially, so a word known in one case is not learned again in
// another; what is already stored stays as it is.
func TestApplyDoesNotAddAWordKnownInAnotherCase(t *testing.T) {
	p := Profile{KnownVocabulary: []string{"Brot", "brot"}}
	got := Apply(p, []Evidence{{Word: "BROT", Correct: true}, {Word: "Ich", Correct: true}, {Word: "ich", Correct: true}})
	want := []string{"Brot", "Ich", "brot"}
	if !reflect.DeepEqual(got.KnownVocabulary, want) {
		t.Errorf("known vocabulary = %v, want %v", got.KnownVocabulary, want)
	}
}

func TestStandingDuringARun(t *testing.T) {
	var v struct {
		Count []struct {
			Name    string  `json:"name"`
			Attempt Attempt `json:"attempt"`
			Cued    int     `json:"cued"`
			Correct int     `json:"correct"`
		} `json:"count"`
		Changed []struct {
			Name    string `json:"name"`
			Stored  Rung   `json:"stored"`
			Last    *Rung  `json:"last"`
			Now     Rung   `json:"now"`
			Changed bool   `json:"changed"`
		} `json:"changed"`
	}
	readVector(t, "testdata/standing.json", &v)
	if len(v.Count) == 0 || len(v.Changed) == 0 {
		t.Fatal("test vector has no cases")
	}

	atStart := Progress{Rung: Rung{Level: "A2", MaxSentenceWords: 7}, Cued: 5, Correct: 3}
	for _, c := range v.Count {
		t.Run(c.Name, func(t *testing.T) {
			got := atStart.Count(c.Attempt)
			want := atStart
			want.Cued, want.Correct = c.Cued, c.Correct
			if got != want {
				t.Errorf("Count = %+v, want %+v", got, want)
			}
		})
	}
	for _, c := range v.Changed {
		t.Run(c.Name, func(t *testing.T) {
			var log []Attempt
			if c.Last != nil {
				log = []Attempt{{Run: "earlier", Rung: *c.Last}}
			}
			if got := StepChanged(c.Stored, log, c.Now); got != c.Changed {
				t.Errorf("StepChanged = %v, want %v", got, c.Changed)
			}
		})
	}
}
