package mic

// WHY: bb-mic implements if-audio-in (chapter 5): the microphone as a pull-based source of
// 20 ms frames of 16 kHz mono audio. The capture is a recorder program — ffmpeg, parec,
// arecord, rec, or the command in TALK_TO_LEARN_MIC_COMMAND — writing raw 16-bit little-endian
// PCM, 16 kHz mono, to its standard output. Derived from the agentic-office ears, whose
// recorder arguments earned their marks in live use; the recorder runs as the user, no special
// rights, and the device is the system default or TALK_TO_LEARN_MIC_DEVICE.

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/mrsimpson/talk-to-learn/app/voice/audioin"
)

// WHY: one frame on the recorder's stdout — 20 ms of 16 kHz mono int16 LE is 640 bytes — and
// the cap of the stderr tail kept to explain a death.
const (
	frameBytes = audioin.AudioFrameSamples * 2
	stderrTail = 4096
)

type Recorder struct {
	Command []string
	Env     []string
	Label   string
}

type recorderSpec struct {
	program string
	build   func(device string) (args, env []string)
}

// WHY: the recorders tried in this order when TALK_TO_LEARN_MIC_COMMAND is not set (the ears'
// order); the macOS entry is appended in init because avfoundation exists only there.
var recorders = []recorderSpec{
	{"parec", func(d string) ([]string, []string) { // WHY: PulseAudio or PipeWire
		a := []string{"parec", "--raw", "--rate=16000", "--channels=1", "--format=s16le"}
		if d != "" {
			a = append(a, "--device="+d)
		}
		return a, nil
	}},
	{"arecord", func(d string) ([]string, []string) { // WHY: ALSA
		a := []string{"arecord", "-q", "-f", "S16_LE", "-r", "16000", "-c", "1", "-t", "raw"}
		if d != "" {
			a = append(a, "-D", d)
		}
		return a, nil
	}},
	{"rec", func(d string) ([]string, []string) { // WHY: SoX (Linux, macOS) — the device travels in AUDIODEV
		a := []string{"rec", "-q", "-t", "raw", "-r", "16000", "-c", "1", "-b", "16", "-e", "signed-integer", "-"}
		if d != "" {
			return a, []string{"AUDIODEV=" + d}
		}
		return a, nil
	}},
}

func init() {
	if runtime.GOOS == "darwin" {
		recorders = append(recorders, recorderSpec{"ffmpeg", func(d string) ([]string, []string) { // WHY: AVFoundation
			if d == "" {
				// WHY: "default" follows the input chosen in the system settings.
				d = "default"
			}
			return []string{"ffmpeg", "-loglevel", "error", "-f", "avfoundation", "-i", ":" + d,
				"-ac", "1", "-ar", "16000", "-f", "s16le", "-"}, nil
		}})
	}
}

// WHY: FindRecorder returns the recorder: TALK_TO_LEARN_MIC_COMMAND (run with sh -c) or the
// first recorder that is installed. The command override wins over the device; an empty device
// means TALK_TO_LEARN_MIC_DEVICE, and if that is empty too, the system's default input.
func FindRecorder(device string) (Recorder, error) {
	// WHY: MIC_COMMAND is the name of the engine configuration; the old name stays a deprecated
	// alias (the binary warns about it) and loses when both are set.
	if c := strings.TrimSpace(os.Getenv("MIC_COMMAND")); c != "" {
		return Recorder{Command: []string{"sh", "-c", c}, Label: "the microphone (MIC_COMMAND)"}, nil
	}
	if c := strings.TrimSpace(os.Getenv("TALK_TO_LEARN_MIC_COMMAND")); c != "" {
		return Recorder{Command: []string{"sh", "-c", c}, Label: "the microphone (TALK_TO_LEARN_MIC_COMMAND)"}, nil
	}
	device = strings.TrimSpace(device)
	if device == "" {
		device = strings.TrimSpace(os.Getenv("TALK_TO_LEARN_MIC_DEVICE"))
	}
	var tried []string
	for _, r := range recorders {
		if _, err := exec.LookPath(r.program); err != nil {
			tried = append(tried, r.program)
			continue
		}
		args, env := r.build(device)
		return Recorder{Command: args, Env: env, Label: label(r.program, device)}, nil
	}
	return Recorder{}, fmt.Errorf("mic: no audio recorder found (tried %s); install one, or set MIC_COMMAND (TALK_TO_LEARN_MIC_COMMAND still works) "+
		"to a command that writes 16 kHz mono s16le PCM to stdout", strings.Join(tried, ", "))
}

