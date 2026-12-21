package openai_test

// WHY: provenance — the D1 and D1.5 judges' debt for hardening cycle 2: the extraction
// skip-scan is quadratic in the content length and ignores context cancellation, so a
// pathological body burns a CPU core for tens of seconds; the error excerpt can echo the
// configured API key back into the TUI when a gateway reflects the Authorization header;
// and the byte-cut excerpt splits multi-byte runes (German umlauts are likely) while
// control bytes from a hostile body reach the screen unfiltered. These tests pin the
// observable contract only — the window size, the redaction marker and the filtering
// policy (drop vs replace) are GREEN's choice.

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mrsimpson/talk-to-learn/app/llmtutor/openai"
	"github.com/mrsimpson/talk-to-learn/app/session"
)

// WHY: the APIKey of testConfig (client_test.go) — the adapter sends it as the Bearer
// token, and the echo test below reflects exactly this key back the way a hostile gateway
// would.
const testAPIKey = "test-key"

// WHY: the timing margin — the judge measured ~3.5 s for 100k braces on today's quadratic
// scan, while a bounded extraction finishes in milliseconds (a verdict JSON is a few
// hundred bytes and realistic prose prefixes are short). The 2 s deadline sits ~100× above
// the bounded cost and below today's pathological time, so the unbounded scan fails here
// and the bounded one passes with a huge margin on any CI machine. 100k braces also keep
// the response well under the 512 KiB transport cap — a body over the cap fails before
// extraction and would pin the wrong thing.
func TestCompleteBoundsTheExtractionWork(t *testing.T) {
	t.Run("a pathological body fails fast", func(t *testing.T) {
		const braces = 100_000
		srv := serve(t, http.StatusOK, chatResponseBody(t, strings.Repeat("{", braces), ""))
		client := openai.New(testConfig(srv.URL))

		start := time.Now()
		got, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
		elapsed := time.Since(start)
		t.Logf("Complete took %v on %d unterminated braces", elapsed, braces)
		if err == nil {
			t.Fatalf("Complete = %+v, nil: %d unterminated braces carry no answer; the failure must be visible, never a guessed verdict", got, braces)
		}
		if !reflect.DeepEqual(got, session.LLMAnswer{}) {
			t.Errorf("answer = %+v, want the zero answer: on error the session falls back", got)
		}
		const deadline = 2 * time.Second
		if elapsed > deadline {
			t.Errorf("Complete took %v, want under %v: the extraction scan must not be quadratic in the body — at the 512 KiB transport cap an unbounded scan burns a CPU core for tens of seconds, ignoring context cancellation", elapsed, deadline)
		}
	})

	// WHY: the generous-prefix pin — bounding the extraction window must not regress the
	// real-world case of a valid answer behind a chatty prefix: ~8 KiB of prose is far beyond
	// any realistic verdict prefix, so any sane window (≥ 16 KiB) still finds the answer. This
	// subtest passes today and must keep passing after the bound.
	t.Run("an answer behind 8 KiB of prose still parses", func(t *testing.T) {
		// WHY: the sentence carries no brace, quote or backslash, so the strict scan reaches
		// the answer object directly; 220 repetitions are ~8.2 KiB of German prose.
		prefix := strings.Repeat("Der Lerner übt gerade einen Artikel. ", 220)
		if len(prefix)+len(answer) >= 16*1024 {
			t.Fatalf("prefix + answer = %d bytes: this pin only holds while the answer sits within the first 16 KiB", len(prefix)+len(answer))
		}
		srv := serve(t, http.StatusOK, chatResponseBody(t, prefix+answer, ""))
		client := openai.New(testConfig(srv.URL))

		got, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
		if err != nil {
			t.Fatalf("Complete = %v, want the answer behind the prose prefix: bounding the extraction window must not lose a realistic payload", err)
		}
		if !reflect.DeepEqual(got, wantAnswer) {
			t.Errorf("Complete = %+v, want %+v", got, wantAnswer)
		}
	})
}

// WHY: a gateway that echoes the Authorization header puts the API key into the first bytes
// of the error excerpt, and the conductor publishes err.Error() verbatim into the TUI — the
// excerpt cap limits the volume, not the placement. The redaction marker is GREEN's choice;
// the test pins only that the configured key is gone, the text stays non-empty and the
// status survives.
func TestErrorExcerptRedactsTheAPIKey(t *testing.T) {
	srv := serve(t, http.StatusUnauthorized, "invalid api key: "+testAPIKey)
	client := openai.New(testConfig(srv.URL))

	got, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
	if err == nil {
		t.Fatalf("Complete = %+v, nil: HTTP 401 must fail visibly", got)
	}
	if err.Error() == "" {
		t.Fatal("error text is empty: the failure must stay diagnosable after redaction")
	}
	if strings.Contains(err.Error(), testAPIKey) {
		t.Errorf("error = %q, want the API key %q redacted: an echoing gateway must not leak the key into the TUI", err, testAPIKey)
	}
	if !strings.Contains(err.Error(), "401") {
		t.Errorf("error = %q, want it to carry the status 401", err)
	}
	if !reflect.DeepEqual(got, session.LLMAnswer{}) {
		t.Errorf("answer = %+v, want the zero answer: on error the session falls back", got)
	}
}

// WHY: the excerpt is a byte cut, so it can split a multi-byte rune — German umlauts are
// likely in real bodies — and control/escape bytes from a hostile body reach the TUI
// unfiltered. The cut must land on a rune boundary and the text must carry no control
// characters (runes < 0x20); whether the filter drops or replaces them is GREEN's choice.
func TestErrorExcerptIsRuneSafeAndControlFree(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{
			name: "a 2-byte rune straddles the cut",
			// WHY: "ä" is 2 bytes; with one ASCII lead byte the rune grid lands on odd
			// offsets, so the byte-1024 cut splits rune 511 and today's raw[:1024] ends on a
			// dangling lead byte — the excerpt is no longer valid UTF-8.
			body: "x" + strings.Repeat("ä", 600),
		},
		{
			name: "a 4-byte emoji straddles the cut",
			// WHY: the same construction with 4-byte runes — the cut lands three bytes into
			// rune 255, splitting the codepoint before the TUI ever sees it.
			body: "x" + strings.Repeat("🎄", 300),
		},
		{
			name: "control bytes from a hostile body",
			// WHY: NUL, an ANSI escape sequence and BEL inside a body past the 1 KiB cap: the
			// excerpt must survive onto the screen without terminal-control bytes.
			body: "gateway error:\x00\x1b[31mFATAL\x1b[0m\x07" + strings.Repeat("x", 2000),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := serve(t, http.StatusBadGateway, tc.body)
			client := openai.New(testConfig(srv.URL))

			got, err := client.Complete(context.Background(), session.LLMRequest{Transcript: transcript})
			if err == nil {
				t.Fatalf("Complete = %+v, nil: HTTP 502 must fail visibly", got)
			}
			text := err.Error()
			if !utf8.ValidString(text) {
				t.Errorf("error text is not valid UTF-8 (%q): the excerpt cut must land on a rune boundary", text)
			}
			for i, r := range text {
				if r < 0x20 {
					t.Errorf("error text carries the control character U+%04X at byte %d: hostile bodies must not reach the TUI unfiltered", r, i)
					break
				}
			}
			if !reflect.DeepEqual(got, session.LLMAnswer{}) {
				t.Errorf("answer = %+v, want the zero answer: on error the session falls back", got)
			}
		})
	}
}
