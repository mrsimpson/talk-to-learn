package session

import (
	"context"

	"github.com/mrsimpson/talk-to-learn/app/learner"
)

type Store interface {
	LoadProfile(ctx context.Context, user string) (learner.Profile, error)
	SaveEvidence(ctx context.Context, user string, evidence []learner.Evidence) error
}
