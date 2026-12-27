package session

import (
	"context"

	"github.com/mrsimpson/talk-to-learn/app/learner"
)

type Store interface {
	LoadProfile(ctx context.Context, user string) (learner.Profile, error)
	SaveEvidence(ctx context.Context, user string, evidence []learner.Evidence) error
	// WHY: a log, oldest first; learner.Collect makes the list from it.
	LoadExpressions(ctx context.Context, user string) ([]learner.Expression, error)
	SaveExpressions(ctx context.Context, user string, expressions []learner.Expression) error
}
