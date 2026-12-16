// The contract of if-store is defined here: the repository. Every operation takes the user.
// It stores the learner profile, evidence and session records.
package session

import (
	"context"

	"github.com/mrsimpson/talk-to-learn/app/learner"
)

// Store is the port to the repository. Every operation is scoped to a user.
type Store interface {
	// LoadProfile returns the learner profile of the user.
	LoadProfile(ctx context.Context, user string) (learner.Profile, error)
	// SaveEvidence appends evidence for the user.
	SaveEvidence(ctx context.Context, user string, evidence []learner.Evidence) error
}
