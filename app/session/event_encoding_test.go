package session_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/session/events"
)

// WHY: a client must never have to guess — a timing event ALWAYS carries duration_ms on the
// wire, also below a millisecond: "missing" must never have to mean "zero".
func TestTimingEventAlwaysCarriesDurationOnTheWire(t *testing.T) {
	// WHY: DurationMS is a pointer so an absent key (nil) can be told apart from a present zero.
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
			raw, err := json.Marshal(events.Event{
				Kind:       events.KindTiming,
				Stage:      events.StageListen,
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
