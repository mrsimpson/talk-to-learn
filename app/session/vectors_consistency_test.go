package session_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// WHY: the TUI renders events it does not produce — without this check a changed conductor event
// sequence would leave the TUI transcriptions stale while every test stayed green.
var renderVectorSource = map[string]string{
	"turn_end_to_end.json":             "scripted_turn_end_to_end.json",
	"barge_in_during_llm_request.json": "scripted_barge_in_during_llm_request.json",
	"llm_failure.json":                 "scripted_llm_failure.json",
}

// WHY: the one render vector without a single source — it stitches together several command
// scenarios, so no session vector holds its event sequence.
const commandsDroppedIsSynthetic = "commands_dropped.json"

// WHY: when the conductor's event sequence changes, its session vector is updated deliberately —
// this test forces the TUI transcription to follow in the same change.
func TestRenderVectorsTranscribeTheSessionVectors(t *testing.T) {
	tuiDir := filepath.Join("..", "tui", "testdata", "render")
	entries, err := os.ReadDir(tuiDir)
	if err != nil {
		t.Fatalf("read tui render vectors: %v", err)
	}
	seen := map[string]bool{}
	for _, e := range entries {
		name := e.Name()
		if filepath.Ext(name) != ".json" {
			continue
		}
		source, ok := renderVectorSource[name]
		switch {
		case name == commandsDroppedIsSynthetic:
			seen[name] = true
		case !ok:
			t.Errorf("render vector %s has no entry in renderVectorSource: add its source or document why it is synthetic", name)
		default:
			seen[name] = true
			gotEvents := readEvents(t, filepath.Join(tuiDir, name), "events")
			wantEvents := readEvents(t, filepath.Join("testdata", source), "expected", "events")
			if !reflect.DeepEqual(gotEvents, wantEvents) {
				t.Errorf("render vector %s does not transcribe %s:\n got %s\nwant %s", name, source, mustJSON(gotEvents), mustJSON(wantEvents))
			}
		}
	}
	for name := range renderVectorSource {
		if !seen[name] {
			t.Errorf("render vector %s is gone: remove its entry from renderVectorSource", name)
		}
	}
}

func readEvents(t *testing.T, path string, keys ...string) any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	for _, k := range keys {
		m, ok := doc.(map[string]any)
		if !ok {
			t.Fatalf("%s: %q is not an object", path, k)
		}
		doc, ok = m[k]
		if !ok {
			t.Fatalf("%s: key %q is missing", path, k)
		}
	}
	return doc
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
