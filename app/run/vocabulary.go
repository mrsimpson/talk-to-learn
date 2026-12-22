package run

import (
	"context"

	"github.com/mrsimpson/talk-to-learn/app/learner"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

// WHY: the compile pin of the red phase — the vocabulary export and the store decorator that
// refreshes it after every saved batch; the green phase fills them in.
func writeVocabulary(ctx context.Context, store session.Store, path, user string) error {
	return nil
}

type vocabStore struct {
	session.Store
	path string
	user string
}

func (s vocabStore) SaveEvidence(ctx context.Context, user string, evidence []learner.Evidence) error {
	return s.Store.SaveEvidence(ctx, user, evidence)
}
