package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mrsimpson/talk-to-learn/app/session"
)

type Config struct {
	BaseURL string
	Model   string
	APIKey  string
	// WHY: the S2-lite probes showed reasoning volume dominates the turn's latency; the effort
	// knob is passed through verbatim and left empty to defer to the server's default.
	ReasoningEffort string
	// WHY: the language pair is locked in as configuration (Key Decisions, 2026-12-18): the
	// prompts anchor it — the model must know the learner's mother tongue (F1) and the target
	// language it teaches. The composition root supplies both as display names.
	MotherTongue   string
	TargetLanguage string
	// WHY: the wire's bilingual text fields are keyed by ISO 639-1 code, not display name — the
	// schema and the decoder must agree on the keys, and a code is the stable identifier (the
	// prompt keeps the display name, which reads better to the model). The composition root
	// translates display names into these codes; a pack that changes the pair changes both.
	MotherTongueCode   string
	TargetLanguageCode string
}

type Client struct {
	cfg  Config
	http *http.Client
}

func New(cfg Config) *Client {
	return &Client{cfg: cfg, http: &http.Client{}}
}

// WHY: the live model is a reasoning model that burns tokens thinking, so the prompt keeps the
// instruction short and forbids everything except the one JSON object the machine reads. The
// quote sentence exists because a live reply's unescaped German quotes broke the JSON; the
// scenario sentences exist because judging isolated sentences cannot lead a conversation (F1);
// the no-question sentence exists because a live reply ended in a new question that competed
// with the target on a wrong verdict (D2 P3 #4). The pair is anchored from configuration: the
// mother-tongue sentence lets the model recognise a scenario statement in the learner's language
// (F1) and still give the target sentence to practise — the live run of 2026-12-18 showed the
// model doing this by improvisation; anchoring it keeps server drift from losing it. The
// interaction rule (user refinement, same live run) keeps mother-tongue questions about the
// learning process answered instead of "corrected" into a German target — the strict verdict is
// scoped to the target-language practice sentences. The transcript-artifact and perspective-shift
// rules came from the next live run (2026-12-19): the recognizer's case and punctuation are not
// the learner's hand, so they are never corrected; and a line the learner voices for the other
// character is a role mix-up to explain and repeat, not a grammar error to punish.
func scenarioPrompt(cfg Config, d session.Difficulty, rejectedTarget string) string {
	mt, tl := cfg.MotherTongueCode, cfg.TargetLanguageCode
	return "You are a strict " + cfg.TargetLanguage + " tutor conducting a spoken practice scenario. " +
		"The learner's mother tongue is " + cfg.MotherTongue + " and the language they are learning is " + cfg.TargetLanguage + ". " +
		difficultyGuidance(d) +
		regenerationGuidance(rejectedTarget) +
		"Utterances in " + cfg.MotherTongue + " are interactions, not practice: the learner may name the practice situation, ask about the language, or question the practice itself — answer them in the guidance (verdict \"correct\"), then keep the practice in " + cfg.TargetLanguage + " going with the next sentence. " +
		"On the learner's first message, adopt the situation they name or establish a simple everyday " +
		"situation and state it in the scenario; keep the scenario consistent across turns — every turn " +
		"advances it and gives the learner something to say next. " +
		"Earlier exchanges arrive as previous messages; the current sentence is the last user message. " +
		"Judge the " + cfg.TargetLanguage + " practice sentences strictly: any grammar, article, word-choice or meaning error " +
		`makes the verdict "wrong". ` +
		"The learner's transcript comes from speech recognition, which adds letter case and punctuation " +
		"artificially: a word that exists in two cases, or a missing or misplaced comma or period, is not an " +
		"error — never mark the verdict wrong for case or punctuation, and never correct them in the guidance. " +
		"The learner sometimes voices a line that belongs to the other character in the scenario — quoting what " +
		"the waitress said, for example — instead of speaking their own part. That is a role mix-up, not a " +
		"language error, but it still needs correcting: mark the verdict \"wrong\", explain in the feedback that " +
		"the line belongs to the other character and the perspective shifts, and make that other person's " +
		"sentence the practice sentence the learner repeats. " +
		"Your answer is one JSON object with three keys. " +
		`"verdict" is "correct" or "wrong". ` +
		`"guidance" is the mother-tongue instruction layer: "feedback" is your short reaction to the learner's last utterance and "scenario" narrates the situation; each is an object whose ` + mt + ` key is the text the tutor speaks and whose ` + tl + ` key is the same content for the interface to show beside it. ` +
		`"translation" is the practice layer: "full" is the sentence for the learner to say — its ` + tl + ` key is the sentence, its ` + mt + ` key the translation — and "parts" glosses it word by word or in meaningful chunks, each an object with a ` + tl + ` key and a ` + mt + ` key. ` +
		"When the verdict is \"wrong\", the " + tl + " side of \"full\" is the corrected sentence to repeat — do not ask a new question, the learner must repeat it. " +
		"When the verdict is \"correct\", the " + tl + " side of \"full\" is the NEXT sentence that carries the scenario forward — the learner says it as a fresh attempt; leave \"translation\" empty only when there is genuinely nothing to say. " +
		"Respond with exactly one compact single-line JSON object and nothing else — no prose, no code " +
		"fences, no second object, no examples. " +
		`Inside the JSON strings, escape every ASCII double quote as \" and never use typographic ` +
		"quotes like „ “ ” ‚ ‘ ’ « » — single quotes ' are fine. Keep the guidance short."
}

