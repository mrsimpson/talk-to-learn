package redaction_test

import (
	"strings"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/redaction"
)

const key = "secret-key"

func read(body string) []byte {
	if window := int(redaction.Window(key)); len(body) > window {
		return []byte(body[:window])
	}
	return []byte(body)
}

// WHY: the key may sit anywhere in a hostile body, also across the cut and across the end of the
// read. Every offset around both edges is tried, because each edge has its own way to leak.
func TestExcerptNeverShowsAPartOfTheKey(t *testing.T) {
	for padding := 1000; padding < 1060; padding++ {
		body := strings.Repeat("x", padding) + key + strings.Repeat("y", 50)
		got := redaction.Excerpt(read(body), key)
		if strings.Contains(got, key[:3]) {
			t.Errorf("key at byte %d: the excerpt ends in %q and shows a part of the key", padding, got[len(got)-20:])
		}
	}
}

func TestExcerptKeepsWhatDiagnosesAndDropsWhatDrivesTheTerminal(t *testing.T) {
	got := redaction.Excerpt([]byte("bad key "+key+"\x1b[2J\u009b\xff grün"), key)
	if want := "bad key [redacted] [2J   grün"; got != want {
		t.Errorf("Excerpt = %q, want %q", got, want)
	}
}

func TestWithoutAKeyTheTextStays(t *testing.T) {
	if got := redaction.Redact("no key", ""); got != "no key" {
		t.Errorf("Redact = %q, want the text unchanged", got)
	}
}
