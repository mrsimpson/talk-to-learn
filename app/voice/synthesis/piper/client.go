package piper

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/voice/tts"
)

type Config struct {
	// WHY: the piper executable — an absolute path; the composition root resolves it (PATH or the
	// override), so the engine never guesses where its binary lives.
	Binary string
	// WHY: language (ISO 639-1) → the voice's model file. Piper discovers the config of the voice next
	// to it. A language without a voice fails visibly — the tutor never speaks with a guessed voice.
	Voices map[string]string
}

type Client struct {
	cfg Config
}

func New(cfg Config) *Client {
	return &Client{cfg: cfg}
}

// WHY: the cancellation kills the engine command only; TTS_COMMAND may name a wrapper script whose
// child keeps the pipes open, and without this limit the cancelled run would wait for that child.
const killGrace = 500 * time.Millisecond

// WHY: one sentence per call — the speaker pipelines sentence-sized calls, so the engine sees a
// sentence at a time and playback can start with the first (ADR 0003). The binary is the engine:
// text on stdin, WAV on stdout; its stderr tail explains a death the way the microphone's does.
func (c *Client) Synthesize(ctx context.Context, cmd tts.SynthesizeCommand) ([]byte, error) {
	modelPath, ok := c.cfg.Voices[cmd.Language]
	if !ok {
		return nil, fmt.Errorf("piper: no voice configured for language %q", cmd.Language)
	}

	command := exec.CommandContext(ctx, c.cfg.Binary, "-m", modelPath, "-f", "-")
	command.WaitDelay = killGrace
	command.Stdin = strings.NewReader(cmd.Text)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		// WHY: a cancelled run surfaces the context error, never the killed process — the
		// speaker's contract is that cancellation stops everything cleanly.
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, fmt.Errorf("piper: synthesize %q: %w%s", cmd.Text, err, stderrTail(stderr.String()))
	}
	if stdout.Len() == 0 {
		return nil, fmt.Errorf("piper: synthesize %q: the engine produced no audio%s",
			cmd.Text, stderrTail(stderr.String()))
	}
	return stdout.Bytes(), nil
}

// WHY: the engine's own words travel with the failure — bounded, so a chatty engine cannot flood
// the event stream.
const stderrTailBytes = 4096

func stderrTail(stderr string) string {
	trimmed := strings.TrimSpace(stderr)
	if trimmed == "" {
		return ""
	}
	if len(trimmed) > stderrTailBytes {
		trimmed = trimmed[len(trimmed)-stderrTailBytes:]
	}
	return ": " + trimmed
}
