package run

// WHY: a cued sentence is only worth something while it stays hidden, and the voice mode decides
// what else leaves the program, so the two are pinned together: the whole event stream and
// everything handed to the voice, in every mode. The words the learner has not met are the one
// part of the sentence a cue may name.

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/learner"
	"github.com/mrsimpson/talk-to-learn/app/session"
	"github.com/mrsimpson/talk-to-learn/app/voice"
)

const (
	hiddenSentence = "Ich möchte bitte einen Tee"
	newWord        = "Tee"
)

type cueRecorder struct {
	events []session.Event
	spoken []voice.SpeakCommand
}

func (r *cueRecorder) Publish(e session.Event) { r.events = append(r.events, e) }

func (r *cueRecorder) Speak(_ context.Context, cmd voice.SpeakCommand) error {
	r.spoken = append(r.spoken, cmd)
	return nil
}

func (r *cueRecorder) stream(t *testing.T) string {
	t.Helper()
	b, err := json.Marshal(r.events)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// WHY: the stream without the field that may name the new words.
func (r *cueRecorder) streamButNewWords(t *testing.T) string {
	t.Helper()
	events := append([]session.Event(nil), r.events...)
	for i := range events {
		events[i].New = nil
	}
	return (&cueRecorder{events: events}).stream(t)
}

// WHY: looks at what has left the program just before the reveal is asked for.
type cueInputs struct {
	inputs       []session.Input
	beforeReveal func()
}

func (s *cueInputs) Next(context.Context) (session.Input, error) {
	if len(s.inputs) == 0 {
		return session.Input{}, io.EOF
	}
	in := s.inputs[0]
	s.inputs = s.inputs[1:]
	if in.Command == session.CommandSpeakLast {
		s.beforeReveal()
	}
	return in, nil
}

type cueLLM struct{ answers []session.LLMAnswer }

func (l *cueLLM) Complete(context.Context, session.LLMRequest) (session.LLMAnswer, error) {
	a := l.answers[0]
	l.answers = l.answers[1:]
	return a, nil
}

type cueStore struct{}

func (cueStore) LoadProfile(context.Context, string) (learner.Profile, error) {
	return learner.NewProfile(), nil
}
func (cueStore) SaveEvidence(context.Context, string, []learner.Evidence) error { return nil }
func (cueStore) LoadAttempts(context.Context, string) ([]learner.Attempt, error) {
	return nil, nil
}
func (cueStore) SaveAttempt(context.Context, string, learner.Attempt) error { return nil }

type cueClock struct{}

func (cueClock) Now() time.Time { return time.Unix(0, 0) }

func nextSentence(utterance, target, cue string) session.LLMAnswer {
	return session.LLMAnswer{
		Verdict: "correct", Utterance: utterance,
		Translation: session.Translation{Full: session.BilingualText{Target: target, MotherTongue: cue}},
	}
}

func TestACuedSentenceStaysHiddenInEveryVoiceMode(t *testing.T) {
	const cue = "I would like a tea, please."
	for _, mode := range voiceModes {
		t.Run(string(mode), func(t *testing.T) {
			rec := &cueRecorder{}
			var before, beforeButNew string
			var spokenBefore []voice.SpeakCommand
			sess := session.New(session.Deps{
				User: "learner-1",
				Inputs: &cueInputs{
					inputs: []session.Input{
						{Kind: session.InputTurnEnd, Text: "hello"},
						{Kind: session.InputTurnEnd, Text: "ich möchte bitte einen Kaffee"},
						{Kind: session.InputCommand, Command: session.CommandListenAgain},
						{Kind: session.InputCommand, Command: session.CommandSpeakLast},
					},
					beforeReveal: func() {
						before, beforeButNew = rec.stream(t), rec.streamButNewWords(t)
						spokenBefore = append(spokenBefore, rec.spoken...)
					},
				},
				Voice:   newModeVoice(rec, newVoiceModeState(mode)),
				Speaker: rec,
				LLM: &cueLLM{answers: []session.LLMAnswer{
					nextSentence("interaction", "Ich möchte bitte einen Kaffee.", "I would like a coffee, please."),
					nextSentence("attempt", "Ich möchte bitte einen Tee.", cue),
				}},
				Store:     cueStore{},
				Clock:     cueClock{},
				Listener:  rec,
				Languages: session.Languages{MotherTongueCode: "en", TargetLanguageCode: "de"},
			})
			if err := sess.Run(context.Background()); err != nil {
				t.Fatalf("Run = %v", err)
			}

			if !strings.Contains(before, cue) {
				t.Fatalf("events = %s, want the cue", before)
			}
			if !strings.Contains(before, `"new":["Tee"]`) {
				t.Errorf("events = %s, want the cue to name the new word", before)
			}
			if strings.Contains(beforeButNew, newWord) || strings.Contains(before, hiddenSentence) {
				t.Errorf("events = %s, want nothing of the hidden sentence but its new words", before)
			}
			cued := 0
			for _, c := range spokenBefore {
				if strings.Contains(c.Text, newWord) {
					t.Errorf("spoken = %+v, want the hidden sentence unvoiced", c)
				}
				if c.Text == cue {
					cued++
					if c.Language != "en" {
						t.Errorf("spoken = %+v, want the cue tagged with the mother tongue", c)
					}
				}
			}
			// WHY: once for the new sentence and once for listen-again, where the mode speaks.
			want := 2
			if mode == VoiceModeSilent {
				want = 0
			}
			if cued != want {
				t.Errorf("cue spoken %d times, want %d", cued, want)
			}
			if !strings.Contains(rec.stream(t), hiddenSentence) {
				t.Errorf("events = %s, want the sentence after the reveal", rec.stream(t))
			}
		})
	}
}
