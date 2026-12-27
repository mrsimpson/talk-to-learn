package prompting

import (
	"encoding/json"
	"strings"

	"github.com/mrsimpson/talk-to-learn/app/session/llm"
)

// WHY: the wire's answer shape — the verdict plus the nested guidance and translation objects.
// Each bilingual text field is keyed by the configured language codes, so it decodes as a plain
// string map and the adapter resolves the codes into roles. The verdict key must be present — an
// object without it is not an answer, and the adapter never guesses one.
type rawAnswer struct {
	Verdict     *string        `json:"verdict"`
	Guidance    rawGuidance    `json:"guidance"`
	Partner     rawBilingual   `json:"partner"`
	Translation rawTranslation `json:"translation"`
}

type rawGuidance struct {
	Feedback rawBilingual `json:"feedback"`
	Scenario rawBilingual `json:"scenario"`
}

type rawTranslation struct {
	Full  rawBilingual   `json:"full"`
	Parts []rawBilingual `json:"parts"`
}

// WHY: a bilingual text field on the wire is {"<motherCode>": "...", "<targetCode>": "..."} — the
// keys are the configured ISO codes, so the field decodes as a string map and resolveBilingual
// picks the two roles out of it by those codes.
type rawBilingual map[string]string

// WHY: real models wrap the answer in code fences or prose, so the adapter scans for the first
// balanced object that decodes to an answer instead of trusting the payload to be pure JSON. The
// grammar-enforced response_format already guarantees schema-valid JSON at the source (the user's
// live-run-5 fix), so there is no lenient fallback: a payload that yields no decodable answer
// fails visibly and the session falls back, rather than the adapter guessing a reading.
func ExtractAnswer(pair Pair, content string) (llm.Answer, bool) {
	window := content
	if len(window) > maxStrictScanWindow {
		window = window[:maxStrictScanWindow]
	}
	candidates := 0
	for i := 0; i < len(window); {
		if candidates >= maxStrictCandidates {
			return llm.Answer{}, false
		}
		candidates++
		offset := strings.IndexByte(window[i:], '{')
		if offset < 0 {
			return llm.Answer{}, false
		}
		i += offset
		end, ok := balancedObject(window, i)
		if !ok {
			// WHY: a chatty model can leak an unterminated brace before the real JSON; that
			// brace can never close, so skip it and keep scanning for a later, balanced one.
			i++
			continue
		}
		var raw rawAnswer
		if err := json.Unmarshal([]byte(content[i:end+1]), &raw); err == nil && raw.Verdict != nil {
			return resolveAnswer(pair, raw), true
		}
		i++
	}
	return llm.Answer{}, false
}

// WHY: a verdict JSON is a few hundred bytes and a realistic prose prefix is short, so the scan
// reads only this window — the bound that keeps a pathological body of unmatched braces from
// making the scan quadratic in the full content.
const maxStrictScanWindow = 64 * 1024

// WHY: every examined candidate costs at most a window scan, so the candidate count is bounded
// too — a body of nothing but unmatched braces or non-answer objects stops the scan after this
// many attempts instead of once per brace. Worst-case work stays at window × candidates (a few
// MiB), which keeps the path in milliseconds.
const maxStrictCandidates = 64

// WHY: the adapter resolves the wire's language-keyed maps into the conductor's role-based answer
// — the mother-tongue and target sides picked out by the configured ISO codes. The conductor and
// the machine never see a language code; judging the verdict is the machine's job, never the
// adapter's, so an unknown verdict string passes through untouched.
func resolveAnswer(pair Pair, raw rawAnswer) llm.Answer {
	parts := make([]llm.BilingualText, 0, len(raw.Translation.Parts))
	for _, part := range raw.Translation.Parts {
		parts = append(parts, resolveBilingual(pair, part))
	}
	return llm.Answer{
		Verdict: *raw.Verdict,
		Guidance: llm.Guidance{
			Feedback: resolveBilingual(pair, raw.Guidance.Feedback),
			Scenario: resolveBilingual(pair, raw.Guidance.Scenario),
		},
		Partner: resolveBilingual(pair, raw.Partner),
		Translation: llm.Translation{
			Full:  resolveBilingual(pair, raw.Translation.Full),
			Parts: parts,
		},
	}
}

func resolveBilingual(pair Pair, raw rawBilingual) llm.BilingualText {
	return llm.BilingualText{
		MotherTongue: raw[pair.MotherTongueCode],
		Target:       raw[pair.TargetLanguageCode],
	}
}

// WHY: braces and quotes inside JSON strings must not count toward the depth — a naive count
// would end the object early inside a string like "er sagt {hallo}". The answer nests objects
// (guidance and translation inside the answer), and the same depth count tracks them.
func balancedObject(s string, start int) (int, bool) {
	depth, inString, escaped := 0, false, false
	for i := start; i < len(s); i++ {
		switch c := s[i]; {
		case escaped:
			escaped = false
		case c == '\\' && inString:
			escaped = true
		case c == '"':
			inString = !inString
		case inString:
		case c == '{':
			depth++
		case c == '}':
			depth--
			if depth == 0 {
				return i, true
			}
		}
	}
	return 0, false
}
