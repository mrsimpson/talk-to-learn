package session

import (
	"context"

	"github.com/mrsimpson/talk-to-learn/app/learner"
)

type Store interface {
	LoadProfile(ctx context.Context, user string) (learner.Profile, error)
	SaveEvidence(ctx context.Context, user string, evidence []learner.Evidence) error
	// WHY: oldest first — the difficulty is a replay of this log.
	LoadAttempts(ctx context.Context, user string) ([]learner.Attempt, error)
	SaveAttempt(ctx context.Context, user string, attempt learner.Attempt) error
}
