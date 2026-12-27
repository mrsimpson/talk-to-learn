package mic_test

// WHY: bb-mic implements if-audio-in (chapter 5): the microphone as a pull-based source of
// 20 ms frames of 16 kHz mono audio. A real microphone needs hardware the tests cannot have,
// so the frame contract is pinned against a fake recorder — a real process writing raw s16le
// PCM to its stdout, exactly what ffmpeg/parec/arecord/rec do — and the recorder discovery is
// pinned against the environment (TALK_TO_LEARN_MIC_COMMAND, TALK_TO_LEARN_MIC_DEVICE). The
// decode (int16 LE over 32768), the clean end, the death of the recorder and the cancellation
// are the contract the voice relies on.

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrsimpson/talk-to-learn/app/voice/audioin"
	"github.com/mrsimpson/talk-to-learn/app/voice/mic"
)

// WHY: the compile pin — the voice only ever sees the port, so a drifted method fails here,
// not at a call site.
var _ audioin.AudioIn = (*mic.Source)(nil)

// WHY: the fake recorder reads a file of raw s16le samples — the byte shape every real recorder
// writes — so the frame contract is exercised end to end through a real process, not mocked.
func writePCM(t *testing.T, samples []int16) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stream.bin")
	buf := make([]byte, len(samples)*2)
	for i, s := range samples {
		binary.LittleEndian.PutUint16(buf[i*2:], uint16(s))
	}
	if err := os.WriteFile(path, buf, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// WHY: the command override is the tests' way in — the same environment the user would set.
func useRecorderCommand(t *testing.T, command string) {
	t.Helper()
	t.Setenv("TALK_TO_LEARN_MIC_COMMAND", command)
}

func findRecorder(t *testing.T) mic.Recorder {
	t.Helper()
	rec, err := mic.FindRecorder("")
	if err != nil {
		t.Fatalf("FindRecorder = %v, want the recorder the environment names", err)
	}
	return rec
}

func TestFindRecorderUsesTheCommandEnvironment(t *testing.T) {
	useRecorderCommand(t, "cat somewhere")
	rec := findRecorder(t)
	if len(rec.Command) != 3 || rec.Command[0] != "sh" || rec.Command[1] != "-c" || rec.Command[2] != "cat somewhere" {
		t.Errorf("FindRecorder Command = %v, want [sh -c <the command>]", rec.Command)
	}
	if rec.Label == "" {
		t.Error("Recorder Label is empty: the user should be told which device is recorded")
	}
}

func TestFindRecorderWithoutAnyRecorderFailsVisibly(t *testing.T) {
	t.Setenv("TALK_TO_LEARN_MIC_COMMAND", "")
	// WHY: an empty directory as the whole PATH — every LookPath fails whatever the machine has
	// installed, so the "nothing installed" path is deterministic everywhere.
	t.Setenv("PATH", filepath.Join(t.TempDir(), "empty"))
	_, err := mic.FindRecorder("")
	if err == nil {
		t.Fatal("FindRecorder with no recorder installed = nil error, want a visible failure")
	}
	for _, name := range []string{"parec", "arecord", "rec"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not mention the tried recorder %q", err, name)
		}
	}
	if !strings.Contains(err.Error(), "TALK_TO_LEARN_MIC_COMMAND") {
		t.Errorf("error %q does not name the escape hatch", err)
	}
}

func TestReadDeliversTheRecorderFrames(t *testing.T) {
	// WHY: three frames with distinctive values at their edges — the extremes of int16 first —
	// so the decode is pinned sample-exactly (a wrong scale factor cannot pass), and the clean
	// end (the recorder exits 0 at a frame boundary) is io.EOF, the port's clean-stream signal.
	samples := []int16{32767, -32768, 0, 1}
	for len(samples) < audioin.AudioFrameSamples {
		samples = append(samples, 0)
	}
	samples = append(samples, make([]int16, 2*audioin.AudioFrameSamples)...)
	useRecorderCommand(t, fmt.Sprintf("cat '%s'", writePCM(t, samples)))

	src := mic.New(findRecorder(t))
	frame, err := src.Read(context.Background())
	if err != nil {
		t.Fatalf("Read = %v, want the first frame", err)
	}
	if len(frame) != audioin.AudioFrameSamples {
		t.Fatalf("frame length = %d, want %d samples (20 ms at 16 kHz)", len(frame), audioin.AudioFrameSamples)
	}
	if frame[0] != 32767.0/32768 || frame[1] != -1.0 || frame[2] != 0 || frame[3] != 1.0/32768 {
		t.Errorf("frame head = %v, want the int16 LE samples decoded over 32768", frame[:4])
	}
	for f := 1; f < 3; f++ {
		if _, err := src.Read(context.Background()); err != nil {
			t.Fatalf("Read of frame %d = %v, want a frame", f+1, err)
		}
	}
	if _, err := src.Read(context.Background()); !errors.Is(err, io.EOF) {
		t.Errorf("Read after the stream = %v, want io.EOF: a recorder that exits 0 at a frame boundary ends the stream cleanly", err)
	}
}

