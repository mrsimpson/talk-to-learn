package learner

import "slices"

// WHY: all of these are judgement, not research (decision record 9), and they live only here so
// they can change. The prior counts as four attempts at a rate of three in four, which keeps a
// few lucky or unlucky first answers from reaching a threshold.
const (
	decay        = 0.97
	priorCorrect = 3.0
	priorWrong   = 1.0
	// WHY: exported so an interface can say how many answers are still missing without a second
	// copy of the number.
	EvaluationSize = 20
	upRate         = 0.85
	downRate       = 0.60
	movingStreak   = 2
)

type Progress struct {
	Rung Rung `json:"rung"`
	// WHY: the counts describe the current rung only; a move or a configured change starts them
	// again. Cued and Correct are real counts, without decay, so they can be told to the learner.
	Cued    int     `json:"cued"`
	Correct int     `json:"correct"`
	Pending int     `json:"pending"`
	Streak  int     `json:"streak"`
	Rate    float64 `json:"rate"`
}

type tally struct {
	rung                        Rung
	correct, wrong              float64
	cued, right, pending, trend int
}

// WHY: the difficulty is never stored, it is replayed from the log: the same log gives the same
// rung. An evaluation happens only where a run ends, so the difficulty never moves within a run;
// every run in the log has ended, because the caller replays before the current one records.
func Replay(start Rung, attempts []Attempt) Progress {
	t := tally{rung: NearestRung(start)}
	for i, a := range attempts {
		t.add(a)
		if i == len(attempts)-1 || attempts[i+1].Run != a.Run {
			t.endRun()
		}
	}
	return Progress{Rung: t.rung, Cued: t.cued, Correct: t.right, Pending: t.pending, Streak: t.trend, Rate: t.rate()}
}

// WHY: one attempt of the running run, counted for what the learner is told. The rung does not
// move within a run, so nothing is evaluated.
func (p Progress) Count(a Attempt) Progress {
	if a.Pinned || !a.scored() || a.Support != SupportCued || NearestRung(a.Rung) != p.Rung {
		return p
	}
	p.Cued++
	if a.Outcome == OutcomeCorrect {
		p.Correct++
	}
	return p
}

func (t *tally) add(a Attempt) {
	if !knownLevel(a.Rung.Level) || (!a.Pinned && !a.scored()) {
		return
	}
	// WHY: another rung in the log, or a pinned record, means the configuration chose the
	// difficulty; what was counted before says nothing about that choice.
	if practised := NearestRung(a.Rung); a.Pinned || practised != t.rung {
		*t = tally{rung: practised}
	}
	// WHY: only an unaided attempt shows what the learner can do; a sentence in full view may
	// simply be read aloud.
	if a.Pinned || a.Support != SupportCued {
		return
	}
	hit := 0.0
	if a.Outcome == OutcomeCorrect {
		hit = 1
		t.right++
	}
	t.correct = decay*t.correct + hit
	t.wrong = decay*t.wrong + 1 - hit
	t.cued++
	t.pending++
}

func (t *tally) rate() float64 {
	return (t.correct + priorCorrect) / (t.correct + t.wrong + priorCorrect + priorWrong)
}

func (t *tally) endRun() {
	if t.pending < EvaluationSize {
		return
	}
	t.pending = 0
	switch m := t.rate(); {
	case m >= upRate:
		t.trend = max(t.trend, 0) + 1
	case m <= downRate:
		t.trend = min(t.trend, 0) - 1
	default:
		t.trend = 0
	}
	at := slices.Index(ladder, t.rung)
	switch {
	case t.trend >= movingStreak && at < len(ladder)-1:
		*t = tally{rung: ladder[at+1]}
	case t.trend <= -movingStreak && at > 0:
		*t = tally{rung: ladder[at-1]}
	}
}