// WHY: the label tells the user which device is recorded; the ears ask the system for the name
// behind the default input — that probe stays out: the program and the device say enough.
func label(program, device string) string {
	if device == "" {
		return "the microphone (" + program + ", system default)"
	}
	return "the microphone (" + program + ", " + device + ")"
}

// WHY: the compile pin — the voice only ever sees the port, so a drifted method fails here,
// not at a call site.
var _ audioin.AudioIn = (*Source)(nil)

// WHY: Source serves if-audio-in from a recorder program: single-caller, like the engines —
// the process, the reader and the terminal state assume one goroutine at a time, and the
// voice drives it from the bridge's goroutine. The source's life is bound to the context of
// its first Read — one stream, one life: when the run is cancelled the recorder dies with it,
// and a blocked Read unblocks.
type Source struct {
	rec    Recorder
	cmd    *exec.Cmd
	stop   context.CancelFunc
	r      *bufio.Reader
	stderr tailBuffer
	ended  bool
	endErr error
}

func New(rec Recorder) *Source { return &Source{rec: rec} }

func (s *Source) Read(ctx context.Context) ([]float32, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.ended {
		return nil, s.endErr
	}
	if s.cmd == nil {
		if err := s.start(ctx); err != nil {
			return nil, err
		}
	}
	buf := make([]byte, frameBytes)
	if _, err := io.ReadFull(s.r, buf); err != nil {
		s.end(ctx, err)
		return nil, s.endErr
	}
	samples := make([]float32, audioin.AudioFrameSamples)
	for i := range samples {
		samples[i] = float32(int16(binary.LittleEndian.Uint16(buf[i*2:]))) / 32768
	}
	return samples, nil
}

// WHY: the recorder's context is the first Read's context — when the run is cancelled the
// recorder dies with it (CommandContext kills it, the pipe closes, a blocked Read unblocks).
func (s *Source) start(ctx context.Context) error {
	procCtx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(procCtx, s.rec.Command[0], s.rec.Command[1:]...)
	if len(s.rec.Env) > 0 {
		cmd.Env = append(os.Environ(), s.rec.Env...)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return fmt.Errorf("mic: recorder pipe: %w", err)
	}
	cmd.Stderr = &s.stderr
	if err := cmd.Start(); err != nil {
		cancel()
		return fmt.Errorf("mic: start recorder %s: %w", s.rec.Command[0], err)
	}
	s.cmd, s.stop = cmd, cancel
	s.r = bufio.NewReaderSize(stdout, 8*frameBytes)
	return nil
}

// WHY: the recorder's stdout ended — classify why, once. A clean exit at a frame boundary is
// the stream's clean end (io.EOF, the pipeline flushes an open sentence); a cancelled context
// is the cancellation itself (the recorder died with the run); everything else — a crash, a
// truncated frame, a killed process the caller did not cancel — is a dead source whose error
// every later Read reports, so the bridge's give-up rule can end the session visibly instead
// of the source silently turning into io.EOF.
func (s *Source) end(ctx context.Context, readErr error) {
	waitErr := s.cmd.Wait()
	s.stop()
	s.ended = true
	switch {
	case ctx.Err() != nil:
		s.endErr = ctx.Err()
	case errors.Is(readErr, io.EOF) && waitErr == nil:
		s.endErr = io.EOF
	default:
		if waitErr != nil {
			s.endErr = fmt.Errorf("mic: recorder %s stopped: %v", s.rec.Command[0], waitErr)
		} else {
			s.endErr = fmt.Errorf("mic: recorder %s ended mid-frame", s.rec.Command[0])
		}
		if reason := strings.TrimSpace(s.stderr.String()); reason != "" {
			s.endErr = fmt.Errorf("%w: %s", s.endErr, reason)
		}
	}
}

// WHY: the recorder's stderr is kept only up to a tail — a chatty recorder must not grow
// without bound, and the last lines are the ones that explain a death.
type tailBuffer struct {
	buf []byte
}

func (w *tailBuffer) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	if len(w.buf) > stderrTail {
		w.buf = w.buf[len(w.buf)-stderrTail:]
	}
	return len(p), nil
}

func (w *tailBuffer) String() string { return string(w.buf) }
