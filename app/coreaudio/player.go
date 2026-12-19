package coreaudio

import (
	"context"
	"errors"

	"github.com/mrsimpson/talk-to-learn/app/voice"
)

// WHY: the compile pin — the adapter must satisfy the port, or the tree fails here and not at a
// call site.
var _ voice.Playback = (*Player)(nil)

// WHY: bb-playback-mac implements if-playback (chapter 5) with macOS's CoreAudio player, afplay,
// run as a process — symmetric with the microphone, which runs a recorder program. Process
// isolation makes cancellation a kill: a cancelled run stops the sound, and the temp audio dies
// with the sentence.
type Config struct {
	// WHY: the player executable — an absolute path; the composition root resolves it (PATH or
	// the override), so playback never guesses where its binary lives.
	Player string
}

type Player struct {
	cfg Config
}

func New(cfg Config) *Player {
	return &Player{cfg: cfg}
}

func (p *Player) Play(ctx context.Context, audio []byte) error {
	// WHY: red phase — the contract is pinned; the implementation lands in the green phase.
	return errors.New("coreaudio: not implemented")
}