// WHY: the capability model's constraints shape the reply before it is generated: the level and
// the sentence-length cap anchor the difficulty target the adaptation loop will check the reply
// against, and the known vocabulary steers the model toward words the learner can already use.
// The difficulty rides the request (session.Difficulty), so the adapter never imports the learner
// package; a request that carries no difficulty adds nothing to the prompt. The trailing space
// keeps the prompt's one-sentence-per-segment rhythm when this guidance is followed by more.
func difficultyGuidance(d session.Difficulty) string {
	var parts []string
	if d.Level != "" {
		parts = append(parts, "The learner is at CEFR level "+d.Level+".")
	}
	if d.MaxSentenceWords > 0 {
		parts = append(parts, fmt.Sprintf("Keep every sentence you give the learner at most %d words long.", d.MaxSentenceWords))
	}
	if len(d.Vocabulary) > 0 {
		parts = append(parts, "Prefer these words the learner already knows where they fit: "+strings.Join(d.Vocabulary, ", ")+".")
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, " ") + " "
}

// WHY: the adaptation loop's bounded regeneration — the request carries the sentence the
// difficulty check rejected, and the model is stateless per call, so without the rejected
// sentence it could not know what was too long. The hint names it and asks for a replacement
// within the target. An empty rejected target — a first attempt — adds nothing.
func regenerationGuidance(rejectedTarget string) string {
	if rejectedTarget == "" {
		return ""
	}
	return "Your previous sentence \"" + rejectedTarget + "\" exceeded the difficulty target and was rejected: " +
		"give a replacement within the difficulty target and keep the scenario going. "
}

