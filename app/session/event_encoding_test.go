package session_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/session"
)

// The event stream is a language-neutral contract: a client must never have to guess. A timing
// event therefore ALWAYS carries duration_ms on the wire, also when the stage took less than a
// millisecond (or a fake reports 0). "Missing" must never have to mean "zero".
func TestTimingEventAlwaysCarriesDurationOnTheWire(t *testing.T) {
	// wireEvent mirrors the documented encoding. DurationMS is a pointer so that an absent key
	// (nil) can be told apart from a present zero.
	type wireEvent struct {
		Kind       string `json:"kind"`
		Stage      string `json:"stage"`
		DurationMS *int64 `json:"duration_ms"`
	}

	cases := []struct {
		name       string
		durationMS int64
	}{
		{"zero duration", 0},
		{"non-zero duration", 42},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(session.Event{
				Kind:       session.KindTiming,
				Stage:      session.StageListen,
				DurationMS: tc.durationMS,
			})
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}

			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.DisallowUnknownFields()
			var got wireEvent
			if err := dec.Decode(&got); err != nil {
				t.Fatalf("decode %s: %v", raw, err)
			}

			if got.DurationMS == nil {
				t.Fatalf("timing event %s has no duration_ms; a timing event must always carry it, even for 0", raw)
			}
			if *got.DurationMS != tc.durationMS {
				t.Errorf("duration_ms = %d, want %d (wire: %s)", *got.DurationMS, tc.durationMS, raw)
			}
		})
	}
}
