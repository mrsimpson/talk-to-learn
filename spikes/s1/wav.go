package main

import (
	"encoding/binary"
	"fmt"
	"os"
)

// WHY: the harness reads the normalized recordings — 16 kHz mono PCM16, the one shape
// normalize.sh produces and whisper.cpp expects. The reader is deliberately strict about the
// container so a wrong-shaped file fails loudly instead of being silently misread; the sample
// rate and channel count are taken as given, because normalization guarantees them.
func readWAV(path string) ([]float32, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if len(raw) < 44 || string(raw[0:4]) != "RIFF" || string(raw[8:12]) != "WAVE" {
		return nil, fmt.Errorf("%s is not a RIFF/WAVE file", path)
	}
	var data []byte
	for i := 12; i+8 <= len(raw); {
		id := string(raw[i : i+4])
		size := int(binary.LittleEndian.Uint32(raw[i+4 : i+8]))
		if i+8+size > len(raw) {
			return nil, fmt.Errorf("chunk %q in %s runs past the end of the file", id, path)
		}
		if id == "data" {
			data = raw[i+8 : i+8+size]
			break
		}
		i += 8 + size
		if size%2 != 0 {
			i++
		}
	}
	if data == nil {
		return nil, fmt.Errorf("%s has no data chunk", path)
	}
	if len(data)%2 != 0 {
		return nil, fmt.Errorf("%s data chunk is not a whole number of samples", path)
	}
	out := make([]float32, len(data)/2)
	for j := range out {
		out[j] = float32(int16(binary.LittleEndian.Uint16(data[2*j:]))) / 32768
	}
	return out, nil
}