// WHY: the correction loop's near-miss judge. Where the scenario prompt judges a learner's first
// utterance strictly to surface errors, this prompt judges a REPEAT leniently: the learner is
// retrying a target they were just given, so natural variation — word order, politeness fillers,
// letter case or punctuation the recognizer set artificially — is acceptable and only a real
// grammar, article, word-choice or meaning error is wrong. It returns the verdict and the tutor's
// reaction in one object, because the reaction IS the
// continuation and a near miss must cost a single call. Like the scenario prompt it names the
// configured target language and is tutor-specific; M9's language pack will carry it as data. The
// interaction rule (user refinement, live run 4): a mother-tongue utterance that is not a repeat
// attempt — a question about the language or the practice, a request for another situation — is
// judged an interaction (verdict correct, answered in the reply), so the machine's existing
// judging+correct path speaks the answer and returns to listening instead of trapping the learner
// in a target re-spoken.
func judgePromptFor(cfg Config) string {
	mt, tl := cfg.MotherTongueCode, cfg.TargetLanguageCode
	return "You are a " + cfg.TargetLanguage + " tutor in a correction loop, judging a learner's REPEATED sentence. " +
		"You are given the target sentence the learner was asked to repeat and the learner's actual repeat. " +
		"Judge whether the repeat is an acceptable, correct rendering of the target. Allow natural variation: " +
		"word order, politeness fillers such as bitte or gern, and differences in letter case or punctuation — " +
		"the transcript comes from speech recognition, which sets case and punctuation artificially — are all " +
		"acceptable. " +
		`Mark the verdict "wrong" only for a real grammar, article, word-choice or meaning error. ` +
		"The learner's mother tongue is " + cfg.MotherTongue + ": if the utterance is not a repeat attempt — a question or comment in " + cfg.MotherTongue + " about the language, the practice, or a request for another situation — it is an interaction, not an error, so mark the verdict \"correct\" and answer it in the feedback, redirecting the practice if the learner asks. " +
		"Your answer is one JSON object with three keys. " +
		`"verdict" is "correct" or "wrong". ` +
		`"guidance"."feedback" is your reaction: a short message that continues the practice or answers the learner when the verdict is correct, written for the ` + cfg.MotherTongue + ` learner — its ` + mt + ` key is what the tutor speaks and its ` + tl + ` key is the same content for the interface. The other guidance fields and all of "translation" stay empty: the machine re-speaks the target itself when the verdict is wrong. ` +
		"Respond with exactly one compact single-line JSON object and nothing else — no prose, no code fences. " +
		"Inside the JSON strings, escape every ASCII double quote as \\\" and never use typographic quotes. Keep the feedback short."
}

// WHY: a verdict reply is a few hundred bytes of JSON; a body beyond this cap is a runaway or
// hostile payload, and a guessed answer from a half-read body is worse than a visible failure.
const maxResponseBody = 512 * 1024

// WHY: the conductor echoes err.Error() into the TUI, so a non-200 body shrinks to this
// excerpt beside the status line — big enough to diagnose, small enough never to flood.
const maxErrorBodyExcerpt = 1024

// WHY: the judge request and the scenario turn ask different questions of the model — "is this
// repeat an acceptable rendering of the target?" versus "react to and judge this learner sentence"
// — so they get different prompts. The judge needs only the target and the repeat (no history: it
// compares the repeat to the target, not to the conversation); the turn needs the prior history and
// the transcript as the current user message.
func (c *Client) buildMessages(req session.LLMRequest) []chatMessage {
	if req.Target != "" {
		return []chatMessage{
			{Role: "system", Content: judgePromptFor(c.cfg)},
			{Role: "user", Content: "Target sentence: " + req.Target + "\nThe learner's repeat: " + req.Transcript},
		}
	}
	messages := []chatMessage{{Role: "system", Content: scenarioPrompt(c.cfg, req.Difficulty, req.RejectedTarget)}}
	for _, m := range req.History {
		messages = append(messages, chatMessage{Role: m.Role, Content: m.Content})
	}
	messages = append(messages, chatMessage{Role: "user", Content: req.Transcript})
	return messages
}