func TestReadReportsARecorderThatDiedMidFrame(t *testing.T) {
	// WHY: one and a half frames — the second Read hits a truncated frame. A stream that ends
	// mid-frame is not a clean end: the error travels visibly, and it is terminal — every later
	// Read reports it too, so the bridge's give-up rule can end the session instead of the
	// source silently turning into io.EOF.
	samples := make([]int16, audioin.AudioFrameSamples+audioin.AudioFrameSamples/2)
	useRecorderCommand(t, fmt.Sprintf("cat '%s'", writePCM(t, samples)))

	src := mic.New(findRecorder(t))
	if _, err := src.Read(context.Background()); err != nil {
		t.Fatalf("first Read = %v, want the whole first frame", err)
	}
	_, err := src.Read(context.Background())
	if err == nil || errors.Is(err, io.EOF) {
		t.Fatalf("Read of a truncated frame = %v, want a visible death error, not io.EOF", err)
	}
	if !strings.Contains(err.Error(), "recorder") {
		t.Errorf("error %q does not say the recorder stopped", err)
	}
	if _, err2 := src.Read(context.Background()); err2 == nil || errors.Is(err2, io.EOF) {
		t.Errorf("Read after the death = %v, want the terminal error again", err2)
	}
}

func TestReadReportsARecorderThatFails(t *testing.T) {
	// WHY: a recorder that exits non-zero without a frame — the exit status AND its stderr
	// travel in the error, so the terminal says what went wrong.
	useRecorderCommand(t, "echo 'no input device' >&2; exit 3")
	src := mic.New(findRecorder(t))
	_, err := src.Read(context.Background())
	if err == nil {
		t.Fatal("Read from a failing recorder = nil error, want a visible failure")
	}
	if !strings.Contains(err.Error(), "no input device") {
		t.Errorf("error %q does not carry the recorder's stderr", err)
	}
	if !strings.Contains(err.Error(), "3") {
		t.Errorf("error %q does not carry the exit status", err)
	}
}

func TestReadReportsARecorderThatCannotStart(t *testing.T) {
	// WHY: the command names a program that is not there — the start failure is visible and
	// names the command, and the Source does not pretend a stream exists.
	src := mic.New(mic.Recorder{Command: []string{"definitely-not-a-recorder"}})
	_, err := src.Read(context.Background())
	if err == nil || !strings.Contains(err.Error(), "definitely-not-a-recorder") {
		t.Errorf("Read = %v, want a visible start failure naming the command", err)
	}
}

func TestReadStopsWhenTheContextIsDone(t *testing.T) {
	// WHY: a cancelled context ends the source before it starts — the run is over, the
	// microphone must not light up.
	useRecorderCommand(t, fmt.Sprintf("cat '%s'", writePCM(t, make([]int16, audioin.AudioFrameSamples))))
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	src := mic.New(findRecorder(t))
	if _, err := src.Read(cancelled); !errors.Is(err, context.Canceled) {
		t.Errorf("Read with a cancelled context = %v, want context.Canceled", err)
	}

	// WHY: the mid-stream cancel — the recorder delivered its first frame and then holds the
	// stream open (exec sleep: ONE process, so the kill reaches the recorder itself and the
	// pipe closes); a cancelled context must end the blocked Read, and the recorder dies with
	// it — its context is the source's life.
	path := writePCM(t, make([]int16, audioin.AudioFrameSamples))
	useRecorderCommand(t, fmt.Sprintf("cat '%s' && exec sleep 30", path))
	src = mic.New(findRecorder(t))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, err := src.Read(ctx); err != nil {
		t.Fatalf("first Read = %v, want the frame", err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := src.Read(ctx)
		done <- err
	}()
	// WHY: a moment to reach the blocked read — the assertion holds either way (a Read that has
	// not blocked yet answers the cancelled context at its top), the sleep only pins the harder
	// path: the blocked read unblocking.
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("blocked Read after the cancel = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the blocked Read never ended: the recorder outlived its context")
	}
}
