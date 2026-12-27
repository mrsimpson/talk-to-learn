package coreaudio

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/voice/playback"
)

// WHY: the compile pin — the adapter must satisfy the port, or the tree fails here and not at a
// call site.
var _ playback.Playback = (*Player)(nil)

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

// WHY: the cancellation kills the player only; a child it started keeps stderr open, and without
// this limit the cancelled run would wait for that child instead of returning.
const killGrace = 500 * time.Millisecond

func (p *Player) Play(ctx context.Context, audio []byte) error {
	// WHY: the player reads a file — afplay cannot read stdin — so the audio lands in a temp WAV
	// that dies with the sentence: every path removes it, and a long run leaves no files behind.
	f, err := os.CreateTemp("", "talk-to-learn-*.wav")
	if err != nil {
		return fmt.Errorf("coreaudio: create temp audio: %w", err)
	}
	path := f.Name()
	defer os.Remove(path)
	if _, err := f.Write(audio); err != nil {
		_ = f.Close()
		return fmt.Errorf("coreaudio: write temp audio: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("coreaudio: close temp audio: %w", err)
	}

	command := exec.CommandContext(ctx, p.cfg.Player, path)
	command.WaitDelay = killGrace
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		// WHY: a cancelled run surfaces the context error, never the killed process — the kill
		// IS the cancellation stopping the sound.
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if tail := strings.TrimSpace(stderr.String()); tail != "" {
			return fmt.Errorf("coreaudio: play: %w: %s", err, tail)
		}
		return fmt.Errorf("coreaudio: play: %w", err)
	}
	return nil
}