func (c *Client) Complete(ctx context.Context, req session.LLMRequest) (session.LLMAnswer, error) {
	messages := c.buildMessages(req)
	body, err := json.Marshal(chatRequest{
		Model:           c.cfg.Model,
		Messages:        messages,
		Temperature:     0,
		ReasoningEffort: c.cfg.ReasoningEffort,
		ResponseFormat:  verdictSchema(c.cfg.MotherTongueCode, c.cfg.TargetLanguageCode),
	})
	if err != nil {
		return session.LLMAnswer{}, fmt.Errorf("openai: encode request: %w", err)
	}

	endpoint := strings.TrimRight(c.cfg.BaseURL, "/") + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return session.LLMAnswer{}, fmt.Errorf("openai: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)

	resp, err := c.http.Do(httpReq)
	if err != nil {
		// WHY: %w keeps errors.Is(err, context.Canceled/DeadlineExceeded) true through the
		// url.Error wrapper — the session checks ctx.Err() right after a Complete error.
		return session.LLMAnswer{}, fmt.Errorf("openai: send request: %w", err)
	}
	defer resp.Body.Close()

	// WHY: the conductor publishes err.Error() verbatim into a failure event, so the message
	// must name the failure — including the HTTP status — while a huge proxy error page must
	// never reach the screen: only a bounded excerpt of the body survives.
	if resp.StatusCode != http.StatusOK {
		return session.LLMAnswer{}, fmt.Errorf("openai: chat completions returned status %d: %s",
			resp.StatusCode, c.errorBodyExcerpt(resp.Body))
	}

	// WHY: reading one byte past the cap tells "exactly at the cap" apart from "over" without
	// draining a runaway body; a body past the cap is a half-read JSON and must fail visibly.
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody+1))
	if err != nil {
		return session.LLMAnswer{}, fmt.Errorf("openai: read response: %w", err)
	}
	if len(raw) > maxResponseBody {
		return session.LLMAnswer{}, fmt.Errorf("openai: response body exceeds %d bytes", maxResponseBody)
	}

	var chat chatResponse
	if err := json.Unmarshal(raw, &chat); err != nil {
		return session.LLMAnswer{}, fmt.Errorf("openai: decode response: %w", err)
	}
	if len(chat.Choices) == 0 {
		return session.LLMAnswer{}, errors.New("openai: response carries no choices")
	}

	content := strings.TrimSpace(chat.Choices[0].Message.Content)
	if content == "" {
		return session.LLMAnswer{}, errors.New("openai: the model returned empty content")
	}
	answer, ok := c.extractAnswer(content)
	if !ok {
		return session.LLMAnswer{}, errors.New("openai: the model returned no structured verdict JSON")
	}
	return answer, nil
}

// WHY: the excerpt is best-effort — a body that dies mid-read still leaves whatever arrived,
// which diagnoses better than an error about the error body. It is also the only path the
// untrusted body takes onto the screen, so it sanitizes there in an order that defeats each
// leak: redact before the cut, so a key straddling the cut leaves no matchable fragment; cut
// after redaction, so marker expansion cannot break the cap; filter last, so no control rune
// or mangled byte reaches the terminal.
func (c *Client) errorBodyExcerpt(body io.Reader) string {
	// WHY: the window must hold a straddling key whole — such a key can end at most at the cap
	// plus the key length — plus the one-byte-past probe as before; an empty key keeps the
	// original window shape.
	readCap := int64(maxErrorBodyExcerpt + 1)
	if c.cfg.APIKey != "" {
		readCap += int64(len(c.cfg.APIKey))
	}
	raw, _ := io.ReadAll(io.LimitReader(body, readCap))
	text := string(raw)
	// WHY: redact before the cut — after truncation a straddling key exists only as a prefix,
	// and ReplaceAll cannot match a fragment, so its first bytes would reach the TUI. Redact
	// before the control filter too, so a key carrying control characters is still matchable in
	// the raw text; an empty key would make ReplaceAll insert the marker between every rune, so
	// it skips redaction entirely.
	if c.cfg.APIKey != "" {
		text = strings.ReplaceAll(text, c.cfg.APIKey, "[redacted]")
		// WHY: an unmatched key occurrence always runs to the buffer's end — the bytes after it
		// were never read — so when the read FILLED the window, a straddling key can sit at the
		// text's tail as a proper prefix. Redacting an earlier whole copy shrinks the text and
		// drags that fragment below the cut, where it would survive: strip the longest trailing
		// proper prefix of the key first. A key shorter than two bytes has no proper prefix, and
		// a body that ended inside the window leaves the text untouched.
		if len(raw) == int(readCap) {
			for k := len(c.cfg.APIKey) - 1; k >= 1; k-- {
				if strings.HasSuffix(text, c.cfg.APIKey[:k]) {
					text = text[:len(text)-k]
					break
				}
			}
		}
	}
	// WHY: redaction can expand the buffer — a short key turns every occurrence into the
	// ten-byte marker — so the cut below restores the cap after it: the excerpt never exceeds
	// the cap plus the ellipsis, whatever the key length.
	// WHY: a read that filled the window means the body continued past the excerpt, so the
	// ellipsis marks a truncated excerpt even when redaction or the window-edge strip pulled the
	// text back under the cap — the marker must not vanish into the stripped case. A body of
	// exactly readCap bytes is indistinguishable from a longer one; the marker errs toward
	// "more follows", the safe side (D6 judge: the one-byte-wide case is cosmetic).
	truncated := len(text) > maxErrorBodyExcerpt || len(raw) == int(readCap)
	cut := len(text)
	if len(text) > maxErrorBodyExcerpt {
		// WHY: the cut is a byte cut, so a rune straddling the cap would split into a dangling
		// lead byte — back off to the last rune boundary, judged on the first dropped byte:
		// a continuation there means the cut landed mid-rune and the whole rune goes.
		cut = maxErrorBodyExcerpt
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
	}
	text = text[:cut]
	// WHY: the whole control set must not drive the terminal — not only the runes below 0x20,
	// but DEL, the C1 range (the 8-bit CSI, …) and invalid bytes, which are no rune at all;
	// replacing them 1:1 with a space keeps the text length stable and the words apart, so the
	// excerpt stays diagnosable.
	// WHY: invalid bytes map to a space, never to U+FFFD — the replacement rune would put the
	// sanitizer's own mangling on the screen. A server-sent literal U+FFFD decodes with width 3
	// and stays: only width-1 RuneErrors are invalid bytes.
	var out strings.Builder
	out.Grow(len(text))
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			out.WriteByte(' ')
		case unicode.IsControl(r):
			out.WriteByte(' ')
		default:
			out.WriteRune(r)
		}
		i += size
	}
	text = out.String()
	if truncated {
		return strings.TrimSpace(text) + "…"
	}
	return strings.TrimSpace(text)
}

