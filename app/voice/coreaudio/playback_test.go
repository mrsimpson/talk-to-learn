package coreaudio_test

// WHY: bb-playback-mac implements if-playback with macOS's CoreAudio player — afplay — run as a
// process, symmetric with the microphone, which runs a recorder program. Process isolation makes
// cancellation a kill. The fake player is a script: the adapter is pinned without a sound card.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/voice/coreaudio"
)

// WHY: the fake player — records the file it was told to play (copying its content, because the
// adapter deletes the temp file when Play returns) and answers per its behavior.
func fakePlayer(t *testing.T, dir, behavior string) string {
	t.Helper()
	script := filepath.Join(dir, "player")
	record := filepath.Join(dir, "played")
	body := "#!/bin/sh\n" +
		"printf '%s\\n' \"$1\" > \"" + record + "\"\n" +
		"cat \"$1\" > \"" + filepath.Join(dir, "content") + "\"\n"
	switch behavior {
	case "ok":
	case "fail":
		body += "echo 'no audio device' >&2\nexit 1\n"
	case "slow":
		body += "sleep 5\n"
	}
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatalf("write fake player: %v", err)
	}
	return script
}

func TestPlaybackPlaysTheAudioAndCleansUp(t *testing.T) {
	dir := t.TempDir()
	player := coreaudio.New(coreaudio.Config{Player: fakePlayer(t, dir, "ok")})

	err := player.Play(context.Background(), []byte("RIFF-fake-wav"))
	if err != nil {
		t.Fatalf("Play = %v, want nil", err)
	}
	recorded, err := os.ReadFile(filepath.Join(dir, "played"))
	if err != nil {
		t.Fatalf("read the played record: %v", err)
	}
	path := strings.TrimSpace(string(recorded))
	if !strings.HasSuffix(path, ".wav") {
		t.Errorf("the player was told to play %q, want a .wav file", path)
	}
	content, err := os.ReadFile(filepath.Join(dir, "content"))
	if err != nil {
		t.Fatalf("read the played content: %v", err)
	}
	if string(content) != "RIFF-fake-wav" {
		t.Errorf("played content = %q, want the audio verbatim", content)
	}
	// WHY: the temp file dies with the sentence — every path ends in its removal, so a long run
	// leaves no audio files behind.
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the temp audio %q survived Play (stat err %v), want it removed", path, err)
	}
}

// WHY: a dead player fails visibly with its own words — the conductor reports them instead of
// leaving the learner waiting for a voice that never comes.
func TestPlaybackFailsWithThePlayersError(t *testing.T) {
	dir := t.TempDir()
	player := coreaudio.New(coreaudio.Config{Player: fakePlayer(t, dir, "fail")})

	err := player.Play(context.Background(), []byte("RIFF-fake-wav"))
	if err == nil || !strings.Contains(err.Error(), "no audio device") {
		t.Errorf("Play = %v, want the player's stderr in the error", err)
	}
}

// WHY: cancellation stops the sound — a cancelled run must surface the context error quickly and
// never leave audio playing behind it.
func TestPlaybackStopsOnCancellation(t *testing.T) {
	dir := t.TempDir()
	player := coreaudio.New(coreaudio.Config{Player: fakePlayer(t, dir, "slow")})
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()

	start := time.Now()
	err := player.Play(ctx, []byte("RIFF-fake-wav"))
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Play = %v, want the context error: cancellation stops the sound", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("Play took %s, want the cancellation to stop the player promptly", elapsed)
	}
}
