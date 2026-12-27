package store

import (
	"context"

	"github.com/mrsimpson/talk-to-learn/app/learner"
)

type Store interface {
	// WHY: the stored difficulty only. What the learner knows is derived from the evidence, and the
	// derivation belongs to the learner model, so no store has to repeat it.
	LoadProfile(ctx context.Context, user string) (learner.Profile, error)
	LoadEvidence(ctx context.Context, user string) ([]learner.Evidence, error)
	SaveEvidence(ctx context.Context, user string, evidence []learner.Evidence) error
	// WHY: a log, oldest first; learner.Collect makes the list from it.
	LoadExpressions(ctx context.Context, user string) ([]learner.Expression, error)
	SaveExpressions(ctx context.Context, user string, expressions []learner.Expression) error
}
