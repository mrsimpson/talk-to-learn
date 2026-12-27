package voice

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/mrsimpson/talk-to-learn/app/voice/audioin"
)

// WHY: the WAV file source for if-audio-in — the plan's M3 acceptance ("WAV-driven tests
// produce sentence events") and the dev capability test's input. The whole file is read at
// open: audio fixtures are small, and a fully loaded source has no partial-read state and
// nothing to close but the name.
type WAVSource struct {
	samples []float32
	i       int
}

// WHY: the file must carry exactly the shape the audio contract shares — 16 kHz mono PCM16 —
// because any other shape would be silently misread (the wrong speed, the wrong channels); a
// loud refusal beats a quiet wrong answer.
func NewWAVSource(path string) (*WAVSource, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("voice: read wav %s: %w", path, err)
	}
	samples, err := decodeWAV16kMono(raw)
	if err != nil {
		return nil, fmt.Errorf("voice: wav %s: %w", path, err)
	}
	return &WAVSource{samples: samples}, nil
}

// WHY: 20 ms frames, the remainder of the file as the last frame — dropped or padded audio
// would lie about the stream; the segmenter carries partial windows anyway.
func (w *WAVSource) Read(_ context.Context) ([]float32, error) {
	if w.i >= len(w.samples) {
		return nil, io.EOF
	}
	end := min(w.i+audioin.AudioFrameSamples, len(w.samples))
	frame := w.samples[w.i:end]
	w.i = end
	return frame, nil
}

// WHY: Close exists for the lifecycle pattern the engines share; a fully loaded source holds
// no handle, so it is a no-op.
func (w *WAVSource) Close() error { return nil }

// WHY: the chunk walker reads exactly the contract's shape and refuses everything else loudly:
// RIFF/WAVE, a fmt chunk declaring PCM 16 kHz mono 16-bit (no fmt means the shape is unknown),
// ONE data chunk (a second means the file is not what it claims), and whole samples.
func decodeWAV16kMono(raw []byte) ([]float32, error) {
	if len(raw) < 12 || string(raw[0:4]) != "RIFF" || string(raw[8:12]) != "WAVE" {
		return nil, errors.New("not a RIFF/WAVE file")
	}
	var data []byte
	sawFmt := false
	for i := 12; i+8 <= len(raw); {
		id := string(raw[i : i+4])
		size := int(binary.LittleEndian.Uint32(raw[i+4 : i+8]))
		if i+8+size > len(raw) {
			return nil, fmt.Errorf("chunk %q runs past the end of the file", id)
		}
		switch id {
		case "fmt ":
			if size < 16 {
				return nil, errors.New("fmt chunk too small")
			}
			format := binary.LittleEndian.Uint16(raw[i+8 : i+10])
			channels := binary.LittleEndian.Uint16(raw[i+10 : i+12])
			rate := binary.LittleEndian.Uint32(raw[i+12 : i+16])
			bits := binary.LittleEndian.Uint16(raw[i+22 : i+24])
			if format != 1 || channels != 1 || rate != 16000 || bits != 16 {
				return nil, fmt.Errorf("shape %d Hz, %d channel(s), %d-bit: the audio contract is 16 kHz mono PCM16", rate, channels, bits)
			}
			sawFmt = true
		case "data":
			if data != nil {
				return nil, errors.New("a second data chunk: the file is not the shape the contract describes")
			}
			data = raw[i+8 : i+8+size]
		}
		i += 8 + size
		if size%2 != 0 {
			i++
		}
	}
	if !sawFmt {
		return nil, errors.New("no fmt chunk: the shape is unknown")
	}
	if data == nil {
		return nil, errors.New("no data chunk")
	}
	if len(data)%2 != 0 {
		return nil, errors.New("data chunk is not a whole number of samples")
	}
	out := make([]float32, len(data)/2)
	for j := range out {
		out[j] = float32(int16(binary.LittleEndian.Uint16(data[2*j:]))) / 32768
	}
	return out, nil
}
