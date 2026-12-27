package vocabularyfile

import (
	"fmt"
	"os"
	"strings"

	"github.com/mrsimpson/talk-to-learn/app/session/events"
)

// WHY: the learned words as a file that the learner can read: they left the prompt (Key Decisions,
// 2026-12-22). The file is a derived view of what the session publishes, never a source, so nothing
// reads it back.
type File struct{ path string }

var _ events.Listener = (*File)(nil)

// WHY: a path that cannot be written ends the run at its start. A file of an earlier run keeps its
// words until the session publishes the current ones, because until then nobody knows them here.
func New(path string) (*File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, fmt.Errorf("vocabulary file: %w", err)
	}
	info, err := f.Stat()
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, fmt.Errorf("vocabulary file: %w", err)
	}
	file := &File{path: path}
	if info.Size() == 0 {
		if err := file.write(nil); err != nil {
			return nil, fmt.Errorf("vocabulary file: %w", err)
		}
	}
	return file, nil
}

// WHY: a failed refresh is dropped, because the words are safe in the store and the next
// demonstration writes the whole list again.
func (f *File) Publish(e events.Event) {
	if e.Kind == events.KindDifficulty {
		_ = f.write(e.Words)
	}
}

func (f *File) write(words []string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# Learned vocabulary (%d words)\n\n", len(words))
	b.WriteString("The words the learner has demonstrated, sorted. talk-to-learn regenerates this\n" +
		"file with the first turn of a run and after every demonstrated repeat; the tutor's\n" +
		"prompt does not carry this list.\n\n")
	for _, w := range words {
		b.WriteString("- ")
		b.WriteString(w)
		b.WriteString("\n")
	}
	return os.WriteFile(f.path, []byte(b.String()), 0o644)
}
