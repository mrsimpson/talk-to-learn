package vocabularyfile_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/session/events"
	"github.com/mrsimpson/talk-to-learn/app/vocabularyfile"
)

func open(t *testing.T, path string) *vocabularyfile.File {
	t.Helper()
	f, err := vocabularyfile.New(path)
	if err != nil {
		t.Fatalf("New = %v, want nil", err)
	}
	return f
}

func content(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the file: %v", err)
	}
	return string(raw)
}

func TestTheFileFollowsThePublishedWords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vocabulary.md")
	f := open(t, path)
	f.Publish(events.Event{Kind: events.KindDifficulty, Words: []string{"Hause", "Ich", "gehe"}})
	f.Publish(events.Event{Kind: events.KindDifficulty, Words: []string{"Hause", "Ich", "gehe", "nach"}})

	got := content(t, path)
	if !strings.Contains(got, "4 words") || !strings.HasSuffix(got, "- Hause\n- Ich\n- gehe\n- nach\n") {
		t.Errorf("file = %q, want the four words of the last event", got)
	}
}

// WHY: only a difficulty event speaks about the words; any other event carries none, and taking it
// for an empty list would erase the file.
func TestOtherEventsLeaveTheFileAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vocabulary.md")
	f := open(t, path)
	f.Publish(events.Event{Kind: events.KindDifficulty, Words: []string{"Brot"}})
	f.Publish(events.Event{Kind: events.KindState})
	if got := content(t, path); !strings.Contains(got, "- Brot") {
		t.Errorf("file = %q, want the word kept", got)
	}
}

// WHY: a fresh learner has a file that says so, instead of a missing one that looks like a failure.
func TestAFreshFileSaysThatItIsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vocabulary.md")
	open(t, path)
	if got := content(t, path); !strings.Contains(got, "0 words") {
		t.Errorf("file = %q, want an empty list", got)
	}
}

func TestANewRunKeepsTheWordsUntilTheSessionPublishes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vocabulary.md")
	open(t, path).Publish(events.Event{Kind: events.KindDifficulty, Words: []string{"Brot"}})
	open(t, path)
	if got := content(t, path); !strings.Contains(got, "- Brot") {
		t.Errorf("file = %q, want the words of the earlier run", got)
	}
}

func TestAPathThatCannotBeWrittenFailsAtTheStart(t *testing.T) {
	if _, err := vocabularyfile.New(filepath.Join(t.TempDir(), "missing", "vocabulary.md")); err == nil {
		t.Error("New in a missing directory = nil, want an error")
	}
}
