package openai_test

// WHY: the window-edge strip (3fa7c82) can pull the redacted text under the cap, and the
// truncated flag was computed on that shrunk text — so the ellipsis that marks "the body was
// longer than this excerpt" vanished in exactly the case where key material had been removed.
// A read that FILLED the window means the body continued past the excerpt: the ellipsis must
// survive the strip (the D5b judge's P3, folded into this cycle).

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/mrsimpson/talk-to-learn/app/llmtutor/openai"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

func TestErrorExcerptKeepsTheEllipsisWhenRedactionShrankTheWindow(t *testing.T) {
	key := "sk-" + strings.Repeat("K", 48)
	// WHY: the window_edge geometry — a 51-byte key, a whole first copy, and a second copy
	// starting at raw byte 1036, straddling the 1076-byte read window. The strip removes the
	// 40-byte fragment, leaving 995 bytes — under the cap — while the body was 1137 bytes.
	secondStart := 1036
	body := key + strings.Repeat("x", secondStart-len(key)) + key + strings.Repeat("y", 50)
	srv := serve(t, http.StatusBadGateway, body)
	cfg := testConfig(srv.URL)
	cfg.APIKey = key
	client := openai.New(cfg)

	got, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
	if err == nil {
		t.Fatalf("Complete = %+v, nil: HTTP %d must fail visibly", got, http.StatusBadGateway)
	}
	text := err.Error()
	if !strings.HasSuffix(text, "…") {
		t.Errorf("error text does not end with the ellipsis: %q — the read filled the window, so the body was longer than the excerpt even after the strip; the marker must not vanish", text)
	}
	if !strings.Contains(text, fmt.Sprintf("%d", http.StatusBadGateway)) {
		t.Errorf("error = %q, want it to carry the status %d", text, http.StatusBadGateway)
	}
	floor := len(key) - 1
	if floor > 8 {
		floor = 8
	}
	for n := floor; n <= len(key); n++ {
		for i := 0; i+n <= len(key); i++ {
			if frag := key[i : i+n]; strings.Contains(text, frag) {
				t.Errorf("error text carries the %d-byte key fragment %q", n, frag)
			}
		}
	}
	if !reflect.DeepEqual(got, session.LLMAnswer{}) {
		t.Errorf("answer = %+v, want the zero answer: on error the session falls back", got)
	}
}