// WHY: the wire's answer shape — the verdict plus the nested guidance and translation objects.
// Each bilingual text field is keyed by the configured language codes, so it decodes as a plain
// string map and the adapter resolves the codes into roles. The verdict key must be present — an
// object without it is not an answer, and the adapter never guesses one.
type rawAnswer struct {
	Verdict     *string        `json:"verdict"`
	Guidance    rawGuidance    `json:"guidance"`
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
func (c *Client) extractAnswer(content string) (session.LLMAnswer, bool) {
	window := content
	if len(window) > maxStrictScanWindow {
		window = window[:maxStrictScanWindow]
	}
	candidates := 0
	for i := 0; i < len(window); {
		if candidates >= maxStrictCandidates {
			return session.LLMAnswer{}, false
		}
		candidates++
		offset := strings.IndexByte(window[i:], '{')
		if offset < 0 {
			return session.LLMAnswer{}, false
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
			return c.resolveAnswer(raw), true
		}
		i++
	}
	return session.LLMAnswer{}, false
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
func (c *Client) resolveAnswer(raw rawAnswer) session.LLMAnswer {
	parts := make([]session.BilingualText, 0, len(raw.Translation.Parts))
	for _, part := range raw.Translation.Parts {
		parts = append(parts, c.resolveBilingual(part))
	}
	return session.LLMAnswer{
		Verdict: *raw.Verdict,
		Guidance: session.Guidance{
			Feedback: c.resolveBilingual(raw.Guidance.Feedback),
			Scenario: c.resolveBilingual(raw.Guidance.Scenario),
		},
		Translation: session.Translation{
			Full:  c.resolveBilingual(raw.Translation.Full),
			Parts: parts,
		},
	}
}

func (c *Client) resolveBilingual(raw rawBilingual) session.BilingualText {
	return session.BilingualText{
		MotherTongue: raw[c.cfg.MotherTongueCode],
		Target:       raw[c.cfg.TargetLanguageCode],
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
