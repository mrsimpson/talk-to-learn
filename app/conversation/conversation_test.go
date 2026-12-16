package conversation

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/conversation/api"
)

// vector is the language-neutral test vector format shared by all implementations.
type vector struct {
	Start    api.State `json:"start"`
	Input    api.Input `json:"input"`
	Expected struct {
		State   api.State    `json:"state"`
		Effects []api.Effect `json:"effects"`
	} `json:"expected"`
}

func TestTranscriptInListeningModeRequestsLLMAndWaits(t *testing.T) {
	raw, err := os.ReadFile("testdata/transcript_requests_llm.json")
	if err != nil {
		t.Fatalf("read test vector: %v", err)
	}
	var v vector
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("decode test vector: %v", err)
	}

	// A fresh conversation starts in the mode the vector declares.
	start := api.New()
	if !reflect.DeepEqual(start, v.Start) {
		t.Fatalf("fresh state = %+v, want %+v", start, v.Start)
	}

	gotState, gotEffects := Step(start, v.Input)

	if !reflect.DeepEqual(gotState, v.Expected.State) {
		t.Errorf("state = %+v, want %+v", gotState, v.Expected.State)
	}
	if !reflect.DeepEqual(gotEffects, v.Expected.Effects) {
		t.Errorf("effects = %+v, want %+v", gotEffects, v.Expected.Effects)
	}

	// Reproducible: the same state and input give the same result.
	againState, againEffects := Step(start, v.Input)
	if !reflect.DeepEqual(gotState, againState) || !reflect.DeepEqual(gotEffects, againEffects) {
		t.Errorf("step is not reproducible: %+v %+v vs %+v %+v", gotState, gotEffects, againState, againEffects)
	}
	// Pure: the input state is not modified.
	if !reflect.DeepEqual(start, api.New()) {
		t.Errorf("input state was modified: %+v", start)
	}
}
