package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"

	"s1/analysis"
)

// WHY: the take naming is the contract between the recordings and the harness — <id>_take<N>.wav,
// the ids from corpus.json. One pattern, pinned here and in the README, so the recordings slot
// into the run without renaming.
var takePattern = regexp.MustCompile(`^([A-Z]+\d+)_take(\d+)\.wav$`)

type options struct {
	corpus     string
	recordings string
	model      string
	asJSON     bool
}

func main() {
	var o options
	flag.StringVar(&o.corpus, "corpus", "corpus.json", "path to the ground-truth corpus")
	flag.StringVar(&o.recordings, "recordings", "", "folder of <id>_take<N>.wav recordings (required)")
	flag.StringVar(&o.model, "model", "", "path to the whisper model (.bin) (required)")
	flag.BoolVar(&o.asJSON, "json", false, "dump every result (transcript, verdict, word confidences) as JSON")
	flag.Parse()

	if o.recordings == "" || o.model == "" {
		fmt.Fprintln(os.Stderr, "s1: -recordings and -model are required")
		flag.Usage()
		os.Exit(2)
	}

	corpus, err := analysis.LoadCorpus(o.corpus)
	if err != nil {
		exit(err)
	}
	takes, err := scanTakes(o.recordings, corpus)
	if err != nil {
		exit(err)
	}
	if len(takes) == 0 {
		exit(fmt.Errorf("no <id>_take<N>.wav recordings found in %s", o.recordings))
	}

	tr, err := newTranscriber(o.model)
	if err != nil {
		exit(err)
	}
	defer tr.close()

	ctx := context.Background()
	var results []analysis.Result
	for _, take := range takes {
		samples, err := readWAV(take.path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "s1: %s: %v\n", filepath.Base(take.path), err)
			continue
		}
		transcription, err := tr.transcribe(ctx, samples)
		if err != nil {
			fmt.Fprintf(os.Stderr, "s1: %s: %v\n", filepath.Base(take.path), err)
			continue
		}
		results = append(results, analysis.Result{
			Sentence: take.sentence,
			Take:     take.take,
			Verdict:  analysis.Classify(take.sentence, transcription),
			Text:     transcription.Text,
			Words:    transcription.Words,
		})
	}

	if o.asJSON {
		dumpJSON(results)
		return
	}
	report(o, corpus, results)
}

type takeFile struct {
	path     string
	sentence analysis.Sentence
	take     int
}

// WHY: the scan pairs every recording with its ground truth and refuses ids the corpus does not
// know — a typo'd filename must not silently vanish from the run.
func scanTakes(dir string, corpus analysis.Corpus) ([]takeFile, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read recordings %s: %w", dir, err)
	}
	byID := map[string]analysis.Sentence{}
	order := map[string]int{}
	for i, s := range corpus.Sentences {
		byID[s.ID] = s
		order[s.ID] = i
	}
	var out []takeFile
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		m := takePattern.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		sentence, ok := byID[m[1]]
		if !ok {
			return nil, fmt.Errorf("%s: id %q is not in the corpus", e.Name(), m[1])
		}
		take := 0
		if _, err := fmt.Sscanf(m[2], "%d", &take); err != nil {
			return nil, fmt.Errorf("%s: take number: %w", e.Name(), err)
		}
		out = append(out, takeFile{path: filepath.Join(dir, e.Name()), sentence: sentence, take: take})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if order[a.sentence.ID] != order[b.sentence.ID] {
			return order[a.sentence.ID] < order[b.sentence.ID]
		}
		return a.take < b.take
	})
	return out, nil
}

func report(o options, corpus analysis.Corpus, results []analysis.Result) {
	fmt.Printf("S1 — speech recognition vs. learner errors\n")
	fmt.Printf("corpus: %s (%d sentences)   model: %s   recordings: %s\n\n",
		corpus.Scenario, len(corpus.Sentences), o.model, o.recordings)

	fmt.Println("per take:")
	for _, r := range results {
		fmt.Printf("  %-4s take%d: %-9s %q\n", r.Sentence.ID, r.Take, r.Verdict, r.Text)
	}

	fmt.Println("\nper category:")
	tallies := analysis.TallyByCategory(results)
	var maskedTotal, errorTotal int
	for _, t := range tallies {
		if t.Category == "baseline" {
			fmt.Printf("  %-22s %d takes   clean %d/%d (%.0f%%)\n",
				t.Category, t.Total(), t.Clean, t.Total(), 100*t.CleanShare())
			continue
		}
		maskedTotal += t.Masked
		errorTotal += t.Total()
		fmt.Printf("  %-22s %d takes   masked %d/%d (%.0f%%)   survived %d   other %d\n",
			t.Category, t.Total(), t.Masked, t.Total(), 100*t.MaskedShare(), t.Survived, t.Other)
	}
	if errorTotal > 0 {
		fmt.Printf("\noverall masking rate: %d/%d (%.0f%%)\n", maskedTotal, errorTotal, 100*float64(maskedTotal)/float64(errorTotal))
	}
	fmt.Println("\nverdicts: masked = whisper produced the corrected German; survived = the error came")
	fmt.Println("through; other = neither, worth a look above. Exit decision: threshold or approach")
	fmt.Println("for strict verification (e.g. confidence-gated word matching) — see -json.")
}

func dumpJSON(results []analysis.Result) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(results); err != nil {
		exit(err)
	}
}

func exit(err error) {
	fmt.Fprintf(os.Stderr, "s1: %v\n", err)
	os.Exit(1)
}
